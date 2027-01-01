package actions

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net/url"
	"slices"
	"strings"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/queue"
	"go.laravel.com/str"

	"uuid"

	"app/billing"
	"app/dns"
	"app/events"
	"app/links"
	"app/models"
	"app/segments"
	"app/services"
)

type NewCampaign struct {
	Name              string
	ListID            uuid.UUID
	FromAddress       string
	TemplateVersionID uuid.UUID
	SubjectOverride   *string
	ReplyInboxID      *uuid.UUID
	ScheduledAt       *time.Time
	SkipUnengaged     *bool
	LinkTags          *links.Tags
	// SegmentID or Filter narrow the list down; without either everyone on it gets the email.
	SegmentID *uuid.UUID
	Filter    *models.Filter
	// SubjectTest compares subject lines; without one everybody gets the email's own.
	SubjectTest *NewSubjectTest
	// Pace is how fast it grows at each provider; without one it goes at its sender's.
	Pace *ChosenPace
	// Publish puts it in the list's public archive once it starts.
	Publish bool
	Launch  bool
	// SendAnyway launches it although some of its links don't work.
	SendAnyway bool
}

type preparedCampaign struct {
	sender          models.Identity
	filter          *db.JSON[models.Filter]
	subjects        []string
	subjectOverride *string
}

// prepareCampaign validates the approved template, sender, optional reply inbox, audience and subject test.
func prepareCampaign(ctx context.Context, workspace *models.Workspace, input NewCampaign) (preparedCampaign, error) {
	approved, err := model.Related[models.Template](workspace, "templates").
		WhereEq("kind", models.TemplateMarketing).
		WhereEq("approved_version_id", input.TemplateVersionID).
		Exists(ctx)
	if err != nil {
		return preparedCampaign{}, err
	}
	if !approved {
		return preparedCampaign{}, Invalid("template_version_id", "Pick an approved marketing email.")
	}

	sender, err := findSendingIdentity(ctx, workspace, input.FromAddress, "")
	if refused, ok := errors.AsType[*SendError](err); ok {
		return preparedCampaign{}, Invalid("from_address", refused.Message)
	} else if err != nil {
		return preparedCampaign{}, err
	}

	if input.ReplyInboxID != nil {
		gate, err := billing.GateOf(ctx, workspace)
		if err != nil {
			return preparedCampaign{}, err
		}
		allowed := gate.Has(models.Mailboxes)
		if allowed {
			allowed, err = model.Related[models.Inbox](workspace, "inboxes").WhereEq("id", *input.ReplyInboxID).Exists(ctx)
			if err != nil {
				return preparedCampaign{}, err
			}
		}
		if !allowed {
			return preparedCampaign{}, Invalid("reply_inbox_id", "Pick one of this workspace's inboxes.")
		}
	}

	filter, err := chosenFilter(ctx, workspace, input)
	if err != nil {
		return preparedCampaign{}, err
	}
	subjects, err := subjectsOf(input.SubjectTest)
	if err != nil {
		return preparedCampaign{}, err
	}
	subjectOverride := input.SubjectOverride
	if subjectOverride != nil && strings.TrimSpace(*subjectOverride) == "" {
		subjectOverride = nil
	}

	return preparedCampaign{sender: sender, filter: filter, subjects: subjects, subjectOverride: subjectOverride}, nil
}

// CreateCampaign validates the approved template, sender, and optional reply inbox, creates the campaign in one
// insert, and launches it when requested — all in one transaction.
func CreateCampaign(ctx context.Context, workspace *models.Workspace, user *models.User, input NewCampaign) (models.Campaign, error) {
	parts, err := prepareCampaign(ctx, workspace, input)
	if err != nil {
		return models.Campaign{}, err
	}

	if input.Launch {
		if reason, err := launchReady(ctx, workspace, &parts.sender, input.FromAddress); err != nil {
			return models.Campaign{}, err
		} else if reason != "" {
			return models.Campaign{}, Invalid("campaign", reason)
		}
		if !input.SendAnyway {
			if err := refuseBrokenLinks(ctx, input.TemplateVersionID); err != nil {
				return models.Campaign{}, err
			}
		}
	}

	return db.TransactionValue(ctx, func(ctx context.Context) (models.Campaign, error) {
		campaign := models.Campaign{
			WorkspaceID:       workspace.ID,
			Name:              input.Name,
			Status:            models.CampaignDraft,
			ListID:            &input.ListID,
			TemplateVersionID: &input.TemplateVersionID,
			FromAddress:       input.FromAddress,
			IdentityID:        &parts.sender.ID,
			Region:            parts.sender.Region,
			SubjectOverride:   parts.subjectOverride,
			ReplyInboxID:      input.ReplyInboxID,
			ScheduledAt:       input.ScheduledAt,
			SkipUnengaged:     input.SkipUnengaged,
			LinkTags:          linkTags(input.LinkTags),
			SegmentID:         input.SegmentID,
			AudienceFilter:    parts.filter,
			SendsBrokenLinks:  input.Launch && input.SendAnyway,
			CreatedBy:         &user.ID,
		}
		if input.Publish {
			campaign.PublishedAt = new(date.Now(ctx))
		}
		if len(parts.subjects) > 0 {
			campaign.SubjectTest = new(db.NewJSON(input.SubjectTest.SubjectTest))
		}
		if err := model.Create(ctx, &campaign); err != nil {
			return campaign, err
		}
		if err := addVariants(ctx, &campaign, parts.subjects); err != nil {
			return campaign, err
		}
		if input.Pace != nil {
			if err := ChangeCampaignPace(ctx, &campaign, &parts.sender, user, *input.Pace); err != nil {
				return campaign, err
			}
		}
		if campaign.SendsBrokenLinks {
			if err := auditBrokenLinks(ctx, &campaign, user); err != nil {
				return campaign, err
			}
		}
		if input.Launch {
			if err := LaunchCampaign(ctx, &campaign, &parts.sender); err != nil {
				return campaign, err
			}
		}

		return campaign, nil
	})
}

