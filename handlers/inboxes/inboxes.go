// Package inboxes lists conversations across inboxes, and creates and changes the inboxes themselves.
package inboxes

import (
	"context"
	"errors"
	"net/url"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"
	"uuid"

	"app/actions"
	"app/models"
)

type CreateInbox struct {
	workspace *models.Workspace

	Name          string    `json:"name"`
	LocalPart     string    `json:"local_part" transform:"lowercase"`
	IdentityID    uuid.UUID `json:"identity_id"`
	Forwarded     bool      `json:"forwarded"`
	AutoReply     bool      `json:"auto_reply"`
	AutoReplyText *string   `json:"auto_reply_text"`
}

func (f *CreateInbox) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(80)),
		rule.Field(&f.LocalPart, rule.Required, rule.Max(64),
			rule.Message(
				rule.Regex(`(?i)\A[a-z0-9!#$%&'*/=?^_`+"`"+`{|}~-]+(?:\.[a-z0-9!#$%&'*/=?^_`+"`"+`{|}~-]+)*\z`),
				"Use letters, numbers and dots, like support.",
			)).Label("address"),
		rule.Field(&f.IdentityID, rule.Required, models.ReceivingDomain(f.workspace)).Label("domain"),
		rule.Field(&f.AutoReplyText, rule.Max(2000)),
	)
}

type UpdateInbox struct {
	Name          string  `json:"name"`
	Signature     *string `json:"signature"`
	AutoReply     bool    `json:"auto_reply"`
	AutoReplyText *string `json:"auto_reply_text"`
}

func (f *UpdateInbox) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(80)),
		rule.Field(&f.Signature, rule.Max(2000)),
		rule.Field(&f.AutoReplyText, rule.Max(2000)),
	)
}

type View string

const (
	Mine       View = "mine"
	Unassigned View = "unassigned"
	Open       View = "open"
	Waiting    View = "waiting"
	Closed     View = "closed"
	Spam       View = "spam"
	Campaigns  View = "campaigns"
)

type Filters struct {
	View     View            `json:"view"`
	Inbox    *uuid.UUID      `json:"inbox"`
	Priority models.Priority `json:"priority"`
	Q        string          `json:"q"`
}

func (f *Filters) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.View, rule.In(Mine, Unassigned, Open, Waiting, Closed, Spam, Campaigns)),
		rule.Field(&f.Priority, rule.In(models.NoPriority, models.LowPriority, models.MediumPriority, models.HighPriority, models.Urgent)),
		rule.Field(&f.Q, rule.Max(200)),
	)
}

func (f *Filters) values() url.Values {
	values := url.Values{"view": {string(f.View)}}
	if f.Inbox != nil {
		values.Set("inbox", f.Inbox.String())
	}
	if f.Priority != "" {
		values.Set("priority", string(f.Priority))
	}
	if f.Q != "" {
		values.Set("q", f.Q)
	}

	return values
}

type inboxRow struct {
	ID      uuid.UUID `json:"id"`
	Name    string    `json:"name"`
	Address string    `json:"address"`
	Open    int64     `json:"open"`
}

type counts struct {
	Mine       int64 `json:"mine"`
	Unassigned int64 `json:"unassigned"`
	Open       int64 `json:"open"`
	Waiting    int64 `json:"waiting"`
	Closed     int64 `json:"closed"`
	Spam       int64 `json:"spam"`
	Campaigns  int64 `json:"campaigns"`
}

type openCount struct {
	InboxID uuid.UUID
	Open    int64
}

type domainChoice struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}

func Index(r *web.Request) *web.Response {
	workspace, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return web.Fail(err)
	}
	filters, err := r.Query[Filters]()
	if err != nil {
		return web.Fail(err)
	}
	if filters.View == "" {
		filters.View = Open
	}
	user := models.CurrentUser(r)

	inboxes, err := inboxRows(r, &workspace)
	if err != nil {
		return web.Fail(err)
	}
	counted, err := countsOf(r, &workspace, user)
	if err != nil {
		return web.Fail(err)
	}
	domains, err := domainChoices(r, &workspace)
	if err != nil {
		return web.Fail(err)
	}
	canManage, err := auth.Can(r, models.ManageInboxes(&workspace))
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("inboxes/Index", inertia.Props{
		"conversations": inertia.Scroll(func(ctx context.Context) (any, error) {
			page, err := inView(filters.View, user.ID).
				WhereEq("workspace_id", workspace.ID).
				When(filters.Inbox != nil, func(q *model.Builder[models.Conversation]) *model.Builder[models.Conversation] {
					return q.WhereEq("inbox_id", *filters.Inbox)
				}).
				When(filters.Priority != "", func(q *model.Builder[models.Conversation]) *model.Builder[models.Conversation] {
					return q.WhereEq("priority", filters.Priority)
				}).
				When(filters.Q != "", func(q *model.Builder[models.Conversation]) *model.Builder[models.Conversation] {
					return q.WhereGroup(func(q *model.Builder[models.Conversation]) *model.Builder[models.Conversation] {
						like := "%" + filters.Q + "%"
						return q.WhereLike("subject", like, false).
							OrWhereLike("customer_email", like, false).
							OrWhereLike("customer_name", like, false)
					})
				}).
				With("assignee", "campaign").
				OrderByDesc("last_message_at").
				OrderByDesc("id").
				Paginate(ctx, r.Page(50))
			if err != nil {
				return nil, err
			}

			return page.Appends(filters.values()), nil
		}),
		"view":       filters.View,
		"inboxes":    inboxes,
		"counts":     counted,
		"domains":    domains,
		"can_manage": canManage,
	})
}

