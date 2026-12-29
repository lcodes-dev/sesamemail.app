package campaigns

import (
	"context"
	"slices"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"
	"uuid"

	"app/access"
	"app/actions"
	"app/billing"
	"app/links"
	"app/models"
	"app/segments"
)

type NewCampaign struct {
	Name              string     `json:"name"`
	ListID            uuid.UUID  `json:"list_id"`
	FromAddress       string     `json:"from_address" transform:"lowercase"`
	TemplateVersionID uuid.UUID  `json:"template_version_id"`
	SubjectOverride   *string    `json:"subject_override"`
	ReplyInboxID      *uuid.UUID `json:"reply_inbox_id"`
	ScheduledAt       *time.Time `json:"scheduled_at"`
	// SkipUnengaged leaves out contacts who stopped opening; it's on unless the form says otherwise.
	SkipUnengaged *bool `json:"skip_unengaged"`
	// LinkTags are the UTM tags its links get.
	LinkTags *links.Tags `json:"link_tags"`
	// SegmentID or Filter narrow the list down; without either everyone on it gets the email.
	SegmentID *uuid.UUID     `json:"segment_id"`
	Filter    *models.Filter `json:"filter"`
	// SubjectTest compares subject lines; without one everybody gets the email's own.
	SubjectTest *actions.NewSubjectTest `json:"subject_test"`
	// Pace is how fast it grows at each provider; without one it goes at its sender's.
	Pace *actions.ChosenPace `json:"pace"`
	// Publish puts it in the list's public archive once it starts.
	Publish bool `json:"publish"`
	// Launch starts it as soon as it's saved, rather than leaving a draft.
	Launch bool `json:"launch"`
	// SendAnyway launches it although some of its links don't work.
	SendAnyway bool `json:"send_anyway"`
}

type Throttle struct {
	Rate float64 `json:"rate"`
}

func (f *Throttle) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Rate, rule.Required, rule.Between(0.1, 500)))
}

func Index(r *web.Request) *web.Response {
	workspace := access.Workspace(r)
	campaigns, err := models.CampaignListOf(r, workspace.ID)
	if err != nil {
		return web.Fail(err)
	}
	lists, err := models.AudiencesOf(r, workspace.ID)
	if err != nil {
		return web.Fail(err)
	}
	saved, err := model.Related[models.Segment](&workspace, "segments").OrderBy("name").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	senders, err := models.SenderOptions(r, &workspace)
	if err != nil {
		return web.Fail(err)
	}
	emails, err := models.ApprovedEmailsOf(r, workspace.ID, models.TemplateMarketing)
	if err != nil {
		return web.Fail(err)
	}
	inboxes, err := replyInboxes(r, &workspace)
	if err != nil {
		return web.Fail(err)
	}
	var replyInboxID *uuid.UUID
	tags := links.Tags{Mode: links.AddMissing, Source: "newsletter", Medium: "email"}
	last, err := model.Related[models.Campaign](&workspace, "campaigns").OrderByDesc("created_at").First(r)
	if err == nil {
		replyInboxID = last.ReplyInboxID
		if last.LinkTags != nil {
			tags = last.LinkTags.V
			tags.Campaign = ""
		}
	} else if !db.IsNotFound(err) {
		return web.Fail(err)
	}

	paces, err := models.Policy[map[models.PaceName]models.Pace](r, models.PolicyWarmupPaces)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("campaigns/Index", inertia.Props{
		"paces":          paces,
		"inboxes":        inboxes,
		"reply_inbox_id": replyInboxID,
		"link_tags":      tags,
		"segments":       saved,
		"filter_options": inertia.Lazy(func(ctx context.Context) (segments.Options, error) {
			return segments.OptionsOf(ctx, workspace.ID)
		}),
		"campaigns": campaigns,
		"lists":     lists,
		"senders":   senders,
		"emails":    emails,
	})
}

func Show(r *web.Request) *web.Response {
	workspace, campaign, err := fromRoute(r)
	if err != nil {
		return web.Fail(err)
	}
	recipients, err := models.RecipientCountsOf(r, campaign.ID)
	if err != nil {
		return web.Fail(err)
	}
	failures, err := model.Query[models.CampaignRecipient]().
		WhereEq("campaign_id", campaign.ID).
		WhereEq("status", models.RecipientFailed).
		Latest("updated_at").
		Limit(50).
		Get(r)
	if err != nil {
		return web.Fail(err)
	}
	rate, err := sendRate(r, &workspace, campaign.Region)
	if err != nil {
		return web.Fail(err)
	}
	made, err := madeOf(r, &campaign)
	if err != nil {
		return web.Fail(err)
	}

	var segment *models.Segment
	if campaign.SegmentID != nil {
		found, err := model.Find[models.Segment](r, *campaign.SegmentID)
		if err != nil {
			return web.Fail(err)
		}
		segment = &found
	}

	variants, err := models.VariantResultsOf(r, campaign.ID)
	if err != nil {
		return web.Fail(err)
	}

	paces, err := models.Policy[map[models.PaceName]models.Pace](r, models.PolicyWarmupPaces)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("campaigns/Show", inertia.Props{
		"placements": inertia.Lazy(model.Related[models.PlacementTest](&campaign, "placement_tests").OrderBy("email").Get),
		"last_mailboxes": inertia.Lazy(func(ctx context.Context) ([]string, error) {
			return models.LastMailboxesOf(ctx, workspace.ID)
		}),
		"paces":    paces,
		"delivery": inertia.Lazy(func(ctx context.Context) (*delivery, error) { return deliveryOf(ctx, &workspace, &campaign, rate) }),
		"results": inertia.Lazy(func(ctx context.Context) (*models.DeliveryStats, error) {
			if campaign.StartedAt == nil {
				return nil, nil
			}
			rows, err := models.DeliveryStatsOf(ctx, models.StatsQuery{
				WorkspaceID: workspace.ID, From: *campaign.StartedAt, To: date.Now(ctx).Add(time.Second), CampaignID: &campaign.ID,
			})

			return first(rows), err
		}),
		"variants":   variants,
		"segment":    segment,
		"link_check": made.check,
		"list":       made.list,
		"version":    made.version,
		"recipients": recipients,
		"failures":   failures,
		"send_rate":  rate,
		"campaign":   campaign,
	})
}

