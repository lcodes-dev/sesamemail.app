// Package inboxes lists conversations across inboxes, and creates and changes the inboxes themselves.
package inboxes

import (
	"cmp"
	"context"
	"net/url"
	"slices"
	"strings"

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
	"app/aws/onboarding"
	"app/dns"
	"app/handlers/conversations"
	"app/models"
	"app/services"
)

type CreateInbox struct {
	workspace *models.Workspace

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

func (f *CreateInbox) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(80)),
		rule.Field(&f.LocalPart, rule.Required, rule.Max(64),
			rule.Message(
				rule.Regex(`(?i)\A[a-z0-9!#$%&'*/=?^_`+"`"+`{|}~-]+(?:\.[a-z0-9!#$%&'*/=?^_`+"`"+`{|}~-]+)*\z`),
				"Use letters, numbers and dots, like support.",
			)).Label("address"),
		rule.Field(&f.IdentityID, rule.Required, models.ReceivingDomain(f.workspace)).Label("domain"),
		rule.Field(&f.Kind, rule.In(models.SharedInbox, models.SupportInbox)).Label("type"),
		rule.Field(&f.AutoReplyText, rule.Max(2000)),
	)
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

type View string

const (
	Unread     View = "unread"
	All        View = "all"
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
		rule.Field(&f.View, rule.In(Unread, All, Mine, Unassigned, Open, Waiting, Closed, Spam, Campaigns)),
		rule.Field(&f.Priority, rule.In(models.NoPriority, models.LowPriority, models.MediumPriority, models.HighPriority, models.Urgent)),
		rule.Field(&f.Assignee, rule.In("mine", "unassigned")),
		rule.Field(&f.Sort, rule.In("oldest", "newest")),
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

type inboxRow struct {
	ID      uuid.UUID        `json:"id"`
	Name    string           `json:"name"`
	Address string           `json:"address"`
	Kind    models.InboxKind `json:"kind"`
	Unread  int64            `json:"unread"`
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
	user := models.CurrentUser(r)
	// Before counting, so the counts already leave out the conversation being opened.
	if filters.Conversation != nil {
		if err := auth.Authorize(r, models.WorkConversations(&workspace)); err != nil {
			return web.Fail(err)
		}
		if err := conversations.MarkRead(r, &workspace, *filters.Conversation); err != nil {
			return web.Fail(err)
		}
	}

	inboxes, err := inboxRows(r, &workspace)
	if err != nil {
		return web.Fail(err)
	}
	if filters.View == "" {
		filters.View = All
		// A support inbox is a queue, so it opens on what still needs an answer.
		if i := slices.IndexFunc(inboxes, func(row inboxRow) bool { return filters.Inbox != nil && row.ID == *filters.Inbox }); i >= 0 && inboxes[i].Kind == models.SupportInbox {
			filters.View = Open
		}
	}
	counted, err := models.ConversationCountsOf(r, workspace.ID, user.ID, filters.Inbox)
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
			page, err := filters.conversations(workspace.ID, user.ID).
				Paginate(ctx, r.Page(50))
			if err != nil {
				return nil, err
			}

			return page.Appends(filters.values()), nil
		}),
		"view":    filters.View,
		"inboxes": inboxes,
		"counts":  counted,
		"members": func(ctx context.Context) ([]conversations.Member, error) {
			return conversations.Members(ctx, &workspace)
		},
		"open": func(ctx context.Context) (*conversations.Pane, error) {
			if filters.Conversation == nil {
				return nil, nil
			}

			return conversations.Open(ctx, &workspace, *filters.Conversation)
		},
		"domains": domains,
		"update_permissions_url": inertia.Lazy(func(ctx context.Context) (*string, error) {
			return updatePermissionsURL(ctx, &workspace)
		}),
		"can_manage": canManage,
	})
}