func Store(r *web.Request) *web.Response {
	workspace, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.ManageInboxes(&workspace)); err != nil {
		return web.Fail(err)
	}
	form := CreateInbox{workspace: &workspace}
	if err := r.ValidateInto(&form); err != nil {
		return web.Fail(err)
	}

	domain, err := model.Find[models.Identity](r, form.IdentityID)
	if err != nil {
		return web.Fail(err)
	}
	taken, err := model.Query[models.Inbox]().WhereEq("identity_id", domain.ID).WhereEq("local_part", form.LocalPart).Exists(r)
	if err != nil {
		return web.Fail(err)
	}
	if taken {
		return web.Invalid("local_part", form.LocalPart+"@"+domain.Name+" already has an inbox.")
	}

	if _, err := actions.Receive(r, models.CurrentUser(r), &workspace, &domain); err != nil {
		return web.Fail(err)
	}
	inbox := models.Inbox{
		WorkspaceID:   workspace.ID,
		IdentityID:    domain.ID,
		Name:          form.Name,
		LocalPart:     form.LocalPart,
		Forwarded:     form.Forwarded,
		AutoReply:     form.AutoReply,
		AutoReplyText: form.AutoReplyText,
	}
	if err := model.Create(r, &inbox); err != nil {
		return web.Fail(err)
	}

	return web.RedirectRoute("inboxes.show", "workspace", &workspace, "inbox", &inbox)
}

// Show is setting the inbox up: forward the address, confirm the forward, then send a test.
func Show(r *web.Request) *web.Response {
	workspace, inbox, domain, err := inboxFromRoute(r)
	if err != nil {
		return web.Fail(err)
	}

	var firstEmail *models.ConversationMessage
	first, err := model.Related[models.Conversation](&inbox, "conversations").OrderBy("created_at").First(r)
	switch {
	case err == nil:
		message, err := model.Related[models.ConversationMessage](&first, "messages").
			WhereEq("kind", models.InboundMessage).OrderBy("created_at").First(r)
		if err == nil {
			firstEmail = &message
		} else if !db.IsNotFound(err) {
			return web.Fail(err)
		}
	case !db.IsNotFound(err):
		return web.Fail(err)
	}
	receiving, err := receivingAt(r, &workspace, &domain)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("inboxes/Show", inertia.Props{
		"address":           inbox.Address(domain.Name),
		"receiving_address": inbox.ReceivingAddress(domain.Name),
		"receiving":         receiving,
		"first_email":       firstEmail,
		"inbox":             inbox,
	})
}

func Edit(r *web.Request) *web.Response {
	workspace, inbox, domain, err := inboxFromRoute(r)
	if err != nil {
		return web.Fail(err)
	}
	savedReplies, err := model.Related[models.SavedReply](&workspace, "saved_replies").Count(r)
	if err != nil {
		return web.Fail(err)
	}
	canManage, err := auth.Can(r, models.ManageInboxes(&workspace))
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("inboxes/Edit", inertia.Props{
		"address":           inbox.Address(domain.Name),
		"receiving_address": inbox.ReceivingAddress(domain.Name),
		"saved_replies":     savedReplies,
		"can_manage":        canManage,
		"inbox":             inbox,
	})
}

func Update(r *web.Request) *web.Response {
	workspace, inbox, _, err := inboxFromRoute(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.ManageInboxes(&workspace)); err != nil {
		return web.Fail(err)
	}
	var form UpdateInbox
	if err := r.ValidateInto(&form); err != nil {
		return web.Fail(err)
	}

	err = model.Update(r, &inbox, db.Values{
		"name":            form.Name,
		"signature":       form.Signature,
		"auto_reply":      form.AutoReply,
		"auto_reply_text": form.AutoReplyText,
	})
	if err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Saved.")

	return web.RedirectRoute("inboxes.edit", "workspace", &workspace, "inbox", &inbox)
}

