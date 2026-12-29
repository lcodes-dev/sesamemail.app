package actions

import (
	"context"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"uuid"

	"app/aws/iam"
	"app/dns"
	"app/models"
	"app/services"
	"app/workflows"
)

// DeliveryMode is how email reaches an inbox.
type DeliveryMode string

const (
	// DeliveryDirect is the domain's own MX pointing at SES.
	DeliveryDirect DeliveryMode = "direct"
	// DeliveryForwarded is the customer's current email forwarding the address to the in. sub-domain.
	DeliveryForwarded DeliveryMode = "forward"
	// DeliverySubDomain is people writing to the in. address itself.
	DeliverySubDomain DeliveryMode = "subdomain"
)

type NewInbox struct {
	Name          string
	LocalPart     string
	IdentityID    uuid.UUID
	Kind          models.InboxKind
	Forwarded     bool
	Direct        bool
	AutoReply     bool
	AutoReplyText *string
}

// CreateInbox checks permissions and uniqueness, wires direct or sub-domain receiving, and creates the inbox.
func CreateInbox(ctx context.Context, user *models.User, workspace *models.Workspace, input NewInbox) (models.Inbox, error) {
	if services.From(ctx).Sesame.TemplateBucketURL() != "" {
		connection, err := models.ConnectionOf(ctx, workspace)
		if err != nil {
			return models.Inbox{}, err
		}
		if connection != nil && connection.Lacks(iam.ReceivingSince) {
			return models.Inbox{}, Invalid("identity_id", "Update Sesame's AWS permissions first, so it can receive email.")
		}
	}

	domain, err := model.Find[models.Identity](ctx, input.IdentityID)
	if err != nil {
		return models.Inbox{}, err
	}
	taken, err := model.Query[models.Inbox]().WhereEq("identity_id", domain.ID).WhereEq("local_part", input.LocalPart).Exists(ctx)
	if err != nil {
		return models.Inbox{}, err
	}
	if taken {
		return models.Inbox{}, Invalid("local_part", input.LocalPart+"@"+domain.Name+" already has an inbox.")
	}

	direct := domain.ReceivesDirectly || input.Direct
	switch {
	case direct && !domain.ReceivesDirectly:
		if err := EnableDirectReceiving(ctx, &domain, "identity_id"); err != nil {
			return models.Inbox{}, err
		}
	case direct:
		if err := EnableReceiving(ctx, &domain); err != nil {
			return models.Inbox{}, err
		}
	default:
		if _, err := Receive(ctx, user, workspace, &domain, "identity_id"); err != nil {
			return models.Inbox{}, err
		}
	}

	inbox := models.Inbox{
		WorkspaceID:   workspace.ID,
		IdentityID:    domain.ID,
		Name:          input.Name,
		LocalPart:     input.LocalPart,
		Kind:          input.Kind,
		Forwarded:     input.Forwarded && !direct,
		AutoReply:     input.AutoReply,
		AutoReplyText: input.AutoReplyText,
	}

	return inbox, model.Create(ctx, &inbox)
}

// EnableDirectReceiving points the whole domain at Sesame, returning an input error on field if the domain already
// gets email elsewhere.
func EnableDirectReceiving(ctx context.Context, domain *models.Identity, field string) error {
	if domain.Imported {
		return Invalid(field, domain.Name+" was imported from your AWS account, so Sesame never points its MX at SES. "+
			"Forward the address or use a Sesame address instead.")
	}
	existing, err := ExistingMail(ctx, domain)
	if err != nil {
		return err
	}
	if len(existing) > 0 {
		return Invalid(field, domain.Name+" already gets email through "+strings.Join(existing, ", ")+
			". Receiving it all in Sesame would cut that off, so forward the address instead.")
	}

	return ReceiveDirectly(ctx, domain)
}

// ChangeInboxDelivery switches how email reaches an inbox. Receiving directly covers the whole domain, so it changes
// every inbox there.
func ChangeInboxDelivery(ctx context.Context, user *models.User, workspace *models.Workspace, inbox *models.Inbox, domain *models.Identity, mode DeliveryMode) error {
	switch {
	case mode == DeliveryDirect && !domain.ReceivesDirectly:
		if err := EnableDirectReceiving(ctx, domain, "mode"); err != nil {
			return err
		}
	case mode != DeliveryDirect:
		if domain.ReceivesDirectly {
			if err := stopReceivingDirectly(ctx, domain, "mode"); err != nil {
				return err
			}
		}
		if _, err := Receive(ctx, user, workspace, domain, "mode"); err != nil {
			return err
		}
	}

	if forwarded := mode == DeliveryForwarded; inbox.Forwarded != forwarded {
		return model.Update(ctx, inbox, db.Values{
			"forwarded":            forwarded,
			"forward_set_up_at":    nil,
			"forward_confirmed_at": nil,
			"forward_code":         nil,
			"forward_link":         nil,
		})
	}

	return nil
}

