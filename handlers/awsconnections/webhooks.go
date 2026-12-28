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
// Notifications for archived or failed regions self-unsubscribe via SNS's UnsubscribeURL. A region still
// being wired ignores them instead: the topic is shared by every workspace in the account, so other workspaces' events
// arrive as soon as the subscription is confirmed, and unsubscribing then would undo the wiring.
type EventsWebhook struct{}

func (EventsWebhook) Store(r *web.Request) *web.Response {
	return handleRegionWebhook(r,
		func(region *models.ConnectionRegion) (*string, *models.WiringStatus) {
			return region.TopicARN, &region.WiringStatus
		},
		func(region *models.ConnectionRegion, msg aws.SNSMessage) error {
			return ingest.Ingest(r, region, msg)
		},
	)
}

// InboundWebhook receives Amazon SNS HTTPS notifications for a region's inbound SES emails.
// Notifications for archived regions, or ones that don't receive, self-unsubscribe via SNS's
// UnsubscribeURL. One whose receiving is still being wired ignores them, as EventsWebhook does.
type InboundWebhook struct{}

func (InboundWebhook) Store(r *web.Request) *web.Response {
	return handleRegionWebhook(r,
		func(region *models.ConnectionRegion) (*string, *models.WiringStatus) {
			return region.InboundTopicARN, region.ReceivingStatus
		},
		func(region *models.ConnectionRegion, msg aws.SNSMessage) error {
			return inbound.Receive(r, region, msg)
		},
	)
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

	return dispatchSNS(r, driver, msg, func() error {
		return onboarding.HandleNotification(r, msg)
	})
}

func handleRegionWebhook(
	r *web.Request,
	channel func(*models.ConnectionRegion) (topicARN *string, status *models.WiringStatus),
	onNotification func(*models.ConnectionRegion, aws.SNSMessage) error,
) *web.Response {
	region, found, resp := findWebhookRegion(r)
	if resp != nil {
		return resp
	}
	msg, driver, resp := parseVerifiedSNS(r)
	if resp != nil {
		return resp
	}
	if !found {
		// Another database behind the same address may know the region, so this one can't end its subscription.
		return web.Text("")
	}
	topicARN, status := channel(&region)
	inactive := region.ArchivedAt != nil ||
		(msg.Type == "Notification" && (status == nil || *status == models.WiringFailed))
	if inactive {
		return selfUnsubscribe(r, driver, msg)
	}
	if topicARN == nil || *topicARN != msg.TopicARN {
		return web.Abort(http.StatusForbidden)
	}
	if msg.Type == "Notification" && *status != models.WiringReady {
		return web.Text("")
	}

	return dispatchSNS(r, driver, msg, func() error {
		return onNotification(&region, msg)
	})
}

func dispatchSNS(r *web.Request, driver aws.Driver, msg aws.SNSMessage, onNotification func() error) *web.Response {
	switch msg.Type {
	case "SubscriptionConfirmation":
		if err := driver.ConfirmSubscription(r, msg.SubscribeURL); err != nil {
			return web.Fail(err)
		}
	case "Notification":
		if err := onNotification(); err != nil {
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