// UpdateCampaignDraft changes a campaign that hasn't started, rescheduling it when its time changes.
func UpdateCampaignDraft(ctx context.Context, workspace *models.Workspace, campaign *models.Campaign, user *models.User, input NewCampaign) error {
	if !campaign.Editable() {
		if campaign.Relayed() {
			return Invalid("campaign", "Campaigns sent by another app can’t be edited.")
		}
		return Invalid("campaign", "This campaign has already started, so it can’t be edited.")
	}
	parts, err := prepareCampaign(ctx, workspace, input)
	if err != nil {
		return err
	}
	wasScheduled := campaign.Status == models.CampaignScheduled
	scheduledChanged := !sameTime(campaign.ScheduledAt, input.ScheduledAt)
	now := date.Now(ctx)

	err = db.Transaction(ctx, func(ctx context.Context) error {
		values := db.Values{
			"name":                input.Name,
			"list_id":             input.ListID,
			"template_version_id": input.TemplateVersionID,
			"from_address":        input.FromAddress,
			"identity_id":         parts.sender.ID,
			"region":              parts.sender.Region,
			"subject_override":    parts.subjectOverride,
			"reply_inbox_id":      input.ReplyInboxID,
			"scheduled_at":        input.ScheduledAt,
			"segment_id":          input.SegmentID,
			"winner_variant_id":   nil,
			"test_ends_at":        nil,
			"sends_broken_links":  false,
		}
		if input.SkipUnengaged != nil {
			values["skip_unengaged"] = *input.SkipUnengaged
		}
		if parts.filter != nil {
			values["audience_filter"] = *parts.filter
		} else {
			values["audience_filter"] = nil
		}
		if input.LinkTags != nil {
			values["link_tags"] = *linkTags(input.LinkTags)
		} else {
			values["link_tags"] = nil
		}
		if len(parts.subjects) > 0 {
			values["subject_test"] = db.NewJSON(input.SubjectTest.SubjectTest)
		} else {
			values["subject_test"] = nil
		}
		if input.Publish {
			if campaign.PublishedAt == nil {
				values["published_at"] = now
			}
		} else {
			values["published_at"] = nil
		}
		if wasScheduled && input.ScheduledAt == nil {
			values["status"] = models.CampaignDraft
		}
		if err := model.Update(ctx, campaign, values); err != nil {
			return err
		}
		if wasScheduled && input.ScheduledAt != nil {
			if err := freezeSegment(ctx, campaign); err != nil {
				return err
			}
		}
		if _, err := model.Query[models.CampaignVariant]().WhereEq("campaign_id", campaign.ID).Delete(ctx); err != nil {
			return err
		}
		if err := addVariants(ctx, campaign, parts.subjects); err != nil {
			return err
		}
		if input.Pace == nil {
			if campaign.Pace != nil {
				return model.Update(ctx, campaign, db.Values{"pace": nil})
			}
			return nil
		}
		if campaignPaceChanged(campaign, &parts.sender, input.Pace) {
			return ChangeCampaignPace(ctx, campaign, &parts.sender, user, *input.Pace)
		}

		return nil
	})
	if err != nil {
		return err
	}
	if wasScheduled && input.ScheduledAt != nil && scheduledChanged {
		if _, err := queue.DelayUntil(*input.ScheduledAt).Dispatch(ctx, LaunchScheduledCampaign{CampaignID: campaign.ID}); err != nil {
			return err
		}
		if recheck := input.ScheduledAt.Add(-recheckBefore); recheck.After(now) {
			if _, err := queue.DelayUntil(recheck).Dispatch(ctx, RecheckLinks{CampaignID: campaign.ID}); err != nil {
				return err
			}
		}
	}

	return nil
}

func sameTime(a, b *time.Time) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}

	return a.Equal(*b)
}

func campaignPaceChanged(campaign *models.Campaign, sender *models.Identity, pace *ChosenPace) bool {
	if pace == nil {
		return campaign.Pace != nil
	}
	if pace.ForSender || pace.Name == models.CustomPace {
		if campaign.Pace != nil {
			return true
		}
		if sender.Pace == nil || *sender.Pace != pace.Name {
			return true
		}
		if pace.Name != models.CustomPace {
			return false
		}
		if pace.Custom == nil || sender.CustomPace == nil {
			return true
		}
		chosen, current := *pace.Custom, sender.CustomPace.V

		return chosen.Start != current.Start || chosen.Growth != current.Growth || chosen.Every != current.Every ||
			chosen.Max != current.Max || !maps.Equal(chosen.Starts, current.Starts)
	}
	if campaign.Pace == nil {
		return sender.Pace == nil || *sender.Pace != pace.Name
	}

	return *campaign.Pace != pace.Name
}