// CheckInboundMx is the MX record of a directly receiving domain, checked again until it's in place.
func CheckInboundMx(ctx context.Context, domain *models.Identity) (*models.DnsRecord, error) {
	if !domain.ReceivesDirectly {
		return nil, nil
	}
	record, err := model.Related[models.DnsRecord](domain, "dns_records").WhereEq("purpose", dns.InboundMx).First(ctx)
	if db.IsNotFound(err) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	if record.Status != models.RecordVerified {
		answers, _ := services.From(ctx).DNS.Lookup(ctx, record.RecordType, record.Host)
		if dns.InboundMxFor(domain.Name, domain.Region).SatisfiedBy(answers) {
			if err := model.Update(ctx, &record, db.Values{"status": models.RecordVerified, "checked_at": date.Now(ctx)}); err != nil {
				return nil, err
			}
		}
	}

	return &record, nil
}

// FirstEmailTo is the first email the inbox received. Once forwarding or receiving directly, only an email written
// to the address people use proves that works, so one sent to the in. address doesn't count.
func FirstEmailTo(ctx context.Context, inbox *models.Inbox, domain *models.Identity) (*models.ConversationMessage, error) {
	address := inbox.Address(domain.Name)
	message, err := model.Query[models.ConversationMessage]().
		WhereIn("conversation_id", model.Related[models.Conversation](inbox, "conversations").Select("id")).
		WhereEq("kind", models.InboundMessage).
		When(inbox.Forwarded || domain.ReceivesDirectly, func(q *model.Builder[models.ConversationMessage]) *model.Builder[models.ConversationMessage] {
			return q.WhereGroup(func(q *model.Builder[models.ConversationMessage]) *model.Builder[models.ConversationMessage] {
				return q.WhereJSONContains("to_addresses", address).
					OrWhereGroup(func(q *model.Builder[models.ConversationMessage]) *model.Builder[models.ConversationMessage] {
						return q.WhereJSONContains("cc_addresses", address)
					})
			})
		}).
		OrderBy("created_at").
		First(ctx)
	if db.IsNotFound(err) {
		return nil, nil
	}

	return &message, err
}

// DeleteInbox deletes the inbox and its conversations. When it was the domain's last inbox, Sesame stops receiving
// the domain's email first, by removing its receipt rule; adding an inbox again puts the rule back.
func DeleteInbox(ctx context.Context, inbox *models.Inbox) error {
	others, err := model.Query[models.Inbox]().WhereEq("identity_id", inbox.IdentityID).WhereNe("id", inbox.ID).Exists(ctx)
	if err != nil {
		return err
	}
	if !others {
		if err := stopReceiving(ctx, inbox.IdentityID); err != nil {
			return err
		}
	}

	sent, err := model.Query[models.ConversationMessage]().
		WhereEq("kind", models.OutboundMessage).
		WhereIn("conversation_id", model.Query[models.Conversation]().WhereEq("inbox_id", inbox.ID).Select("id")).
		WhereJSONLength("attachments", ">", 0).
		Get(ctx)
	if err != nil {
		return err
	}
	if err := model.Delete(ctx, inbox); err != nil {
		return err
	}
	var attachments []models.Attachment
	for _, message := range sent {
		attachments = append(attachments, message.Attachments.V...)
	}
	DeleteAttachments(ctx, attachments)

	return nil
}

// stopReceiving removes the receipt rule that brings the domain's email to Sesame: the domain's own when it
// receives directly, else its in. sub-domain's.
func stopReceiving(ctx context.Context, domainID uuid.UUID) error {
	domain, err := model.Find[models.Identity](ctx, domainID)
	if err != nil {
		return err
	}
	if domain.ReceivesDirectly {
		return removeReceiptRule(ctx, &domain, "inbox")
	}
	subDomain, err := models.SubDomainOf(ctx, &domain)
	if subDomain == nil || err != nil {
		return err
	}

	return removeReceiptRule(ctx, subDomain, "inbox")
}

// removeReceiptRule deletes the identity's receipt rule from its region's rule set. A rule of that name that isn't
// Sesame's own stays: another Sesame on the same AWS account may still receive with it.
func removeReceiptRule(ctx context.Context, identity *models.Identity, field string) error {
	region, err := model.Find[models.ConnectionRegion](ctx, identity.ConnectionRegionID)
	if err != nil || region.InboundRuleSet == nil {
		return err
	}
	driver, err := services.From(ctx).AWS()
	if err != nil {
		return err
	}
	rules, err := driver.ReceiptRules(ctx, identity.Target(), *region.InboundRuleSet)
	if err != nil {
		return permissionsFirst(err, field)
	}
	bucket, err := inboundBucketOf(ctx, &region)
	if err != nil {
		return err
	}
	if workflows.ForeignRule(identity, *region.InboundRuleSet, rules, bucket) != nil {
		return nil
	}

	return driver.DeleteReceiptRule(ctx, identity.Target(), *region.InboundRuleSet, workflows.RuleName(identity))
}
