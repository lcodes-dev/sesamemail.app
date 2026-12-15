// Package inboxes lists conversations across inboxes, and creates and changes the inboxes themselves.
package inboxes

import (
	"context"
	"net/url"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"
	"uuid"

	"app/access"
	"app/actions"
	"app/models"
	"app/onboarding"
)

type CreateInbox struct {
	Name       string           `json:"name"`
	LocalPart  string           `json:"local_part" transform:"lowercase"`
	IdentityID uuid.UUID        `json:"identity_id"`
	Kind       models.InboxKind `json:"kind"`
	Forwarded  bool             `json:"forwarded"`
	// Direct points the whole domain at Sesame instead of receiving through a forward or the in. address.
	Direct        bool    `json:"direct"`
	AutoReply     bool    `json:"auto_reply"`
	AutoReplyText *string `json:"auto_reply_text"`
}

type UpdateInbox struct {
	Name           string           `json:"name"`
	Kind           models.InboxKind `json:"kind"`
	Signature      *string          `json:"signature"`
	AutoReply      bool             `json:"auto_reply"`
	AutoReplyText  *string          `json:"auto_reply_text"`
	CloseEmail     bool             `json:"close_email"`
	CloseEmailText *string          `json:"close_email_text"`
}

func (f *UpdateInbox) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(80)),
		rule.Field(&f.Kind, rule.Required, rule.In(models.SharedInbox, models.SupportInbox)).Label("type"),
		rule.Field(&f.Signature, rule.Max(2000)),
		rule.Field(&f.AutoReplyText, rule.Max(2000)),
		rule.Field(&f.CloseEmailText, rule.Max(2000)),
	)
}

type Filters struct {
	View     models.ConversationView `json:"view"`
	Inbox    *uuid.UUID              `json:"inbox"`
	Priority models.Priority         `json:"priority"`
	// Assignee narrows a support inbox to "mine" or "unassigned".
	Assignee string `json:"assignee"`
	// Sort is "oldest" for the longest waiting first, or newest first.
	Sort string `json:"sort"`
	Q    string `json:"q"`
	// Conversation is the one open in the reading pane.
	Conversation *uuid.UUID `json:"conversation"`
}

func (f *Filters) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.View, rule.In(
			models.ViewUnread, models.ViewAll, models.ViewMine, models.ViewUnassigned,
			models.ViewOpen, models.ViewWaiting, models.ViewClosed, models.ViewSpam, models.ViewCampaigns,
		)),
		rule.Field(&f.Priority, rule.In(models.NoPriority, models.LowPriority, models.MediumPriority, models.HighPriority, models.Urgent)),
		rule.Field(&f.Assignee, rule.In("mine", "unassigned")),
		rule.Field(&f.Sort, rule.In("oldest", "newest")),
		rule.Field(&f.Q, rule.Max(200)),
	)
}

func (f *Filters) filter() models.ConversationFilter {
	return models.ConversationFilter{
		View:     f.View,
		Inbox:    f.Inbox,
		Priority: f.Priority,
		Assignee: f.Assignee,
		Sort:     f.Sort,
		Q:        f.Q,
	}
}

func (f *Filters) values() url.Values {
	values := url.Values{"view": {string(f.View)}}
	if f.Inbox != nil {
		values.Set("inbox", f.Inbox.String())
	}
	if f.Priority != "" {
		values.Set("priority", string(f.Priority))
	}
	if f.Assignee != "" {
		values.Set("assignee", f.Assignee)
	}
	if f.Sort != "" {
		values.Set("sort", f.Sort)
	}
	if f.Q != "" {
		values.Set("q", f.Q)
	}

	return values
}

func Index(r *web.Request) *web.Response {
	workspace := access.Workspace(r)
	filters, err := r.Query[Filters]()
	if err != nil {
		return web.Fail(err)
	}
	user := models.CurrentUser(r)
	// Before counting, so the counts already leave out the conversation being opened.
	if filters.Conversation != nil {
		if err := auth.Authorize(r, models.WorkConversations(&workspace)); err != nil {
			return web.Fail(err)
		}
		if err := actions.MarkConversationRead(r, &workspace, *filters.Conversation); err != nil {
			return web.Fail(err)
		}
	}

	if filters.View == "" {
		filters.View = models.ViewAll
		// A support inbox is a queue, so it opens on what still needs an answer.
		if filters.Inbox != nil {
			isSupport, err := model.Related[models.Inbox](&workspace, "inboxes").
				WhereEq("id", *filters.Inbox).
				WhereEq("kind", models.SupportInbox).
				Exists(r)
			if err != nil {
				return web.Fail(err)
			}
			if isSupport {
				filters.View = models.ViewOpen
			}
		}
	}

	return inertia.Render("inboxes/Index", inertia.Props{
		"conversations": inertia.Scroll(func(ctx context.Context) (any, error) {
			page, err := filters.filter().Query(workspace.ID, user.ID).
				Paginate(ctx, r.Page(50))
			if err != nil {
				return nil, err
			}

			return page.Appends(filters.values()), nil
		}),
		"view": filters.View,
		"inboxes": inertia.Lazy(func(ctx context.Context) ([]models.InboxRow, error) {
			return models.InboxRowsOf(ctx, &workspace)
		}),
		"counts": inertia.Lazy(func(ctx context.Context) (models.ConversationCounts, error) {
			return models.ConversationCountsOf(ctx, workspace.ID, user.ID, filters.Inbox)
		}),
		"members": inertia.Lazy(func(ctx context.Context) ([]actions.WorkspaceMember, error) {
			return actions.WorkspaceMembers(ctx, &workspace)
		}),
		"open": inertia.Lazy(func(ctx context.Context) (*actions.ConversationPane, error) {
			if filters.Conversation == nil {
				return nil, nil
			}

			return actions.OpenConversationPane(ctx, &workspace, *filters.Conversation)
		}),
		"held_emails": inertia.Lazy(func(ctx context.Context) (int, error) {
			return model.Query[models.HeldEmail]().WhereEq("workspace_id", workspace.ID).Count(ctx)
		}),
		"domains": inertia.Lazy(func(ctx context.Context) ([]models.DomainChoice, error) {
			return models.VerifiedDomainsOf(ctx, &workspace)
		}),
		"update_permissions_url": inertia.Lazy(func(ctx context.Context) (*string, error) {
			connection, err := models.ConnectionOf(ctx, &workspace)
			if err != nil {
				return nil, err
			}

			return onboarding.UpdatePermissionsURL(ctx, connection)
		}),
		"can_manage": inertia.Lazy(func(ctx context.Context) (bool, error) {
			return auth.Can(ctx, models.ManageInboxes(&workspace))
		}),
	})
}