// DuplicateCampaign copies a campaign's content and settings into a fresh draft.
func DuplicateCampaign(ctx context.Context, workspace *models.Workspace, campaign *models.Campaign, user *models.User) (models.Campaign, error) {
	if campaign.Relayed() || campaign.ListID == nil || campaign.TemplateVersionID == nil {
		return models.Campaign{}, Invalid("campaign", "Campaigns sent by another app can’t be duplicated.")
	}
	variants, err := model.Related[models.CampaignVariant](campaign, "variants").OrderBy("position").Get(ctx)
	if err != nil {
		return models.Campaign{}, err
	}
	now := date.Now(ctx)
	var pace *models.PaceName
	if campaign.Pace != nil {
		own := *campaign.Pace
		pace = &own
	}

	return db.TransactionValue(ctx, func(ctx context.Context) (models.Campaign, error) {
		copied := models.Campaign{
			WorkspaceID:       workspace.ID,
			Name:              clip(campaign.Name+" (copy)", 255),
			Status:            models.CampaignDraft,
			ListID:            campaign.ListID,
			TemplateVersionID: campaign.TemplateVersionID,
			FromAddress:       campaign.FromAddress,
			IdentityID:        campaign.IdentityID,
			Region:            campaign.Region,
			SubjectOverride:   campaign.SubjectOverride,
			ReplyInboxID:      campaign.ReplyInboxID,
			SkipUnengaged:     campaign.SkipUnengaged,
			SegmentID:         campaign.SegmentID,
			Pace:              pace,
			CreatedBy:         &user.ID,
		}
		if campaign.LinkTags != nil {
			tags := db.NewJSON(campaign.LinkTags.V)
			copied.LinkTags = &tags
		}
		if campaign.AudienceFilter != nil {
			filter := db.NewJSON(campaign.AudienceFilter.V)
			copied.AudienceFilter = &filter
		}
		if campaign.SubjectTest != nil {
			test := db.NewJSON(campaign.SubjectTest.V)
			copied.SubjectTest = &test
		}
		if campaign.PublishedAt != nil {
			copied.PublishedAt = &now
		}
		if err := model.Create(ctx, &copied); err != nil {
			return copied, err
		}
		subjects := make([]string, len(variants))
		for i, variant := range variants {
			subjects[i] = variant.Subject
		}
		if err := addVariants(ctx, &copied, subjects); err != nil {
			return copied, err
		}

		return copied, nil
	})
}

// SendCampaignTest sends a campaign's email to one address, as the chosen contact would see it.
func SendCampaignTest(ctx context.Context, workspace *models.Workspace, campaign *models.Campaign, toEmail string) (string, error) {
	if campaign.Relayed() || campaign.TemplateVersionID == nil {
		return "", Invalid("campaign", "Send the test from the app this campaign comes from.")
	}
	sender, err := findSendingIdentity(ctx, workspace, campaign.FromAddress, "")
	if refused, ok := errors.AsType[*SendError](err); ok {
		return "", Invalid("campaign", refused.Message)
	} else if err != nil {
		return "", err
	}
	version, err := model.Find[models.TemplateVersion](ctx, *campaign.TemplateVersionID)
	if err != nil {
		return "", err
	}
	toEmail = strings.ToLower(strings.TrimSpace(toEmail))
	vars, err := campaignTestVars(ctx, workspace, toEmail)
	if err != nil {
		return "", err
	}
	subject := version.Subject
	if campaign.SubjectOverride != nil {
		subject = *campaign.SubjectOverride
	} else if variant, err := model.Related[models.CampaignVariant](campaign, "variants").OrderBy("position").First(ctx); err == nil {
		subject = variant.Subject
	} else if !db.IsNotFound(err) {
		return "", err
	}
	html, err := TaggedCampaignHTML(ctx, campaign, version.HTML)
	if err != nil {
		return "", err
	}
	rendered, err := RenderParts(subject, html, version.Text, vars)
	if err != nil {
		return "", Invalid("campaign", "The email doesn’t render: "+err.Error())
	}

	return SendTestEmail(ctx, workspace, &sender, campaign.FromAddress, toEmail, "[Test] "+rendered.Subject, &rendered.HTML, rendered.Text)
}

func campaignTestVars(ctx context.Context, workspace *models.Workspace, email string) (map[string]any, error) {
	contact, err := model.Related[models.Contact](workspace, "contacts").WhereEq("email", email).First(ctx)
	if db.IsNotFound(err) {
		return SampleVars(ctx, workspace)
	} else if err != nil {
		return nil, err
	}

	return ContactVars(contact.Email, contact.Name, contact.Attributes.V, "#", "#"), nil
}

// TaggedCampaignHTML is the email's source with the campaign's UTM tags in its links, so each recipient's copy has them.
func TaggedCampaignHTML(ctx context.Context, campaign *models.Campaign, html string) (string, error) {
	if campaign.LinkTags == nil {
		return html, nil
	}
	tags := campaign.LinkTags.V
	if tags.Campaign == "" {
		tags.Campaign = str.Slug(campaign.Name)
	}
	domains, err := model.Query[models.Identity]().
		WhereEq("workspace_id", campaign.WorkspaceID).
		WhereEq("kind", models.DomainIdentity).
		Pluck[string](ctx, "name")
	if err != nil {
		return "", err
	}
	for i, domain := range domains {
		domains[i] = dns.OrganizationalDomain(domain)
	}

	return tags.Apply(html, domains), nil
}

