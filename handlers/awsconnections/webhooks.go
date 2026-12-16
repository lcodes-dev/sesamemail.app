package awsconnections

import (
	"io"
	"log/slog"
	"net/http"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"
	"uuid"

	"app/aws"
	"app/models"
	"app/onboarding"
	"app/services"
	"app/ses/inbound"
	"app/ses/ingest"
)

// EventsWebhook receives Amazon SNS HTTPS notifications for a region's SES delivery events.
// Notifications for deleted, archived, or failed regions self-unsubscribe via SNS's UnsubscribeURL. A region still
// being wired ignores them instead: the topic is shared by every workspace in the account, so other workspaces' events
// arrive as soon as the subscription is confirmed, and unsubscribing then would undo the wiring.
type EventsWebhook struct{}

func (EventsWebhook) Store(r *web.Request) *web.Response {
	region, found, resp := findWebhookRegion(r)
	if resp != nil {
		return resp
	}
	msg, driver, resp := parseVerifiedSNS(r)
	if resp != nil {
		return resp
	}
	if !found || region.ArchivedAt != nil || (msg.Type == "Notification" && region.WiringStatus == models.WiringFailed) {
		return selfUnsubscribe(r, driver, msg)
	}
	if region.TopicARN == nil || *region.TopicARN != msg.TopicARN {
		return web.Abort(http.StatusForbidden)
	}
	if msg.Type == "Notification" && region.WiringStatus != models.WiringReady {
		return web.Text("")
	}

	switch msg.Type {
	case "SubscriptionConfirmation":
		if err := driver.ConfirmSubscription(r, msg.SubscribeURL); err != nil {
			return web.Fail(err)
		}
	case "Notification":
		if err := ingest.Ingest(r, &region, msg); err != nil {
			return web.Fail(err)
		}
	}

	return web.Text("")
}

// InboundWebhook receives Amazon SNS HTTPS notifications for a region's inbound SES emails.
// Notifications for deleted or archived regions, or ones that don't receive, self-unsubscribe via SNS's
// UnsubscribeURL. One whose receiving is still being wired ignores them, as EventsWebhook does.
type InboundWebhook struct{}

func (InboundWebhook) Store(r *web.Request) *web.Response {
	region, found, resp := findWebhookRegion(r)
	if resp != nil {
		return resp
	}
	msg, driver, resp := parseVerifiedSNS(r)
	if resp != nil {
		return resp
	}
	inactive := !found || region.ArchivedAt != nil ||
		(msg.Type == "Notification" && (region.ReceivingStatus == nil || *region.ReceivingStatus == models.WiringFailed))
	if inactive {
		return selfUnsubscribe(r, driver, msg)
	}
	if region.InboundTopicARN == nil || *region.InboundTopicARN != msg.TopicARN {
		return web.Abort(http.StatusForbidden)
	}
	if msg.Type == "Notification" && *region.ReceivingStatus != models.WiringReady {
		return web.Text("")
	}

	switch msg.Type {
	case "SubscriptionConfirmation":
		if err := driver.ConfirmSubscription(r, msg.SubscribeURL); err != nil {
			return web.Fail(err)
		}
	case "Notification":
		if err := inbound.Receive(r, &region, msg); err != nil {
			return web.Fail(err)
		}
	}

	return web.Text("")
}

// OnboardingWebhook receives Amazon SNS HTTPS notifications for CloudFormation one-click onboarding callbacks.
type OnboardingWebhook struct{}

func (OnboardingWebhook) Store(r *web.Request) *web.Response {
	setup, err := onboarding.OfServer(r)
	if err != nil {
		return web.Fail(err)
	}
	if setup == nil {
		return web.Abort(http.StatusNotFound)
	}
	msg, driver, resp := parseVerifiedSNS(r)
	if resp != nil {
		return resp
	}
	if !setup.OwnsTopic(msg.TopicARN) {
		return web.Abort(http.StatusForbidden)
	}

	switch msg.Type {
	case "SubscriptionConfirmation":
		if err := driver.ConfirmSubscription(r, msg.SubscribeURL); err != nil {
			return web.Fail(err)
		}
	case "Notification":
		if err := onboarding.HandleNotification(r, msg); err != nil {
			return web.Fail(err)
		}
	}

	return web.Text("")
}

func findWebhookRegion(r *web.Request) (models.ConnectionRegion, bool, *web.Response) {
	id, err := uuid.Parse(r.PathValue("connection_region"))
	if err != nil {
		return models.ConnectionRegion{}, false, web.Abort(http.StatusNotFound)
	}
	region, err := model.Find[models.ConnectionRegion](r, id)
	if db.IsNotFound(err) {
		return models.ConnectionRegion{}, false, nil
	}
	if err != nil {
		return models.ConnectionRegion{}, false, web.Fail(err)
	}

	return region, true, nil
}

func selfUnsubscribe(r *web.Request, driver aws.Driver, msg aws.SNSMessage) *web.Response {
	if msg.Type == "Notification" && msg.UnsubscribeURL != "" {
		if err := driver.UnsubscribeURL(r, msg.UnsubscribeURL); err != nil {
			slog.WarnContext(r, "couldn't self-unsubscribe stale SNS webhook", "topic", msg.TopicARN, "error", err)
		}
	}

	return web.Text("")
}

func parseVerifiedSNS(r *web.Request) (aws.SNSMessage, aws.Driver, *web.Response) {
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		return aws.SNSMessage{}, nil, web.Fail(err)
	}
	msg, err := aws.ParseSNSMessage(body)
	if err != nil {
		return aws.SNSMessage{}, nil, web.Abort(http.StatusBadRequest)
	}
	driver, err := services.From(r).AWS()
	if err != nil {
		return aws.SNSMessage{}, nil, web.Fail(err)
	}
	if err := driver.VerifySNS(r, msg); err != nil {
		return aws.SNSMessage{}, nil, web.Abort(http.StatusUnauthorized)
	}

	return msg, driver, nil
}