func Store(r *web.Request) *web.Response {
	workspace := access.Workspace(r)
	if err := auth.Authorize(r, models.ManageInboxes(&workspace)); err != nil {
		return web.Fail(err)
	}
	var form CreateInbox
	err := r.ValidateInto(&form,
		rule.Field(&form.Name, rule.Required, rule.Max(80)),
		rule.Field(&form.LocalPart, rule.Required, rule.Max(64),
			rule.Message(
				rule.Regex(`(?i)\A[a-z0-9!#$%&'*/=?^_`+"`"+`{|}~-]+(?:\.[a-z0-9!#$%&'*/=?^_`+"`"+`{|}~-]+)*\z`),
				"Use letters, numbers and dots, like support.",
			)).Label("address"),
		rule.Field(&form.IdentityID, rule.Required, models.ReceivingDomain(&workspace)).Label("domain"),
		rule.Field(&form.Kind, rule.In(models.SharedInbox, models.SupportInbox)).Label("type"),
		rule.Field(&form.AutoReplyText, rule.Max(2000)),
	)
	if err != nil {
		return web.Fail(err)
	}

	inbox, err := actions.CreateInbox(r, models.CurrentUser(r), &workspace, actions.NewInbox{
		Name:          form.Name,
		LocalPart:     form.LocalPart,
		IdentityID:    form.IdentityID,
		Kind:          form.Kind,
		Forwarded:     form.Forwarded,
		Direct:        form.Direct,
		AutoReply:     form.AutoReply,
		AutoReplyText: form.AutoReplyText,
	})
	if err != nil {
		return web.Fail(err)
	}

	return web.RedirectRoute("inboxes.show", "workspace", &workspace, "inbox", &inbox)
}

// Show is setting the inbox up: point mail at Sesame, then send a test.
func Show(r *web.Request) *web.Response {
	workspace, inbox, domain, err := inboxFromRoute(r)
	if err != nil {
		return web.Fail(err)
	}
	firstEmail, err := actions.FirstEmailTo(r, &inbox, &domain)
	if err != nil {
		return web.Fail(err)
	}
	receiving, err := models.ReceivingAt(r, &workspace, &domain)
	if err != nil {
		return web.Fail(err)
	}
	inboundMx, err := actions.CheckInboundMx(r, &domain)
	if err != nil {
		return web.Fail(err)
	}
	receivingError, err := models.ReceivingErrorOf(r, &domain)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("inboxes/Show", inertia.Props{
		"address":           inbox.Address(domain.Name),
		"receiving_address": inbox.ReceivingAddress(&domain),
		"receiving":         receiving,
		"receiving_error":   receivingError,
		"direct":            domain.ReceivesDirectly,
		"inbound_mx":        inboundMx,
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
	receiving, err := models.ReceivingAt(r, &workspace, &domain)
	if err != nil {
		return web.Fail(err)
	}
	inboundMx, err := actions.CheckInboundMx(r, &domain)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("inboxes/Edit", inertia.Props{
		"address":           inbox.Address(domain.Name),
		"receiving_address": inbox.ReceivingAddress(&domain),
		"direct":            domain.ReceivesDirectly,
		"receiving":         receiving,
		"inbound_mx":        inboundMx,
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
	form, err := r.Validate[UpdateInbox]()
	if err != nil {
		return web.Fail(err)
	}

	err = model.Update(r, &inbox, db.Values{
		"name":             form.Name,
		"kind":             form.Kind,
		"signature":        form.Signature,
		"auto_reply":       form.AutoReply,
		"auto_reply_text":  form.AutoReplyText,
		"close_email":      form.CloseEmail,
		"close_email_text": form.CloseEmailText,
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
	workspace := access.Workspace(r)
	inbox, err := model.Related[models.Inbox](&workspace, "inboxes").FromRoute(r, "inbox")
	if err != nil {
		return workspace, inbox, models.Identity{}, err
	}
	domain, err := model.Find[models.Identity](r, inbox.IdentityID)

	return workspace, inbox, domain, err
}