// chosenFilter is the filter made for this campaign, after checking it and the segment it could have instead.
func chosenFilter(ctx context.Context, workspace *models.Workspace, input NewCampaign) (*db.JSON[models.Filter], error) {
	if input.SegmentID != nil {
		ours, err := model.Query[models.Segment]().WhereEq("id", *input.SegmentID).WhereEq("workspace_id", workspace.ID).
			WhereEq("list_id", input.ListID).Exists(ctx)
		if err != nil {
			return nil, err
		}
		if !ours {
			return nil, Invalid("segment_id", "Pick one of the list's segments.")
		}
		return nil, nil
	}
	if input.Filter == nil || len(input.Filter.Conditions) == 0 {
		return nil, nil
	}
	_, _, err := segments.Compile(ctx, input.ListID, *input.Filter)
	if wrong, ok := errors.AsType[segments.Invalid](err); ok {
		return nil, Invalid("filter", string(wrong))
	} else if err != nil {
		return nil, err
	}
	stored := db.NewJSON(*input.Filter)

	return &stored, nil
}

// freezeSegment copies the segment's filter to the campaign, so editing the segment later doesn't change who gets it.
func freezeSegment(ctx context.Context, campaign *models.Campaign) error {
	if campaign.SegmentID == nil {
		return nil
	}
	segment, err := model.Find[models.Segment](ctx, *campaign.SegmentID)
	if err != nil {
		return err
	}

	return model.Update(ctx, campaign, db.Values{"audience_filter": segment.Filter})
}

// campaignReady checks what a campaign needs to start, at launch and again when a scheduled one comes due. A
// non-empty reason means it can't start.
func campaignReady(ctx context.Context, campaign *models.Campaign) (sender models.Identity, reason string, err error) {
	workspace, err := model.Find[models.Workspace](ctx, campaign.WorkspaceID)
	if err != nil {
		return sender, "", err
	}
	sender, err = findSendingIdentity(ctx, &workspace, campaign.FromAddress, "")
	if _, refused := errors.AsType[*SendError](err); refused {
		return sender, campaign.FromAddress + " isn't a verified sender any more.", nil
	} else if err != nil {
		return sender, "", err
	}
	if reason, err := launchReady(ctx, &workspace, &sender, campaign.FromAddress); err != nil || reason != "" {
		return sender, reason, err
	}
	if campaign.Relayed() {
		return sender, "", nil
	}
	approved, err := model.Query[models.TemplateApproval]().WhereEq("template_version_id", *campaign.TemplateVersionID).Exists(ctx)
	if err != nil {
		return sender, "", err
	}
	if !approved {
		return sender, "This version of the email isn't approved.", nil
	}

	return sender, "", nil
}

// CanSendMarketing is the sender of the workspace's bulk email from an address, or why it can't have any.
func CanSendMarketing(ctx context.Context, workspace *models.Workspace, from string) (reason string, err error) {
	sender, err := findSendingIdentity(ctx, workspace, from, "")
	if refused, ok := errors.AsType[*SendError](err); ok {
		return refused.Message, nil
	} else if err != nil {
		return "", err
	}

	return launchReady(ctx, workspace, &sender, from)
}

// CanSend is why the workspace can't send account email from an address, or "".
func CanSend(ctx context.Context, workspace *models.Workspace, from string) (string, error) {
	_, err := OpenAdmission(ctx, workspace, from, "")
	if refused, ok := errors.AsType[*SendError](err); ok {
		return refused.Message, nil
	}

	return "", err
}

func launchReady(ctx context.Context, workspace *models.Workspace, sender *models.Identity, from string) (string, error) {
	if !publicAppURL(config.From(ctx).App.URL) {
		return "Sesame needs a public https address (APP_URL) so unsubscribe links work.", nil
	}
	gate, err := billing.GateOf(ctx, workspace)
	switch {
	case err != nil:
		return "", err
	case !gate.CanSend():
		return billing.Required, nil
	case !gate.Has(models.Marketing):
		return billing.MarketingRequired, nil
	}

	return authenticationGap(ctx, workspace, sender, from)
}

// authenticationGap is why the campaign's mail would fail DMARC, or "". Gmail, Yahoo and Microsoft reject bulk mail
// that fails it: the From domain needs a DMARC record and DKIM signatures of its own, which SES adds only for a
// verified domain, not for a lone verified address.
func authenticationGap(ctx context.Context, workspace *models.Workspace, sender *models.Identity, from string) (string, error) {
	domain := dns.DomainOf(from)
	if sender.Kind != models.DomainIdentity {
		signed, err := model.Related[models.Identity](workspace, "identities").
			WhereEq("kind", models.DomainIdentity).
			WhereEq("name", domain).
			WhereEq("region", sender.Region).
			WhereEq("status", models.IdentityVerified).
			Exists(ctx)
		if err != nil {
			return "", err
		}
		if !signed {
			return "Verify " + domain + " as a domain before sending campaigns from " + from +
				": without it the emails aren't DKIM-signed as " + domain + ", and Gmail and Yahoo reject bulk mail that fails DMARC.", nil
		}
	}

	published, err := dns.HasDmarc(ctx, services.From(ctx).DNS, domain)
	if err != nil {
		// A resolver hiccup shouldn't stop a launch; the mailbox providers will check DMARC themselves.
		slog.WarnContext(ctx, "couldn't look up DMARC", "domain", domain, "error", err)
		return "", nil
	}
	if !published {
		return "Add a DMARC record for " + dns.OrganizationalDomain(domain) + " before sending campaigns: a TXT record at _dmarc." +
			dns.OrganizationalDomain(domain) + " with " + dns.StarterDmarc + ". Gmail and Yahoo reject bulk mail without one.", nil
	}

	return "", nil
}