// conversations is the workspace's conversations in the filters' view, inbox, priority, assignee and search, in
// their order.
func (f Filters) conversations(workspaceID, userID uuid.UUID) *model.Builder[models.Conversation] {
	query := inView(f.View, userID).
		WhereEq("workspace_id", workspaceID).
		When(f.Inbox != nil, func(q *model.Builder[models.Conversation]) *model.Builder[models.Conversation] {
			return q.WhereEq("inbox_id", *f.Inbox)
		}).
		When(f.Priority != "", func(q *model.Builder[models.Conversation]) *model.Builder[models.Conversation] {
			return q.WhereEq("priority", f.Priority)
		}).
		When(f.Assignee == "mine", func(q *model.Builder[models.Conversation]) *model.Builder[models.Conversation] {
			return q.WhereEq("assignee_id", userID)
		}).
		When(f.Assignee == "unassigned", func(q *model.Builder[models.Conversation]) *model.Builder[models.Conversation] {
			return q.WhereNull("assignee_id")
		}).
		When(f.Q != "", func(q *model.Builder[models.Conversation]) *model.Builder[models.Conversation] {
			return q.WhereGroup(func(q *model.Builder[models.Conversation]) *model.Builder[models.Conversation] {
				like := "%" + f.Q + "%"
				return q.WhereLike("subject", like, false).
					OrWhereLike("customer_email", like, false).
					OrWhereLike("customer_name", like, false)
			})
		}).
		With("assignee", "campaign")
	if f.Sort == "oldest" {
		return query.OrderBy("last_message_at").OrderBy("id")
	}

	return query.OrderByDesc("last_message_at").OrderByDesc("id")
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

	if url, err := updatePermissionsURL(r, &workspace); err != nil {
		return web.Fail(err)
	} else if url != nil {
		return web.Invalid("identity_id", "Update Sesame's AWS permissions first, so it can receive email.")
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

	direct := domain.ReceivesDirectly || form.Direct
	switch {
	case direct && !domain.ReceivesDirectly:
		if refused, err := receiveDirectly(r, &domain, "identity_id"); refused != nil || err != nil {
			return cmp.Or(refused, web.Fail(err))
		}
	case !direct:
		if _, err := actions.Receive(r, models.CurrentUser(r), &workspace, &domain); err != nil {
			return web.Fail(err)
		}
	}
	inbox := models.Inbox{
		WorkspaceID:   workspace.ID,
		IdentityID:    domain.ID,
		Name:          form.Name,
		LocalPart:     form.LocalPart,
		Kind:          form.Kind,
		Forwarded:     form.Forwarded && !direct,
		AutoReply:     form.AutoReply,
		AutoReplyText: form.AutoReplyText,
	}
	if err := model.Create(r, &inbox); err != nil {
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
	firstEmail, err := firstEmailTo(r, &inbox, &domain)
	if err != nil {
		return web.Fail(err)
	}
	receiving, err := receivingAt(r, &workspace, &domain)
	if err != nil {
		return web.Fail(err)
	}
	inboundMx, err := checkInboundMx(r, &domain)
	if err != nil {
		return web.Fail(err)
	}
	receivingError, err := receivingErrorOf(r, &domain)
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

// firstEmailTo is the first email the inbox received. Once forwarding or receiving directly, only an email written
// to the address people use proves that works, so one sent to the in. address doesn't count.
func firstEmailTo(ctx context.Context, inbox *models.Inbox, domain *models.Identity) (*models.ConversationMessage, error) {
	address := inbox.Address(domain.Name)
	received, err := model.Query[models.ConversationMessage]().
		WhereIn("conversation_id", model.Related[models.Conversation](inbox, "conversations").Select("id")).
		WhereEq("kind", models.InboundMessage).
		OrderBy("created_at").
		Get(ctx)
	if err != nil {
		return nil, err
	}
	for _, message := range received {
		if !inbox.Forwarded && !domain.ReceivesDirectly ||
			slices.Contains(message.ToAddresses.V, address) || slices.Contains(message.CcAddresses.V, address) {
			return &message, nil
		}
	}

	return nil, nil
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
	receiving, err := receivingAt(r, &workspace, &domain)
	if err != nil {
		return web.Fail(err)
	}
	inboundMx, err := checkInboundMx(r, &domain)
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
	var form UpdateInbox
	if err := r.ValidateInto(&form); err != nil {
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
	case Unread:
		return query.WhereEq("unread", true).WhereNe("status", models.ConversationSpam)
	case All:
		return query.WhereIn("status", []models.ConversationStatus{models.ConversationOpen, models.ConversationWaiting})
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

func inboxRows(ctx context.Context, workspace *models.Workspace) ([]inboxRow, error) {
	unreadIn, err := models.UnreadPerInbox(ctx, workspace.ID)
	if err != nil {
		return nil, err
	}

	inboxes, err := model.Related[models.Inbox](workspace, "inboxes").With("identity").OrderBy("name").Get(ctx)
	if err != nil {
		return nil, err
	}
	rows := make([]inboxRow, len(inboxes))
	for i, inbox := range inboxes {
		rows[i] = inboxRow{ID: inbox.ID, Name: inbox.Name, Address: inbox.Address(inbox.Identity.Name), Kind: inbox.Kind, Unread: unreadIn[inbox.ID]}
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
	subDomain, err := subDomainOf(ctx, workspace, domain)
	if err != nil || subDomain == nil {
		return nil, err
	}
	receiving, err := models.ReceivingOf(ctx, subDomain)

	return &receiving, err
}

func subDomainOf(ctx context.Context, workspace *models.Workspace, domain *models.Identity) (*models.Identity, error) {
	subDomain, err := model.Query[models.Identity]().
		WhereEq("workspace_id", workspace.ID).
		WhereEq("region", domain.Region).
		WhereEq("name", models.ReceivingFor(domain.Name)).
		WhereEq("receiving", true).
		First(ctx)
	if db.IsNotFound(err) {
		return nil, nil
	}

	return &subDomain, err
}

// receiveDirectly points the whole domain at Sesame, unless it already gets email elsewhere: then it refuses on
// field, because receiving there would cut that mailbox off.
func receiveDirectly(ctx context.Context, domain *models.Identity, field string) (*web.Response, error) {
	existing, err := actions.ExistingMail(ctx, domain)
	if err != nil {
		return nil, err
	}
	if len(existing) > 0 {
		return web.Invalid(field, domain.Name+" already gets email through "+strings.Join(existing, ", ")+
			". Receiving it all in Sesame would cut that off, so forward the address instead."), nil
	}

	return nil, actions.ReceiveDirectly(ctx, domain)
}

// checkInboundMx is the MX record of a directly receiving domain, checked again until it's in place.
func checkInboundMx(ctx context.Context, domain *models.Identity) (*models.DnsRecord, error) {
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

// receivingErrorOf is why the domain's region couldn't be set up to receive email, if it couldn't.
func receivingErrorOf(ctx context.Context, domain *models.Identity) (*string, error) {
	region, err := model.Find[models.ConnectionRegion](ctx, domain.ConnectionRegionID)
	if err != nil || region.ReceivingStatus == nil || *region.ReceivingStatus != models.WiringFailed {
		return nil, err
	}

	return cmp.Or(region.ReceivingError, new("")), nil
}

// updatePermissionsURL is where to give the workspace's role the receiving permissions that roles made from an
// older template lack, or nil when it has them.
func updatePermissionsURL(ctx context.Context, workspace *models.Workspace) (*string, error) {
	connection, err := models.ConnectionOf(ctx, workspace)
	if err != nil || connection == nil {
		return nil, err
	}
	setup, err := onboarding.OfServer(ctx)
	if err != nil || setup == nil {
		return nil, err
	}
	if url := setup.UpdatePermissionsURL(connection); url != "" {
		return &url, nil
	}

	return nil, nil
}
