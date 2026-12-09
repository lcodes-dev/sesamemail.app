// Package conversations shows a conversation, and changes its status, priority or assignee.
package conversations

import (
	"context"
	"net/http"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"
	"uuid"

	"app/internal/webhooks"
	"app/models"
)

// ChangeConversation changes one of status, priority or assignee; the others stay as they are.
type ChangeConversation struct {
	Status     *models.ConversationStatus `json:"status"`
	Priority   *models.Priority           `json:"priority"`
	AssigneeID *uuid.UUID                 `json:"assignee_id"`
	Unassign   bool                       `json:"unassign"`
}

func (f *ChangeConversation) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Status, rule.In(models.ConversationOpen, models.ConversationWaiting, models.ConversationClosed, models.ConversationSpam)),
		rule.Field(&f.Priority, rule.In(models.NoPriority, models.LowPriority, models.MediumPriority, models.HighPriority, models.Urgent)),
	)
}

type member struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}

type contact struct {
	ID     uuid.UUID            `json:"id"`
	Email  string               `json:"email"`
	Name   *string              `json:"name"`
	Status models.ContactStatus `json:"status"`
	Since  time.Time            `json:"since"`
	Lists  []string             `json:"lists"`
}

type sentEmail struct {
	SesMessageID string            `json:"ses_message_id"`
	Subject      *string           `json:"subject"`
	SentAt       time.Time         `json:"sent_at"`
	Events       db.JSON[[]string] `json:"events"`
}

func Show(r *web.Request) *web.Response {
	workspace, conversation, err := fromRoute(r)
	if err != nil {
		return web.Fail(err)
	}

	inbox, err := model.Query[models.Inbox]().With("identity").WhereEq("id", conversation.InboxID).First(r)
	if err != nil {
		return web.Fail(err)
	}
	messages, err := model.Related[models.ConversationMessage](&conversation, "messages").OrderBy("created_at").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	memberships, err := model.Related[models.Membership](&workspace, "memberships").With("user").OrderBy("created_at").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	members := make([]member, len(memberships))
	for i, membership := range memberships {
		members[i] = member{membership.User.ID, membership.User.Name}
	}
	previous, err := model.Query[models.Conversation]().
		WhereEq("workspace_id", workspace.ID).
		WhereEq("customer_email", conversation.CustomerEmail).
		WhereNe("id", conversation.ID).
		OrderByDesc("last_message_at").
		Limit(5).
		Get(r)
	if err != nil {
		return web.Fail(err)
	}
	known, err := contactOf(r, &conversation)
	if err != nil {
		return web.Fail(err)
	}
	sent, err := sentTo(r, &workspace, conversation.CustomerEmail)
	if err != nil {
		return web.Fail(err)
	}
	savedReplies, err := model.Related[models.SavedReply](&workspace, "saved_replies").OrderBy("name").Get(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("conversations/Show", inertia.Props{
		"inbox": map[string]any{
			"id":        inbox.ID,
			"name":      inbox.Name,
			"address":   inbox.Address(inbox.Identity.Name),
			"signature": inbox.Signature,
		},
		"messages":      messages,
		"members":       members,
		"contact":       known,
		"sent":          sent,
		"previous":      previous,
		"saved_replies": savedReplies,
		"conversation":  conversation,
	})
}

func Update(r *web.Request) *web.Response {
	workspace, conversation, err := fromRoute(r)
	if err != nil {
		return web.Fail(err)
	}
	var form ChangeConversation
	if err := r.ValidateInto(&form); err != nil {
		return web.Fail(err)
	}

	values := db.Values{}
	if form.Status != nil {
		values["status"] = *form.Status
	}
	if form.Priority != nil {
		values["priority"] = *form.Priority
	}
	switch {
	case form.Unassign:
		values["assignee_id"] = nil
	case form.AssigneeID != nil:
		role, err := models.RoleOf(r, workspace.ID, *form.AssigneeID)
		if err != nil {
			return web.Fail(err)
		}
		if role == "" {
			return web.Abort(http.StatusUnprocessableEntity)
		}
		values["assignee_id"] = *form.AssigneeID
	}
	if len(values) > 0 {
		if err := model.Update(r, &conversation, values); err != nil {
			return web.Fail(err)
		}
	}
	if err := webhooks.Notify(r, &workspace, "conversation.updated", nil, conversation.WebhookData()); err != nil {
		return web.Fail(err)
	}

	return web.Back()
}

// fromRoute is the conversation the route names, for a member who may work it.
func fromRoute(r *web.Request) (models.Workspace, models.Conversation, error) {
	workspace, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return workspace, models.Conversation{}, err
	}
	conversation, err := model.Related[models.Conversation](&workspace, "conversations").FromRoute(r, "conversation")
	if err != nil {
		return workspace, conversation, err
	}

	return workspace, conversation, auth.Authorize(r, models.WorkConversations(&workspace))
}

// contactOf is who wrote in, as the audience knows them.
func contactOf(ctx context.Context, conversation *models.Conversation) (*contact, error) {
	if conversation.ContactID == nil {
		return nil, nil
	}
	found, err := model.Query[models.Contact]().With("lists").WhereEq("id", *conversation.ContactID).First(ctx)
	if db.IsNotFound(err) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	lists := make([]string, len(found.Lists))
	for i, list := range found.Lists {
		lists[i] = list.Name
	}

	return &contact{found.ID, found.Email, found.Name, found.Status, found.CreatedAt, lists}, nil
}

// sentTo is the last emails the workspace sent the address, with what happened to each.
func sentTo(ctx context.Context, workspace *models.Workspace, email string) ([]sentEmail, error) {
	return db.Select[sentEmail](ctx, `
		select email_events.ses_message_id,
			coalesce(max(campaigns.name), max(email_events.payload->'mail'->'commonHeaders'->>'subject')) as subject,
			min(email_events.occurred_at) as sent_at,
			jsonb_agg(distinct email_events.event_type) as events
		from email_events
		left join campaigns on campaigns.id = email_events.campaign_id
		where email_events.workspace_id = ? and email_events.recipient = ?
		group by email_events.ses_message_id
		order by sent_at desc
		limit 5`,
		workspace.ID, email)
}