// refuseBrokenLinks stops a launch over links that don't work, on a field of its own so the form can offer to send
// anyway.
func refuseBrokenLinks(ctx context.Context, versionID uuid.UUID) error {
	reason, err := brokenLinks(ctx, versionID, linksStayGoodFor, launchBudget)
	if err != nil {
		return err
	}
	if reason != "" {
		return Invalid("links", reason)
	}

	return nil
}

func settleBrokenLinks(ctx context.Context, campaign *models.Campaign, user *models.User, sendAnyway bool) error {
	if campaign.SendsBrokenLinks || campaign.Relayed() {
		return nil
	}
	if !sendAnyway {
		return refuseBrokenLinks(ctx, *campaign.TemplateVersionID)
	}
	if err := model.Update(ctx, campaign, db.Values{"sends_broken_links": true}); err != nil {
		return err
	}

	return auditBrokenLinks(ctx, campaign, user)
}

func auditBrokenLinks(ctx context.Context, campaign *models.Campaign, user *models.User) error {
	_, err := models.Audit{
		ActorType: models.ActorUser, ActorID: &user.ID, Action: "campaign.broken_links_accepted",
		WorkspaceID: &campaign.WorkspaceID, TargetType: "campaign", TargetID: campaign.ID.String(),
		Summary: map[string]any{"name": campaign.Name},
	}.Record(ctx)

	return err
}

func linkTags(tags *links.Tags) *db.JSON[links.Tags] {
	if tags == nil {
		return nil
	}
	stored := db.NewJSON(*tags)

	return &stored
}

func publicAppURL(raw string) bool {
	parsed, err := url.Parse(raw)
	if err != nil {
		return false
	}

	return parsed.Scheme == "https" || IsLocalHost(parsed.Hostname())
}

// LaunchDraft schedules the draft, or starts it when it has no time set, once its sender can still send.
func LaunchDraft(ctx context.Context, campaign *models.Campaign, user *models.User, sendAnyway bool) error {
	if err := approveIssue(ctx, campaign, user); err != nil {
		return err
	}
	sender, reason, err := campaignReady(ctx, campaign)
	if err != nil {
		return err
	}
	if reason != "" {
		return Invalid("campaign", reason)
	}
	if err := settleBrokenLinks(ctx, campaign, user, sendAnyway); err != nil {
		return err
	}

	return LaunchCampaign(ctx, campaign, &sender)
}

// approveIssue takes sending an issue made from a feed as approving it: its campaign is where people review it.
func approveIssue(ctx context.Context, campaign *models.Campaign, user *models.User) error {
	if campaign.FeedID == nil {
		return nil
	}
	approved, err := model.Query[models.TemplateApproval]().WhereEq("template_version_id", *campaign.TemplateVersionID).Exists(ctx)
	if err != nil || approved {
		return err
	}
	version, err := model.Find[models.TemplateVersion](ctx, *campaign.TemplateVersionID)
	if err != nil {
		return err
	}
	if version.HasErrors() {
		return Invalid("campaign", "Fix the errors in this email first.")
	}
	template, err := model.Find[models.Template](ctx, version.TemplateID)
	if err != nil {
		return err
	}

	return Approve(ctx, &template, &version, user)
}

// LaunchCampaign starts the campaign now, or holds it until its time comes.
func LaunchCampaign(ctx context.Context, campaign *models.Campaign, sender *models.Identity) error {
	if err := freezeSegment(ctx, campaign); err != nil {
		return err
	}
	if campaign.ScheduledAt != nil && campaign.ScheduledAt.After(date.Now(ctx)) {
		if err := model.Update(ctx, campaign, db.Values{"status": models.CampaignScheduled}); err != nil {
			return err
		}
		if _, err := queue.DelayUntil(*campaign.ScheduledAt).Dispatch(ctx, LaunchScheduledCampaign{CampaignID: campaign.ID}); err != nil {
			return err
		}
		// One scheduled for sooner than that was checked just now.
		if campaign.Relayed() {
			return nil
		}
		recheck := campaign.ScheduledAt.Add(-recheckBefore)
		if !recheck.After(date.Now(ctx)) {
			return nil
		}
		_, err := queue.DelayUntil(recheck).Dispatch(ctx, RecheckLinks{CampaignID: campaign.ID})

		return err
	}

	return StartCampaign(ctx, campaign, sender)
}