func Destroy(r *web.Request) *web.Response {
	workspace, inbox, _, err := inboxFromRoute(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.ManageInboxes(&workspace)); err != nil {
		return web.Fail(err)
	}

	if err := actions.DeleteInbox(r, &inbox); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", inbox.Name+" was deleted.")

	return web.RedirectRoute("inboxes.index", "workspace", &workspace)
}

func inboxFromRoute(r *web.Request) (models.Workspace, models.Inbox, models.Identity, error) {
	workspace, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return workspace, models.Inbox{}, models.Identity{}, err
	}
	inbox, err := model.Related[models.Inbox](&workspace, "inboxes").FromRoute(r, "inbox")
	if err != nil {
		return workspace, inbox, models.Identity{}, err
	}
	domain, err := model.Find[models.Identity](r, inbox.IdentityID)

	return workspace, inbox, domain, err
}

func inView(view View, userID uuid.UUID) *model.Builder[models.Conversation] {
	query := model.Query[models.Conversation]()

	switch view {
	case Mine:
		return query.WhereEq("status", models.ConversationOpen).WhereEq("assignee_id", userID)
	case Unassigned:
		return query.WhereEq("status", models.ConversationOpen).WhereNull("assignee_id")
	case Waiting:
		return query.WhereEq("status", models.ConversationWaiting)
	case Closed:
		return query.WhereEq("status", models.ConversationClosed)
	case Spam:
		return query.WhereEq("status", models.ConversationSpam)
	case Campaigns:
		return query.WhereNotNull("campaign_id").WhereNe("status", models.ConversationSpam)
	}

	return query.WhereEq("status", models.ConversationOpen)
}

func countsOf(ctx context.Context, workspace *models.Workspace, user *models.User) (counts, error) {
	rows, err := db.Select[counts](ctx, `
		select
			count(*) filter (where status = 'open' and assignee_id = ?) as mine,
			count(*) filter (where status = 'open' and assignee_id is null) as unassigned,
			count(*) filter (where status = 'open') as open,
			count(*) filter (where status = 'waiting') as waiting,
			count(*) filter (where status = 'closed') as closed,
			count(*) filter (where status = 'spam') as spam,
			count(*) filter (where campaign_id is not null and status <> 'spam') as campaigns
		from conversations where workspace_id = ?`,
		user.ID, workspace.ID)
	if err != nil {
		return counts{}, err
	}
	if len(rows) == 0 {
		return counts{}, errors.New("counting returned no row")
	}

	return rows[0], nil
}

func inboxRows(ctx context.Context, workspace *models.Workspace) ([]inboxRow, error) {
	open, err := db.Select[openCount](ctx, `
		select inbox_id, count(*) as open from conversations
		where workspace_id = ? and status = 'open' group by inbox_id`,
		workspace.ID)
	if err != nil {
		return nil, err
	}
	openIn := make(map[uuid.UUID]int64, len(open))
	for _, count := range open {
		openIn[count.InboxID] = count.Open
	}

	inboxes, err := model.Related[models.Inbox](workspace, "inboxes").With("identity").OrderBy("name").Get(ctx)
	if err != nil {
		return nil, err
	}
	rows := make([]inboxRow, len(inboxes))
	for i, inbox := range inboxes {
		rows[i] = inboxRow{ID: inbox.ID, Name: inbox.Name, Address: inbox.Address(inbox.Identity.Name), Open: openIn[inbox.ID]}
	}

	return rows, nil
}

// domainChoices are the verified domains an inbox's address can be at.
func domainChoices(ctx context.Context, workspace *models.Workspace) ([]domainChoice, error) {
	domains, err := model.Related[models.Identity](workspace, "identities").
		WhereEq("kind", models.DomainIdentity).
		WhereEq("receiving", false).
		WhereEq("status", models.IdentityVerified).
		OrderBy("name").
		Get(ctx)
	choices := make([]domainChoice, len(domains))
	for i, domain := range domains {
		choices[i] = domainChoice{domain.ID, domain.Name}
	}

	return choices, err
}

// receivingAt is the domain's in. sub-domain, which has to verify before any email arrives.
func receivingAt(ctx context.Context, workspace *models.Workspace, domain *models.Identity) (*models.Receiving, error) {
	subDomain, err := model.Query[models.Identity]().
		WhereEq("workspace_id", workspace.ID).
		WhereEq("region", domain.Region).
		WhereEq("name", models.ReceivingFor(domain.Name)).
		WhereEq("receiving", true).
		First(ctx)
	if db.IsNotFound(err) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	receiving, err := models.ReceivingOf(ctx, &subDomain)

	return &receiving, err
}
