package suppressions

import (
	"strings"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"
	"uuid"

	"app/handlers/contactlists"
	"app/models"
	"app/services"
)

type SuppressAddress struct {
	Email string  `json:"email" transform:"lowercase"`
	Note  *string `json:"note"`
}

func (f *SuppressAddress) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Email, rule.Message(rule.Required, "Enter the address to suppress."), rule.Email, rule.Max(254)),
		rule.Field(&f.Note, rule.Max(500)),
	)
}

// row is a suppressed address with how it got there: the email that bounced or was reported, or who added it.
type row struct {
	ID          uuid.UUID                `json:"id"`
	Email       string                   `json:"email"`
	Reason      models.SuppressionReason `json:"reason"`
	Detail      *string                  `json:"detail"`
	SourceEmail *string                  `json:"source_email"`
	AddedBy     *string                  `json:"added_by"`
	Note        *string                  `json:"note"`
	CreatedAt   time.Time                `json:"created_at"`
}

func Index(r *web.Request) *web.Response {
	workspace, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return web.Fail(err)
	}
	suppressions, err := db.Select[row](r, `
		select suppressions.id, suppressions.email, suppressions.reason, suppressions.detail, suppressions.note,
		       suppressions.created_at, coalesce(campaigns.name, messages.client_ref) as source_email,
		       users.name as added_by
		from suppressions
		left join email_events on email_events.id = suppressions.email_event_id
		left join campaigns on campaigns.id = email_events.campaign_id
		left join messages on messages.id = email_events.message_id
		left join users on users.id = suppressions.created_by
		where suppressions.workspace_id = ?
		order by suppressions.created_at desc`, workspace.ID)
	if err != nil {
		return web.Fail(err)
	}
	tabs, err := contactlists.TabsOf(r, &workspace)
	if err != nil {
		return web.Fail(err)
	}
	account, err := accountLists(r, &workspace)
	if err != nil {
		return web.Fail(err)
	}
	canManage, err := auth.Can(r, models.ManageMarketing(&workspace))
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("suppressions/Index", inertia.Props{
		"tabs":         tabs,
		"suppressions": suppressions,
		"account":      account,
		"can_manage":   canManage,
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
	form, err := r.Validate[SuppressAddress]()
	if err != nil {
		return web.Fail(err)
	}

	origin := models.Origin{CreatedBy: &models.CurrentUser(r).ID}
	if form.Note != nil && strings.TrimSpace(*form.Note) != "" {
		origin.Note = form.Note
	}
	if err := models.Suppress(r, workspace.ID, form.Email, models.Manual, "manual", origin); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", form.Email+" won't get email from this workspace.")

	return web.RedirectRoute("suppressions.index", "workspace", workspace.Slug)
}

func Destroy(r *web.Request) *web.Response {
	workspace, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return web.Fail(err)
	}
	suppression, err := model.Related[models.Suppression](&workspace, "suppressions").FromRoute(r, "suppression")
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.ManageMarketing(&workspace)); err != nil {
		return web.Fail(err)
	}

	if err := model.Delete(r, &suppression); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", suppression.Email+" can get email again.")

	return web.RedirectRoute("suppressions.index", "workspace", workspace.Slug)
}

type accountList struct {
	Region    string `json:"region"`
	Addresses any    `json:"addresses"`
}

// accountLists shows a BYO account's own SES list, which also blocks sends, including direct ones.
func accountLists(r *web.Request, workspace *models.Workspace) ([]accountList, error) {
	lists := []accountList{}
	if workspace.Mode != models.Byo {
		return lists, nil
	}
	connection, err := models.ConnectionOf(r, workspace)
	if err != nil || connection == nil {
		return lists, err
	}
	driver, err := services.From(r).AWS()
	if err != nil {
		return nil, err
	}
	regions, err := connection.SortedRegions(r)
	if err != nil {
		return nil, err
	}

	for _, region := range regions {
		addresses, err := driver.AccountSuppressions(r, connection.Target(region.Region))
		if err != nil {
			return nil, err
		}
		lists = append(lists, accountList{region.Region, addresses})
	}

	return lists, nil
}
