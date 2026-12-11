package campaigns

import (
	"context"
	"slices"
	"strings"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"
	"uuid"

	"app/actions"
	"app/billing"
	"app/models"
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
	// Launch starts it as soon as it's saved, rather than leaving a draft.
	Launch bool `json:"launch"`
}

func (f *NewCampaign) Rules(r *web.Request) (validation.Rules, error) {
	workspace, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return validation.Rules{}, err
	}
	ourLists := model.Exists[models.ContactList]().Where("workspace_id", workspace.ID)

	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
		rule.Field(&f.ListID, rule.Required, rule.Message(ourLists, "Pick one of this workspace's lists.")),
		rule.Field(&f.FromAddress, rule.Required, rule.Email, rule.Max(254)),
		rule.Field(&f.TemplateVersionID, rule.Required),
		rule.Field(&f.SubjectOverride, rule.Max(998)),
		rule.Field(&f.ScheduledAt, rule.Message(rule.After(date.Now(r)), "Pick a time in the future, or send it now.")),
	), nil
}

type Throttle struct {
	Rate float64 `json:"rate"`
}

func (f *Throttle) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Rate, rule.Required, rule.Between(0.1, 500)))
}

func Index(r *web.Request) *web.Response {
	workspace, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return web.Fail(err)
	}
	campaigns, err := models.CampaignListOf(r, workspace.ID)
	if err != nil {
		return web.Fail(err)
	}
	lists, err := models.AudiencesOf(r, workspace.ID)
	if err != nil {
		return web.Fail(err)
	}
	senders, err := models.SenderOptions(r, &workspace)
	if err != nil {
		return web.Fail(err)
	}
	emails, err := models.ApprovedEmailsOf(r, workspace.ID)
	if err != nil {
		return web.Fail(err)
	}
	canManage, err := auth.Can(r, models.ManageMarketing(&workspace))
	if err != nil {
		return web.Fail(err)
	}
	inboxes, err := replyInboxes(r, &workspace)
	if err != nil {
		return web.Fail(err)
	}
	var replyInboxID *uuid.UUID
	last, err := model.Related[models.Campaign](&workspace, "campaigns").OrderByDesc("created_at").First(r)
	if err == nil {
		replyInboxID = last.ReplyInboxID
	} else if !db.IsNotFound(err) {
		return web.Fail(err)
	}

	return inertia.Render("campaigns/Index", inertia.Props{
		"inboxes":        inboxes,
		"reply_inbox_id": replyInboxID,
		"campaigns":      campaigns,
		"lists":          lists,
		"senders":        senders,
		"emails":         emails,
		"can_manage":     canManage,
	})
}

func Show(r *web.Request) *web.Response {
	workspace, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return web.Fail(err)
	}

	campaign, err := model.Related[models.Campaign](&workspace, "campaigns").FromRoute(r, "campaign")
	if err != nil {
		return web.Fail(err)
	}
	recipients, err := models.RecipientCountsOf(r, campaign.ID)
	if err != nil {
		return web.Fail(err)
	}
	events, err := models.EventCountsOf(r, campaign.ID)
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
	list, err := model.Find[models.ContactList](r, campaign.ListID)
	if err != nil {
		return web.Fail(err)
	}
	version, err := model.Find[models.TemplateVersion](r, campaign.TemplateVersionID)
	if err != nil {
		return web.Fail(err)
	}
	canManage, err := auth.Can(r, models.ManageMarketing(&workspace))
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("campaigns/Show", inertia.Props{
		"list":       list,
		"version":    version,
		"recipients": recipients,
		"events":     events,
		"failures":   failures,
		"send_rate":  rate,
		"campaign":   campaign,
		"can_manage": canManage,
	})
}

func Store(r *web.Request) *web.Response {
	workspace, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.ManageMarketing(&workspace)); err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[NewCampaign]()
	if err != nil {
		return web.Fail(err)
	}

	emails, err := models.ApprovedEmailsOf(r, workspace.ID)
	if err != nil {
		return web.Fail(err)
	}
	if !slices.ContainsFunc(emails, func(email models.ApprovedEmail) bool { return email.VersionID == form.TemplateVersionID }) {
		return web.Invalid("template_version_id", "Pick an approved marketing email.")
	}
	sender, err := model.Related[models.Identity](&workspace, "identities").Scope(models.SendsAs(form.FromAddress)).First(r)
	if db.IsNotFound(err) {
		return web.Invalid("from_address", form.FromAddress+" isn't a verified sender of this workspace.")
	} else if err != nil {
		return web.Fail(err)
	}
	if form.ReplyInboxID != nil {
		inboxes, err := replyInboxes(r, &workspace)
		if err != nil {
			return web.Fail(err)
		}
		if !slices.ContainsFunc(inboxes, func(inbox replyInbox) bool { return inbox.ID == *form.ReplyInboxID }) {
			return web.Invalid("reply_inbox_id", "Pick one of this workspace's inboxes.")
		}
	}
	if form.SubjectOverride != nil && strings.TrimSpace(*form.SubjectOverride) == "" {
		form.SubjectOverride = nil
	}
	campaign := models.Campaign{
		WorkspaceID:       workspace.ID,
		Name:              form.Name,
		Status:            models.CampaignDraft,
		ListID:            form.ListID,
		TemplateVersionID: form.TemplateVersionID,
		FromAddress:       form.FromAddress,
		IdentityID:        &sender.ID,
		Region:            sender.Region,
		SubjectOverride:   form.SubjectOverride,
		ReplyInboxID:      form.ReplyInboxID,
		ScheduledAt:       form.ScheduledAt,
		CreatedBy:         &auth.User[models.User](r).ID,
	}
	if err := model.Create(r, &campaign); err != nil {
		return web.Fail(err)
	}
	if form.SkipUnengaged != nil && !*form.SkipUnengaged {
		if err := model.Update(r, &campaign, db.Values{"skip_unengaged": false}); err != nil {
			return web.Fail(err)
		}
	}
	if form.Launch {
		if err := actions.LaunchDraft(r, &campaign); err != nil {
			return web.Fail(err)
		}
		inertia.Flash(r, "toast", campaign.LaunchSummary())
	}

	return web.RedirectRoute("campaigns.show", "workspace", &workspace, "campaign", &campaign)
}

// Update sets how many emails a second the campaign sends.
func Update(r *web.Request) *web.Response {
	workspace, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return web.Fail(err)
	}

	campaign, err := model.Related[models.Campaign](&workspace, "campaigns").FromRoute(r, "campaign")
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.ManageMarketing(&workspace)); err != nil {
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
	workspace, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return web.Fail(err)
	}

	campaign, err := model.Related[models.Campaign](&workspace, "campaigns").FromRoute(r, "campaign")
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.ManageMarketing(&workspace)); err != nil {
		return web.Fail(err)
	}
	if campaign.Status != models.CampaignDraft && campaign.Status != models.CampaignScheduled {
		return web.Invalid("campaign", "A campaign that started stays for the record; cancel it instead.")
	}

	if err := model.Delete(r, &campaign); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Campaign deleted.")

	return web.RedirectRoute("campaigns.index", "workspace", workspace.Slug)
}

// sendRate is how many emails a second the campaign's region sends in all, shared with transactional mail.
func sendRate(ctx context.Context, workspace *models.Workspace, region string) (*float64, error) {
	found, err := workspace.Regions().WhereEq("region", region).First(ctx)
	if db.IsNotFound(err) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	fraction, err := models.Policy[float64](ctx, "send.account_rate_fraction")
	if err != nil {
		return nil, err
	}
	rate := found.MaxRate * fraction

	return &rate, nil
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
