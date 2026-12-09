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
	"app/internal/billing"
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
	// Launch starts it as soon as it's saved, rather than leaving a draft.
	Launch bool `json:"launch"`
}

func (f *NewCampaign) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
		rule.Field(&f.ListID, rule.Required),
		rule.Field(&f.FromAddress, rule.Required, rule.Email, rule.Max(254)),
		rule.Field(&f.TemplateVersionID, rule.Required),
		rule.Field(&f.SubjectOverride, rule.Max(998)),
	)
}

type Throttle struct {
	Rate float64 `json:"rate"`
}

func (f *Throttle) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Rate, rule.Required, rule.Between(0.1, 500)))
}

type eventCount struct {
	EventType models.EventType `json:"event_type"`
	Count     int64            `json:"count"`
}

// ApprovedEmail is an approved version of a marketing template, as the new campaign sheet offers it.
type ApprovedEmail struct {
	VersionID  uuid.UUID  `json:"version_id"`
	TemplateID uuid.UUID  `json:"template_id"`
	Template   string     `json:"template"`
	Number     int        `json:"number"`
	Subject    string     `json:"subject"`
	ApprovedAt *time.Time `json:"approved_at"`
}

// audience is a list with how many people a campaign to it reaches: confirmed subscribers who can still receive mail.
type audience struct {
	ID          uuid.UUID `json:"id"`
	Name        string    `json:"name"`
	FromAddress *string   `json:"from_address"`
	Subscribed  int64     `json:"subscribed"`
}

type row struct {
	ID          uuid.UUID             `json:"id"`
	Name        string                `json:"name"`
	Status      models.CampaignStatus `json:"status"`
	Total       int                   `json:"total"`
	Sent        int                   `json:"sent"`
	Failed      int                   `json:"failed"`
	List        string                `json:"list"`
	Template    string                `json:"template"`
	Number      int                   `json:"number"`
	ScheduledAt *time.Time            `json:"scheduled_at"`
}

type recipientCount struct {
	Status models.RecipientStatus `json:"status"`
	Count  int64                  `json:"count"`
}

func Index(r *web.Request) *web.Response {
	workspace, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return web.Fail(err)
	}
	campaigns, err := db.Table("campaigns").
		Join("contact_lists", "contact_lists.id", "=", "campaigns.list_id").
		Join("template_versions", "template_versions.id", "=", "campaigns.template_version_id").
		Join("templates", "templates.id", "=", "template_versions.template_id").
		Select("campaigns.id", "campaigns.name", "campaigns.status", "campaigns.total", "campaigns.sent", "campaigns.failed",
			"campaigns.scheduled_at", "contact_lists.name as list", "templates.name as template", "template_versions.number").
		WhereEq("campaigns.workspace_id", workspace.ID).
		OrderByDesc("campaigns.created_at").
		Get[row](r)
	if err != nil {
		return web.Fail(err)
	}
	lists, err := db.Select[audience](r, `
		select contact_lists.id, contact_lists.name, contact_lists.from_address,
		       (select count(*) from list_members join contacts on contacts.id = list_members.contact_id
		        where list_members.list_id = contact_lists.id and list_members.status = ? and contacts.status = ?
		          and not exists (select 1 from suppressions
		                          where suppressions.workspace_id = contact_lists.workspace_id
		                            and suppressions.email = contacts.email)) as subscribed
		from contact_lists
		where contact_lists.workspace_id = ?
		order by contact_lists.name`, models.MemberSubscribed, models.ContactActive, workspace.ID)
	if err != nil {
		return web.Fail(err)
	}
	senders, err := models.SenderOptions(r, &workspace)
	if err != nil {
		return web.Fail(err)
	}
	emails, err := approvedEmails(r, &workspace)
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
	recipients, err := db.Table("campaign_recipients").
		Select("status").
		SelectRaw("count(*) as count").
		WhereEq("campaign_id", campaign.ID).
		GroupBy("status").
		Get[recipientCount](r)
	if err != nil {
		return web.Fail(err)
	}
	events, err := db.Table("email_events").
		Select("event_type").
		SelectRaw("count(*) as count").
		WhereEq("campaign_id", campaign.ID).
		GroupBy("event_type").
		Get[eventCount](r)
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

	ours, err := model.Related[models.ContactList](&workspace, "contact_lists").WhereEq("id", form.ListID).Exists(r)
	if err != nil {
		return web.Fail(err)
	}
	if !ours {
		return web.Invalid("list_id", "Pick one of this workspace's lists.")
	}
	emails, err := approvedEmails(r, &workspace)
	if err != nil {
		return web.Fail(err)
	}
	if !slices.ContainsFunc(emails, func(email ApprovedEmail) bool { return email.VersionID == form.TemplateVersionID }) {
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
	if form.ScheduledAt != nil && !form.ScheduledAt.After(date.Now(r)) {
		return web.Invalid("scheduled_at", "Pick a time in the future, or send it now.")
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

func approvedEmails(ctx context.Context, workspace *models.Workspace) ([]ApprovedEmail, error) {
	return db.Select[ApprovedEmail](ctx, `
		select template_versions.id as version_id, templates.id as template_id, templates.name as template,
		       template_versions.number, template_versions.subject,
		       (select max(created_at) from template_approvals
		        where template_version_id = template_versions.id) as approved_at
		from templates join template_versions on template_versions.id = templates.approved_version_id
		where templates.workspace_id = ? and templates.kind = ?
		order by templates.name`, workspace.ID, models.TemplateMarketing)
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
	has, err := billing.Has(ctx, workspace, models.Mailboxes)
	if err != nil || !has {
		return []replyInbox{}, err
	}
	inboxes, err := model.Related[models.Inbox](workspace, "inboxes").OrderBy("name").Get(ctx)
	choices := make([]replyInbox, len(inboxes))
	for i, inbox := range inboxes {
		choices[i] = replyInbox{inbox.ID, inbox.Name}
	}

	return choices, err
}
