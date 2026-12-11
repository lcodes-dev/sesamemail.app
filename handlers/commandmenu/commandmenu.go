// Package commandmenu is what ⌘K offers: what's waiting on the team right now, and what a search finds.
package commandmenu

import (
	"context"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/model"
	"go.laravel.com/web"
	"uuid"

	"app/handlers/conversations"
	"app/models"
)

type unassigned struct {
	IDs    []uuid.UUID `json:"ids"`
	Inbox  string      `json:"inbox"`
	Oldest time.Time   `json:"oldest"`
}

type pending struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}

type found struct {
	ID       uuid.UUID `json:"id"`
	Name     string    `json:"name"`
	Detail   string    `json:"detail"`
	InboxID  uuid.UUID `json:"inbox_id,omitzero"`
	Number   int32     `json:"number,omitzero"`
	Assigned bool      `json:"assigned,omitempty"`
}

type menu struct {
	Unassigned    *unassigned            `json:"unassigned"`
	Unanswered    *models.Conversation   `json:"unanswered"`
	Pending       []pending              `json:"pending"`
	Sandbox       []string               `json:"sandbox"`
	Members       []conversations.Member `json:"members"`
	Conversations []found                `json:"conversations"`
	Templates     []found                `json:"templates"`
	Contacts      []found                `json:"contacts"`
}

// Show is the menu as JSON. With no q it's the suggestions; with q, what matches it.
func Show(r *web.Request) *web.Response {
	workspace, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return web.Fail(err)
	}
	works, err := auth.Can(r, models.WorkConversations(&workspace))
	if err != nil {
		return web.Fail(err)
	}

	var m menu
	if q := strings.TrimSpace(r.URL.Query().Get("q")); q != "" {
		err = m.search(r, &workspace, q, works)
	} else {
		err = m.suggest(r, &workspace, works)
	}
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(m)
}

func (m *menu) suggest(ctx context.Context, workspace *models.Workspace, works bool) error {
	if works {
		waiting, err := model.Related[models.Conversation](workspace, "conversations").
			With("inbox").
			WhereEq("status", models.ConversationOpen).
			WhereNull("assignee_id").
			WhereIn("inbox_id", model.Related[models.Inbox](workspace, "inboxes").WhereEq("kind", models.SupportInbox).Select("id")).
			OrderBy("last_message_at").
			Limit(100).
			Get(ctx)
		if err != nil {
			return err
		}
		if len(waiting) > 0 {
			m.Unassigned = &unassigned{Inbox: waiting[0].Inbox.Name, Oldest: waiting[0].LastMessageAt}
			for _, conversation := range waiting {
				m.Unassigned.IDs = append(m.Unassigned.IDs, conversation.ID)
			}
		}

		oldest, err := model.Related[models.Conversation](workspace, "conversations").
			WhereEq("status", models.ConversationOpen).
			WhereEq("last_from_us", false).
			OrderBy("last_message_at").
			Limit(1).
			Get(ctx)
		if err != nil {
			return err
		}
		if len(oldest) > 0 {
			m.Unanswered = &oldest[0]
		}

		if m.Members, err = conversations.Members(ctx, workspace); err != nil {
			return err
		}
	}

	domains, err := model.Related[models.Identity](workspace, "identities").
		WhereEq("kind", models.DomainIdentity).
		WhereEq("receiving", false).
		WhereIn("status", []models.IdentityStatus{models.IdentityPending, models.IdentityVerifying}).
		OrderBy("created_at").
		Limit(2).
		Get(ctx)
	if err != nil {
		return err
	}
	for _, domain := range domains {
		m.Pending = append(m.Pending, pending{domain.ID, domain.Name})
	}

	m.Sandbox, err = workspace.Regions().WhereEq("status", models.RegionSandbox).OrderBy("region").Pluck[string](ctx, "region")

	return err
}

func (m *menu) search(ctx context.Context, workspace *models.Workspace, q string, works bool) error {
	like := "%" + strings.TrimLeft(q, "#@") + "%"

	if works && !strings.HasPrefix(q, "@") {
		query := model.Related[models.Conversation](workspace, "conversations").With("inbox", "assignee")
		if number, err := strconv.Atoi(strings.TrimPrefix(q, "#")); err == nil {
			query = query.WhereEq("number", number)
		} else {
			query = query.WhereGroup(func(q *model.Builder[models.Conversation]) *model.Builder[models.Conversation] {
				return q.WhereLike("subject", like, false).
					OrWhereLike("customer_email", like, false).
					OrWhereLike("customer_name", like, false)
			})
		}
		matches, err := query.OrderByDesc("last_message_at").Limit(5).Get(ctx)
		if err != nil {
			return err
		}
		for _, conversation := range matches {
			detail := conversation.CustomerEmail
			if conversation.CustomerName != nil {
				detail = *conversation.CustomerName
			}
			detail += " · " + conversation.Inbox.Name + " · " + string(conversation.Status)
			m.Conversations = append(m.Conversations, found{
				ID: conversation.ID, Name: conversation.Subject, Detail: detail,
				InboxID: conversation.InboxID, Number: conversation.Number, Assigned: conversation.AssigneeID != nil,
			})
		}
	}
	if strings.HasPrefix(q, "#") {
		return nil
	}

	if !strings.HasPrefix(q, "@") {
		templates, err := model.Related[models.Template](workspace, "templates").WhereLike("name", like, false).OrderBy("name").Limit(4).Get(ctx)
		if err != nil {
			return err
		}
		for _, template := range templates {
			m.Templates = append(m.Templates, found{ID: template.ID, Name: template.Name, Detail: "Template · " + string(template.Kind)})
		}
	}

	contacts, err := model.Query[models.Contact]().
		WhereEq("workspace_id", workspace.ID).
		WhereGroup(func(q *model.Builder[models.Contact]) *model.Builder[models.Contact] {
			return q.WhereLike("email", like, false).OrWhereLike("name", like, false)
		}).
		OrderBy("email").
		Limit(4).
		Get(ctx)
	for _, contact := range contacts {
		name := contact.Email
		if contact.Name != nil {
			name = *contact.Name
		}
		m.Contacts = append(m.Contacts, found{ID: contact.ID, Name: name, Detail: contact.Email + " · " + string(contact.Status)})
	}

	return err
}
