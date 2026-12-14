package models

import (
	"cmp"
	"context"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"uuid"
)

type ConversationView string

const (
	ViewUnread     ConversationView = "unread"
	ViewAll        ConversationView = "all"
	ViewMine       ConversationView = "mine"
	ViewUnassigned ConversationView = "unassigned"
	ViewOpen       ConversationView = "open"
	ViewWaiting    ConversationView = "waiting"
	ViewClosed     ConversationView = "closed"
	ViewSpam       ConversationView = "spam"
	ViewCampaigns  ConversationView = "campaigns"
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
	query := inView(f.View, userID).
		WhereEq("workspace_id", workspaceID).
		When(f.Inbox != nil, func(q *model.Builder[Conversation]) *model.Builder[Conversation] {
			return q.WhereEq("inbox_id", *f.Inbox)
		}).
		When(f.Priority != "", func(q *model.Builder[Conversation]) *model.Builder[Conversation] {
			return q.WhereEq("priority", f.Priority)
		}).
		When(f.Assignee == "mine", func(q *model.Builder[Conversation]) *model.Builder[Conversation] {
			return q.WhereEq("assignee_id", userID)
		}).
		When(f.Assignee == "unassigned", func(q *model.Builder[Conversation]) *model.Builder[Conversation] {
			return q.WhereNull("assignee_id")
		}).
		When(f.Q != "", func(q *model.Builder[Conversation]) *model.Builder[Conversation] {
			return q.WhereGroup(func(q *model.Builder[Conversation]) *model.Builder[Conversation] {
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

func inView(view ConversationView, userID uuid.UUID) *model.Builder[Conversation] {
	query := model.Query[Conversation]()

	switch view {
	case ViewUnread:
		return query.WhereEq("unread", true).WhereNe("status", ConversationSpam)
	case ViewAll:
		return query.WhereIn("status", []ConversationStatus{ConversationOpen, ConversationWaiting})
	case ViewMine:
		return query.WhereEq("status", ConversationOpen).WhereEq("assignee_id", userID)
	case ViewUnassigned:
		return query.WhereEq("status", ConversationOpen).WhereNull("assignee_id")
	case ViewWaiting:
		return query.WhereEq("status", ConversationWaiting)
	case ViewClosed:
		return query.WhereEq("status", ConversationClosed)
	case ViewSpam:
		return query.WhereEq("status", ConversationSpam)
	case ViewCampaigns:
		return query.WhereNotNull("campaign_id").WhereNe("status", ConversationSpam)
	}

	return query.WhereEq("status", ConversationOpen)
}

type InboxRow struct {
	ID      uuid.UUID `json:"id"`
	Name    string    `json:"name"`
	Address string    `json:"address"`
	Kind    InboxKind `json:"kind"`
	Unread  int64     `json:"unread"`
}

func InboxRowsOf(ctx context.Context, workspace *Workspace) ([]InboxRow, error) {
	unreadIn, err := UnreadPerInbox(ctx, workspace.ID)
	if err != nil {
		return nil, err
	}

	inboxes, err := model.Related[Inbox](workspace, "inboxes").With("identity").OrderBy("name").Get(ctx)
	if err != nil {
		return nil, err
	}
	rows := make([]InboxRow, len(inboxes))
	for i, inbox := range inboxes {
		rows[i] = InboxRow{ID: inbox.ID, Name: inbox.Name, Address: inbox.Address(inbox.Identity.Name), Kind: inbox.Kind, Unread: unreadIn[inbox.ID]}
	}

	return rows, nil
}

type DomainChoice struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}

// VerifiedDomainsOf lists the verified domains an inbox's address can be at.
func VerifiedDomainsOf(ctx context.Context, workspace *Workspace) ([]DomainChoice, error) {
	domains, err := model.Related[Identity](workspace, "identities").
		WhereEq("kind", DomainIdentity).
		WhereEq("receiving", false).
		WhereEq("status", IdentityVerified).
		OrderBy("name").
		Get(ctx)
	choices := make([]DomainChoice, len(domains))
	for i, domain := range domains {
		choices[i] = DomainChoice{ID: domain.ID, Name: domain.Name}
	}

	return choices, err
}

// ReceivingAt is the domain's in. sub-domain, which has to verify before any email arrives.
func ReceivingAt(ctx context.Context, workspace *Workspace, domain *Identity) (*Receiving, error) {
	subDomain, err := SubDomainOf(ctx, workspace, domain)
	if err != nil || subDomain == nil {
		return nil, err
	}
	receiving, err := ReceivingOf(ctx, subDomain)

	return &receiving, err
}

func SubDomainOf(ctx context.Context, workspace *Workspace, domain *Identity) (*Identity, error) {
	subDomain, err := model.Query[Identity]().
		WhereEq("workspace_id", workspace.ID).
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