// made is what a campaign was put together from. One another app sends came from outside, so it has none of it.
type made struct {
	list    *models.ContactList
	version *models.TemplateVersion
	check   *models.LinkCheck
}

func madeOf(ctx context.Context, campaign *models.Campaign) (made, error) {
	if campaign.Relayed() {
		return made{}, nil
	}
	list, err := model.Find[models.ContactList](ctx, *campaign.ListID)
	if err != nil {
		return made{}, err
	}
	version, err := model.Find[models.TemplateVersion](ctx, *campaign.TemplateVersionID)
	if err != nil {
		return made{}, err
	}
	check, err := model.Query[models.LinkCheck]().WhereEq("template_version_id", version.ID).Limit(1).Get(ctx)

	return made{list: &list, version: &version, check: first(check)}, err
}

func Store(r *web.Request) *web.Response {
	workspace := access.Workspace(r)
	var form NewCampaign
	ourLists := model.Exists[models.ContactList]().Where("workspace_id", workspace.ID)
	err := r.ValidateInto(&form,
		rule.Field(&form.Name, rule.Required, rule.Max(255)),
		rule.Field(&form.ListID, rule.Required, rule.Message(ourLists, "Pick one of this workspace's lists.")),
		rule.Field(&form.FromAddress, rule.Required, rule.Email, rule.Max(254), models.VerifiedSender(&workspace)),
		rule.Field(&form.TemplateVersionID, rule.Required),
		rule.Field(&form.SubjectOverride, rule.Max(998)),
		rule.Field(&form.LinkTags, rule.Func(func(_ context.Context, field validation.Field) error {
			return checkLinkTags(field, form.LinkTags)
		})),
		rule.Field(&form.Pace),
		rule.Field(&form.ScheduledAt, rule.Message(rule.After(date.Now(r)), "Pick a time in the future, or send it now.")),
	)
	if err != nil {
		return web.Fail(err)
	}

	campaign, err := actions.CreateCampaign(r, &workspace, models.CurrentUser(r), actions.NewCampaign(form))
	if err != nil {
		return web.Fail(err)
	}
	if form.Launch {
		inertia.Flash(r, "toast", campaign.LaunchSummary())
	}

	return web.RedirectRoute("campaigns.show", "workspace", &workspace, "campaign", &campaign)
}

// Update sets how many emails a second the campaign sends.
func Update(r *web.Request) *web.Response {
	workspace, campaign, err := fromRoute(r)
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[Throttle]()
	if err != nil {
		return web.Fail(err)
	}

	if err := model.Update(r, &campaign, db.Values{"rate": form.Rate}); err != nil {
		return web.Fail(err)
	}

	return web.RedirectRoute("campaigns.show", "workspace", &workspace, "campaign", &campaign)
}

func Destroy(r *web.Request) *web.Response {
	workspace, campaign, err := fromRoute(r)
	if err != nil {
		return web.Fail(err)
	}
	if campaign.Status != models.CampaignDraft && campaign.Status != models.CampaignScheduled {
		return web.Invalid("campaign", "A campaign that started stays for the record; cancel it instead.")
	}

	if err := model.Delete(r, &campaign); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Campaign deleted.")

	return web.RedirectRoute("campaigns.index", "workspace", &workspace)
}

func fromRoute(r *web.Request) (models.Workspace, models.Campaign, error) {
	workspace := access.Workspace(r)
	campaign, err := model.Related[models.Campaign](&workspace, "campaigns").FromRoute(r, "campaign")

	return workspace, campaign, err
}

// sendRate is how many emails a second the campaign's region sends in all, shared with transactional mail.
func sendRate(ctx context.Context, workspace *models.Workspace, region string) (*float64, error) {
	found, err := workspace.Regions().WhereEq("region", region).First(ctx)
	if db.IsNotFound(err) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	rate, err := found.EffectiveRate(ctx)
	if err != nil {
		return nil, err
	}

	return &rate, nil
}

func checkLinkTags(field validation.Field, tags *links.Tags) error {
	if tags == nil {
		return nil
	}
	if !slices.Contains([]links.Mode{links.AddMissing, links.Overwrite, links.Off}, tags.Mode) {
		return field.Fail("Pick how links are tagged.")
	}
	if max(len(tags.Source), len(tags.Medium), len(tags.Campaign)) > 100 {
		return field.Fail("Keep each tag under 100 characters.")
	}

	return nil
}

func first[T any](found []T) *T {
	if len(found) == 0 {
		return nil
	}

	return &found[0]
}

type replyInbox struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}

// replyInboxes can collect a campaign's replies, if the plan includes them.
func replyInboxes(ctx context.Context, workspace *models.Workspace) ([]replyInbox, error) {
	gate, err := billing.GateOf(ctx, workspace)
	if err != nil || !gate.Has(models.Mailboxes) {
		return []replyInbox{}, err
	}
	inboxes, err := model.Related[models.Inbox](workspace, "inboxes").OrderBy("name").Get(ctx)
	choices := make([]replyInbox, len(inboxes))
	for i, inbox := range inboxes {
		choices[i] = replyInbox{inbox.ID, inbox.Name}
	}

	return choices, err
}
