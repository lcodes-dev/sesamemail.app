package models

import (
	"cmp"
	"context"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/validation/rule"
	"uuid"
)

type ConversationView string

const (
	ViewUnread  ConversationView = "unread"
	ViewAll     ConversationView = "all"
	ViewOpen    ConversationView = "open"
	ViewWaiting ConversationView = "waiting"
	ViewClosed  ConversationView = "closed"
	ViewSpam    ConversationView = "spam"
	ViewDrafts  ConversationView = "drafts"
)

var (
	KnownConversationView = rule.In(ViewUnread, ViewAll, ViewOpen, ViewWaiting, ViewClosed, ViewSpam, ViewDrafts)
	KnownStatus           = rule.In(ConversationOpen, ConversationWaiting, ConversationClosed, ConversationSpam)
	KnownPriority         = rule.In(NoPriority, LowPriority, MediumPriority, HighPriority, Urgent)
)

type ConversationFilter struct {
	View     ConversationView
	Inbox    *uuid.UUID
	Priority Priority
	// Assignee narrows a support inbox to "mine" or "unassigned".
	Assignee string
	// Sort is "oldest" for the longest waiting first, or newest first.
	Sort string
	Q    string
}

// Query is the workspace's conversations in the filter's view, inbox, priority, assignee and search, in their order.
func (f ConversationFilter) Query(workspaceID, userID uuid.UUID) *model.Builder[Conversation] {
	query := inView(f.View).
		WhereEq("workspace_id", workspaceID).
		When(f.Inbox != nil, func(q *model.Builder[Conversation]) *model.Builder[Conversation] {
			return q.WhereEq("inbox_id", *f.Inbox)
		}).
		WhereEqIf(f.Priority != "", "priority", f.Priority).
		WhereEqIf(f.Assignee == "mine", "assignee_id", userID).
		When(f.Assignee == "unassigned", func(q *model.Builder[Conversation]) *model.Builder[Conversation] {
			return q.WhereNull("assignee_id")
		}).
		When(f.Q != "", func(q *model.Builder[Conversation]) *model.Builder[Conversation] {
			return Mentioning(q, f.Q)
		}).
		With("assignee", "campaign")
	if f.Sort == "oldest" {
		return query.OrderBy("last_message_at").OrderBy("id")
	}

	return query.OrderByDesc("last_message_at").OrderByDesc("id")
}

// Mentioning keeps the conversations whose subject, customer email or customer name contains text.
func Mentioning(query *model.Builder[Conversation], text string) *model.Builder[Conversation] {
	return query.Scope(Containing[Conversation](text, "subject", "customer_email", "customer_name"))
}

func inView(view ConversationView) *model.Builder[Conversation] {
	query := model.Query[Conversation]()

	switch view {
	case ViewUnread:
		return query.WhereEq("unread", true).WhereNe("status", ConversationSpam)
	case ViewAll:
		return query.WhereIn("status", []ConversationStatus{ConversationOpen, ConversationWaiting})
	case ViewWaiting:
		return query.WhereEq("status", ConversationWaiting)
	case ViewClosed:
		return query.WhereEq("status", ConversationClosed)
	case ViewSpam:
		return query.WhereEq("status", ConversationSpam)
	case ViewDrafts:
		return query.
			WhereRaw("exists (select 1 from conversation_drafts where conversation_drafts.conversation_id = conversations.id)").
			WhereNe("status", ConversationSpam)
	}

	return query.WhereEq("status", ConversationOpen)
}

type InboxRow struct {
	ID        uuid.UUID `json:"id"`
	Name      string    `json:"name"`
	Address   string    `json:"address"`
	Kind      InboxKind `json:"kind"`
	Signature *string   `json:"signature"`
	Unread    int64     `json:"unread"`
}

func InboxRowsOf(ctx context.Context, workspace *Workspace) ([]InboxRow, error) {
	unreadIn, err := unreadPerInbox(ctx, workspace.ID)
	if err != nil {
		return nil, err
	}

	inboxes, err := model.Related[Inbox](workspace, "inboxes").With("identity").OrderBy("name").Get(ctx)
	if err != nil {
		return nil, err
	}
	rows := make([]InboxRow, len(inboxes))
	for i, inbox := range inboxes {
		rows[i] = InboxRow{
			ID: inbox.ID, Name: inbox.Name, Address: inbox.Address(inbox.Identity.Name),
			Kind: inbox.Kind, Signature: inbox.Signature, Unread: unreadIn[inbox.ID],
		}
	}

	return rows, nil
}

type DomainChoice struct {
	ID       uuid.UUID `json:"id"`
	Name     string    `json:"name"`
	Imported bool      `json:"imported"`
}

// VerifiedDomainsOf lists the verified domains an inbox's address can be at.
func VerifiedDomainsOf(ctx context.Context, workspace *Workspace) ([]DomainChoice, error) {
	domains, err := model.Related[Identity](workspace, "identities").
		Scope(VerifiedSendingDomains).
		OrderBy("name").
		Get(ctx)
	choices := make([]DomainChoice, len(domains))
	for i, domain := range domains {
		choices[i] = DomainChoice{ID: domain.ID, Name: domain.Name, Imported: domain.Imported}
	}

	return choices, err
}

// ReceivingAt is the domain's in. sub-domain, which has to verify before any email arrives.
func ReceivingAt(ctx context.Context, domain *Identity) (*Receiving, error) {
	subDomain, err := SubDomainOf(ctx, domain)
	if err != nil || subDomain == nil {
		return nil, err
	}
	receiving, err := receivingOf(ctx, subDomain)

	return &receiving, err
}

// SubDomainOf is the domain's own in. receiving sub-domain, or nil when it doesn't have one.
func SubDomainOf(ctx context.Context, domain *Identity) (*Identity, error) {
	if domain.Kind != DomainIdentity || domain.Receiving {
		return nil, nil
	}
	subDomain, err := model.Query[Identity]().
		WhereEq("aws_connection_id", domain.AwsConnectionID).
		WhereEq("workspace_id", domain.WorkspaceID).
		WhereEq("region", domain.Region).
		WhereEq("name", ReceivingFor(domain.Name)).
		WhereEq("receiving", true).
		First(ctx)
	if db.IsNotFound(err) {
		return nil, nil
	}

	return &subDomain, err
}

// ReceivingErrorOf is why the domain's region couldn't be set up to receive email, if it couldn't.
func ReceivingErrorOf(ctx context.Context, domain *Identity) (*string, error) {
	region, err := model.Find[ConnectionRegion](ctx, domain.ConnectionRegionID)
	if err != nil || region.ReceivingStatus == nil || *region.ReceivingStatus != WiringFailed {
		return nil, err
	}

	return cmp.Or(region.ReceivingError, new("")), nil
}