// StartCampaign expands the audience into recipients once: subscribed, active, not suppressed. A second call
// does nothing.
func StartCampaign(ctx context.Context, campaign *models.Campaign, sender *models.Identity) error {
	now := date.Now(ctx)
	total, err := db.TransactionValue(ctx, func(ctx context.Context) (int64, error) {
		claimed, err := model.Query[models.Campaign]().
			WhereEq("id", campaign.ID).
			WhereIn("status", []models.CampaignStatus{models.CampaignDraft, models.CampaignScheduled}).
			Update(ctx, db.Values{"status": models.CampaignSending, "started_at": now, "identity_id": sender.ID, "region": sender.Region})
		if err != nil || claimed == 0 {
			return -1, err
		}
		if campaign.Relayed() {
			// The app already named everyone.
			return int64(campaign.Total), nil
		}

		// One insert-select, so a list of any size becomes recipients without loading it; the builder's InsertUsing
		// can't skip the rows a retried start already inserted.
		var filter *models.Filter
		if campaign.AudienceFilter != nil {
			filter = &campaign.AudienceFilter.V
		}
		audience, audienceArgs, err := segments.Audience(ctx, campaign.WorkspaceID, *campaign.ListID, filter)
		if err != nil {
			return 0, err
		}
		tier, tierArgs, err := models.TierSQL(ctx)
		if err != nil {
			return 0, err
		}
		// Those most likely to open go first, since mailbox providers judge a campaign by its first emails. Within a
		// tier each provider's recipients are spread evenly, so no provider takes a long burst. People who stopped
		// engaging are kept as skipped, so the campaign shows who it left out.
		inserted, err := db.Exec(ctx, `
			insert into campaign_recipients
				(id, campaign_id, workspace_id, contact_id, email, provider, tier, status, last_error, next_attempt_at, created_at, updated_at)
			select gen_random_uuid(), ?, ?, reached.id, reached.email, reached.provider, reached.tier,
				case when ? and reached.tier = 'D' or reached.unreachable then ? else ? end,
				case when reached.unreachable then ? when ? and reached.tier = 'D' then ? end,
				?::timestamptz - interval '4000 seconds'
					+ (ascii(reached.tier) - ascii('A')) * interval '1000 seconds'
					+ (row_number() over spread - 0.5) / count(*) over (partition by reached.tier, reached.provider)
						* interval '999 seconds',
				?, ?
			from (
				select people.id, people.email, people.tier, coalesce(email_domains.provider, 'other') as provider,
				       email_domains.has_mx is false as unreachable
				from (select contacts.id, contacts.email, contacts.domain, `+tier+` as tier `+audience+`) people
				left join email_domains on email_domains.domain = people.domain
			) reached
			window spread as (partition by reached.tier, reached.provider order by reached.id)
			on conflict do nothing`,
			slices.Concat([]any{
				campaign.ID, campaign.WorkspaceID,
				campaign.SkipsUnengaged(), models.RecipientSkipped, models.RecipientQueued,
				unreachableReason, campaign.SkipsUnengaged(), unengagedReason,
				now, now, now,
			}, tierArgs, audienceArgs)...)
		if err != nil {
			return 0, err
		}
		total, err := inserted.RowsAffected()
		if err != nil {
			return 0, err
		}
		if err := assignVariants(ctx, campaign, now); err != nil {
			return 0, err
		}
		values := db.Values{"total": total}
		if total == 0 {
			values["status"] = models.CampaignCompleted
			values["completed_at"] = now
		}
		_, err = model.Query[models.Campaign]().WhereEq("id", campaign.ID).Update(ctx, values)

		return total, err
	})
	if err != nil || total < 0 {
		return err
	}

	if *campaign, err = model.Find[models.Campaign](ctx, campaign.ID); err != nil {
		return err
	}
	if err := campaign.Announce(ctx, events.CampaignStarted); err != nil {
		return err
	}
	if total > 0 {
		return dispatchCampaignFeed(ctx, campaign.ID)
	}

	return nil
}

const (
	unengagedReason   = "not engaged lately"
	unreachableReason = "its domain receives no email"
)

// LaunchDueCampaigns starts scheduled campaigns whose time has come; one that can no longer start is paused with
// the reason logged.
func LaunchDueCampaigns(ctx context.Context) error {
	due, err := model.Query[models.Campaign]().
		WhereEq("status", models.CampaignScheduled).
		Where("scheduled_at", "<=", date.Now(ctx)).
		Get(ctx)
	if err != nil {
		return err
	}

	for i := range due {
		if err := startScheduledCampaign(ctx, &due[i]); err != nil {
			return err
		}
	}

	return nil
}

func startScheduledCampaign(ctx context.Context, campaign *models.Campaign) error {
	sender, reason, err := campaignReady(ctx, campaign)
	if err != nil {
		return err
	}
	if reason != "" {
		slog.WarnContext(ctx, "scheduled campaign couldn't start", "campaign", campaign.ID, "reason", reason)
		return pauseBeforeStart(ctx, campaign, reason)
	}
	if !campaign.SendsBrokenLinks && !campaign.Relayed() {
		if reason, err := brokenLinks(ctx, *campaign.TemplateVersionID, 2*recheckBefore, jobBudget); err != nil {
			return err
		} else if reason != "" {
			return pauseBeforeStart(ctx, campaign, reason)
		}
	}

	return StartCampaign(ctx, campaign, &sender)
}

func pauseBeforeStart(ctx context.Context, campaign *models.Campaign, reason string) error {
	if err := model.Update(ctx, campaign, db.Values{"status": models.CampaignPaused, "pause_reason": reason}); err != nil {
		return err
	}

	return campaign.Announce(ctx, events.CampaignPaused)
}

// PauseCampaign stops sending until someone resumes it; queued recipients stay queued.
func PauseCampaign(ctx context.Context, campaign *models.Campaign, user *models.User) (bool, error) {
	if campaign.Status != models.CampaignSending && campaign.Status != models.CampaignScheduled {
		return false, nil
	}

	err := model.Update(ctx, campaign, db.Values{"status": models.CampaignPaused, "paused_by": user.ID, "pause_reason": nil})
	if err != nil {
		return false, err
	}

	return true, campaign.Announce(ctx, events.CampaignPaused)
}

