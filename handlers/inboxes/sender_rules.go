package inboxes

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"
	"uuid"

	"app/access"
	"app/models"
)

// SenderRules keeps the addresses and domains the team blocks or always lets through.
type SenderRules struct{}

type SaveRule struct {
	Pattern        string                `json:"pattern"`
	Kind           models.SenderRuleKind `json:"kind"`
	Reason         *string               `json:"reason"`
	ConversationID *uuid.UUID            `json:"conversation_id"`
}

func (f *SaveRule) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Pattern, rule.Required, rule.Max(254)),
		rule.Field(&f.Kind, rule.Required, rule.In(models.RuleBlock, models.RuleAllow)),
		rule.Field(&f.Reason, rule.Max(255)),
	)
}

func (SenderRules) Index(r *web.Request) *web.Response {
	workspace := access.Workspace(r)
	rules, err := model.Related[models.SenderRule](&workspace, "sender_rules").OrderBy("pattern").Get(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("sender_rules/Index", inertia.Props{"sender_rules": rules})
}

func (SenderRules) Store(r *web.Request) *web.Response {
	workspace := access.Workspace(r)
	form, err := r.Validate[SaveRule]()
	if err != nil {
		return web.Fail(err)
	}
	pattern, ok := models.NormalizeSenderPattern(form.Pattern)
	if !ok {
		return web.Invalid("pattern", "Enter an email like alice@example.com or a domain like @example.com.")
	}
	if form.Kind == models.RuleBlock {
		own, err := models.BlocksOwnDomain(r, workspace.ID, pattern)
		if err != nil {
			return web.Fail(err)
		}
		if own {
			return web.Invalid("pattern", "You can't block "+pattern+" because it's one of your own domains.")
		}
	}
	var conversation *models.Conversation
	if form.ConversationID != nil && form.Kind == models.RuleBlock {
		found, err := model.Related[models.Conversation](&workspace, "conversations").
			WhereEq("id", *form.ConversationID).First(r)
		if err != nil {
			return web.Fail(err)
		}
		conversation = &found
	}
	userID := models.CurrentUser(r).ID
	err = db.Transaction(r, func(ctx context.Context) error {
		if _, err := models.UpsertSenderRule(ctx, workspace.ID, pattern, form.Kind, form.Reason, userID); err != nil {
			return err
		}
		if conversation != nil {
			return model.Update(ctx, conversation, db.Values{"status": models.ConversationSpam})
		}
		return nil
	})
	if err != nil {
		return web.Fail(err)
	}
	if form.Kind == models.RuleBlock {
		inertia.Flash(r, "toast", "Blocked "+pattern+".")
	} else {
		inertia.Flash(r, "toast", "Allowed "+pattern+".")
	}

	return web.Back()
}

func (SenderRules) Destroy(r *web.Request) *web.Response {
	workspace := access.Workspace(r)
	rule, err := model.Related[models.SenderRule](&workspace, "sender_rules").FromRoute(r, "sender_rule")
	if err != nil {
		return web.Fail(err)
	}
	if err := model.Delete(r, &rule); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Rule removed.")

	return web.Back()
}