// ResumeCampaign picks up where it stopped, after checking it can still send. One paused before it started
// launches afresh. A non-empty reason means it can't resume.
func ResumeCampaign(ctx context.Context, campaign *models.Campaign, user *models.User, sendAnyway bool) (string, error) {
	if campaign.Status != models.CampaignPaused {
		return "This campaign isn't paused.", nil
	}
	sender, reason, err := campaignReady(ctx, campaign)
	if err != nil || reason != "" {
		return reason, err
	}

	if campaign.StartedAt == nil {
		if err := settleBrokenLinks(ctx, campaign, user, sendAnyway); err != nil {
			return "", err
		}
		if err := model.Update(ctx, campaign, db.Values{"status": models.CampaignDraft}); err != nil {
			return "", err
		}
		return "", LaunchCampaign(ctx, campaign, &sender)
	}
	resumed := db.Values{"status": models.CampaignSending, "paused_by": nil, "pause_reason": nil}
	if campaign.HealthStop != nil {
		// The person saw why it stopped itself and chose to go on.
		resumed["health_stop"] = models.HealthStopOverridden
	}
	if err := model.Update(ctx, campaign, resumed); err != nil {
		return "", err
	}

	if err := models.FinishCampaignIfDone(ctx, campaign.ID); err != nil {
		return "", err
	}
	if updated, err := model.Find[models.Campaign](ctx, campaign.ID); err == nil && updated.Status == models.CampaignSending {
		if err := dispatchCampaignFeed(ctx, campaign.ID); err != nil {
			return "", err
		}
	}

	return "", nil
}

func dispatchCampaignFeed(ctx context.Context, campaignID uuid.UUID) error {
	makeJob := services.From(ctx).FeedCampaignJob
	if makeJob == nil {
		return nil
	}
	_, err := queue.Dispatch(ctx, makeJob(campaignID))

	return err
}

// CancelCampaign ends the campaign; nobody still waiting gets the email, not even those whose email was already queued.
func CancelCampaign(ctx context.Context, campaign *models.Campaign) (bool, error) {
	switch campaign.Status {
	case models.CampaignScheduled, models.CampaignSending, models.CampaignPaused:
	default:
		return false, nil
	}
	now := date.Now(ctx)

	return true, db.Transaction(ctx, func(ctx context.Context) error {
		if err := stopSending(ctx, campaign.ID); err != nil {
			return err
		}

		if err := model.Update(ctx, campaign, db.Values{"status": models.CampaignCancelled, "completed_at": now}); err != nil {
			return err
		}

		return models.FinishCampaignIfDone(ctx, campaign.ID)
	})
}

// DeleteCampaign stops the campaign, whatever it's doing, and deletes it with its results. Emails that already went out
// keep their events and their unsubscribe links.
func DeleteCampaign(ctx context.Context, campaign *models.Campaign, user *models.User) error {
	name, err := filteringOn(ctx, campaign)
	if err != nil {
		return err
	}
	if name != "" {
		return Invalid("campaign", name+" picks people by what they did with this campaign. Change that first.")
	}

	return db.Transaction(ctx, func(ctx context.Context) error {
		if err := stopSending(ctx, campaign.ID); err != nil {
			return err
		}
		// The feeder can't add an email for a recipient that's locked, and won't find them afterwards.
		_, err := model.Query[models.CampaignRecipient]().WhereEq("campaign_id", campaign.ID).LockForUpdate().Pluck[uuid.UUID](ctx, "id")
		if err != nil {
			return err
		}
		if err := model.Delete(ctx, campaign); err != nil {
			return err
		}
		_, err = models.Audit{
			ActorType: models.ActorUser, ActorID: &user.ID, Action: "campaign.deleted",
			WorkspaceID: &campaign.WorkspaceID, TargetType: "campaign", TargetID: campaign.ID.String(),
			Summary: map[string]any{"name": campaign.Name, "status": campaign.Status, "sent": campaign.Sent},
		}.Record(ctx)

		return err
	})
}

// stopSending cancels everybody still waiting for the campaign, and the emails to them that are queued. Without its
// content, an email SES is asked to take right now can't be tried again later either.
func stopSending(ctx context.Context, campaignID uuid.UUID) error {
	_, err := model.Query[models.CampaignRecipient]().
		WhereEq("campaign_id", campaignID).
		WhereGroup(func(q *model.Builder[models.CampaignRecipient]) *model.Builder[models.CampaignRecipient] {
			return q.WhereEq("status", models.RecipientQueued).
				OrWhereGroup(func(q *model.Builder[models.CampaignRecipient]) *model.Builder[models.CampaignRecipient] {
					return q.WhereEq("status", models.RecipientSending).WhereNull("message_id")
				})
		}).
		Update(ctx, db.Values{"status": models.RecipientCancelled})
	if err != nil {
		return err
	}

	pending, err := model.Query[models.Message]().
		WhereIn("campaign_recipient_id", model.Query[models.CampaignRecipient]().WhereEq("campaign_id", campaignID).Select("id")).
		WhereIn("state", []models.MessageState{models.Scheduled, models.Queued, models.Sending}).
		LockForUpdate().
		Get(ctx)
	if err != nil {
		return err
	}
	for chunk := range slices.Chunk(pending, 1000) {
		var all, queued, recipients []uuid.UUID
		for _, message := range chunk {
			all = append(all, message.ID)
			if message.State != models.Sending {
				queued, recipients = append(queued, message.ID), append(recipients, *message.CampaignRecipientID)
			}
		}
		if _, err := model.Query[models.TransientPayload]().WhereIn("message_id", all).Delete(ctx); err != nil {
			return err
		}
		if len(queued) == 0 {
			continue
		}
		_, err := model.Query[models.Message]().WhereIn("id", queued).
			Update(ctx, db.Values{"state": models.Cancelled, "terminal_at": date.Now(ctx)})
		if err != nil {
			return err
		}
		_, err = model.Query[models.CampaignRecipient]().WhereIn("id", recipients).
			Update(ctx, db.Values{"status": models.RecipientCancelled})
		if err != nil {
			return err
		}
	}

	return nil
}

// filteringOn names what picks people by what they did with the campaign, or "". Without the campaign, "didn't open it"
// would match everybody.
func filteringOn(ctx context.Context, campaign *models.Campaign) (string, error) {
	mentions := "%" + campaign.ID.String() + "%"
	name, err := db.SelectOne[string](ctx, `
		select name from (
			select 'The segment “' || name || '”' as name from segments where workspace_id = ? and filter::text like ?
			union all
			select 'The automation “' || automations.name || '”' from automations
			left join automation_versions on automation_versions.automation_id = automations.id
			where automations.workspace_id = ? and (automations.draft::text like ? or automation_versions.flow::text like ?
			  and (automation_versions.id = automations.version_id or exists (
			    select 1 from enrollments where enrollments.version_id = automation_versions.id and enrollments.status = 'running')))
			union all
			select 'The campaign “' || name || '”' from campaigns
			where workspace_id = ? and id <> ? and started_at is null and status <> 'cancelled' and audience_filter::text like ?
		) filters order by name limit 1`,
		campaign.WorkspaceID, mentions, campaign.WorkspaceID, mentions, mentions, campaign.WorkspaceID, campaign.ID, mentions)
	if db.IsNotFound(err) {
		return "", nil
	}

	return name, err
}

// CampaignsKeeping says which campaigns keep something from being deleted, such as "list", or "" when none do.
func CampaignsKeeping(ctx context.Context, thing string, campaigns *model.Builder[models.Campaign]) (string, error) {
	names, err := campaigns.OrderByDesc("created_at").Pluck[string](ctx, "name")
	switch {
	case err != nil || len(names) == 0:
		return "", err
	case len(names) == 1:
		return fmt.Sprintf("The campaign “%s” uses this %s. Delete the campaign first.", names[0], thing), nil
	}

	return fmt.Sprintf("%d campaigns use this %s, such as “%s”. Delete them first.", len(names), thing, names[0]), nil
}

// RetryFailedRecipients puts every failed recipient back in the queue for a fresh set of tries.
func RetryFailedRecipients(ctx context.Context, campaign *models.Campaign) (int64, error) {
	switch campaign.Status {
	case models.CampaignSending, models.CampaignPaused, models.CampaignCompleted:
	default:
		return 0, nil
	}
	retried, reopened := int64(0), int64(0)
	err := db.Transaction(ctx, func(ctx context.Context) (err error) {
		if retried, err = moveFailed(ctx, campaign.ID, models.RecipientQueued); err != nil || retried == 0 {
			return err
		}
		// A campaign that's still sending has its own feeder, and a second one would never stop repeating.
		reopened, err = model.Query[models.Campaign]().
			WhereEq("id", campaign.ID).
			WhereEq("status", models.CampaignCompleted).
			Update(ctx, db.Values{"status": models.CampaignSending, "completed_at": nil})

		return err
	})
	if err != nil {
		return 0, err
	}
	if err := reloadAfterFinish(ctx, campaign); err != nil {
		return retried, err
	}
	if reopened > 0 {
		return retried, dispatchCampaignFeed(ctx, campaign.ID)
	}

	return retried, nil
}

// DiscardFailedRecipients gives up on every failed recipient for good, emptying the dead-letter list.
func DiscardFailedRecipients(ctx context.Context, campaign *models.Campaign) (int64, error) {
	discarded, err := moveFailed(ctx, campaign.ID, models.RecipientSkipped)
	if err != nil {
		return 0, err
	}

	return discarded, reloadAfterFinish(ctx, campaign)
}

func moveFailed(ctx context.Context, campaignID uuid.UUID, status models.RecipientStatus) (int64, error) {
	return db.TransactionValue(ctx, func(ctx context.Context) (int64, error) {
		failed := recipientsOf(campaignID, models.RecipientFailed).Select("id")
		// The failed sends stay in the message log, no longer tied to the recipient, so a retry sends a new one.
		if _, err := model.Query[models.Message]().WhereIn("campaign_recipient_id", failed).Update(ctx, db.Values{"campaign_recipient_id": nil}); err != nil {
			return 0, err
		}

		return recipientsOf(campaignID, models.RecipientFailed).
			Update(ctx, db.Values{"status": status, "attempts": 0, "next_attempt_at": date.Now(ctx), "message_id": nil})
	})
}

func recipientsOf(campaignID uuid.UUID, status models.RecipientStatus) *model.Builder[models.CampaignRecipient] {
	return model.Query[models.CampaignRecipient]().WhereEq("campaign_id", campaignID).WhereEq("status", status)
}

func reloadAfterFinish(ctx context.Context, campaign *models.Campaign) error {
	if err := models.FinishCampaignIfDone(ctx, campaign.ID); err != nil {
		return err
	}
	reloaded, err := model.Find[models.Campaign](ctx, campaign.ID)
	*campaign = reloaded

	return err
}
