package contactlists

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

	"app/actions"
	"app/models"
)

type SaveList struct {
	Name        string  `json:"name"`
	Description *string `json:"description"`
	DoubleOptIn bool    `json:"double_opt_in"`
	FromAddress *string `json:"from_address" transform:"lowercase"`
}

func (f *SaveList) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
		rule.Field(&f.Description, rule.Max(1000)),
		rule.Field(&f.FromAddress, rule.Email, rule.Max(254)),
	)
}

type MemberFilters struct {
	Status models.MemberStatus `json:"status"`
}

func (f *MemberFilters) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Status, rule.In(models.MemberPending, models.MemberSubscribed, models.MemberUnsubscribed)))
}

// Tabs is how many lists and suppressed addresses Audience's two tabs hold.
type Tabs struct {
	Lists      int `json:"lists"`
	Suppressed int `json:"suppressed"`
}

func TabsOf(ctx context.Context, workspace *models.Workspace) (Tabs, error) {
	lists, err := model.Related[models.ContactList](workspace, "contact_lists").Count(ctx)
	if err != nil {
		return Tabs{}, err
	}
	suppressed, err := model.Related[models.Suppression](workspace, "suppressions").Count(ctx)

	return Tabs{lists, suppressed}, err
}

type MemberCounts struct {
	ListID       uuid.UUID `json:"list_id"`
	Subscribed   int64     `json:"subscribed"`
	Pending      int64     `json:"pending"`
	Unsubscribed int64     `json:"unsubscribed"`
}

func Index(r *web.Request) *web.Response {
	workspace, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return web.Fail(err)
	}
	lists, err := model.Related[models.ContactList](&workspace, "contact_lists").OrderBy("name").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	counts, err := memberCounts(r, &workspace)
	if err != nil {
		return web.Fail(err)
	}
	tabs, err := TabsOf(r, &workspace)
	if err != nil {
		return web.Fail(err)
	}
	senders, err := models.SenderOptions(r, &workspace)
	if err != nil {
		return web.Fail(err)
	}
	canManage, err := auth.Can(r, models.ManageMarketing(&workspace))
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("contact_lists/Index", inertia.Props{
		"tabs":       tabs,
		"lists":      lists,
		"counts":     counts,
		"senders":    senders,
		"can_manage": canManage,
	})
}

func Show(r *web.Request) *web.Response {
	workspace, list, err := Find(r)
	if err != nil {
		return web.Fail(err)
	}
	filters, err := r.Query[MemberFilters]()
	if err != nil {
		return web.Fail(err)
	}
	status := filters.Status
	counts, err := memberCounts(r, &workspace)
	if err != nil {
		return web.Fail(err)
	}
	var listCounts *MemberCounts
	for _, count := range counts {
		if count.ListID == list.ID {
			listCounts = &count
		}
	}
	senders, err := models.SenderOptions(r, &workspace)
	if err != nil {
		return web.Fail(err)
	}
	canManage, err := auth.Can(r, models.ManageMarketing(&workspace))
	if err != nil {
		return web.Fail(err)
	}
	var latest *models.ContactImport
	if imp, err := model.Query[models.ContactImport]().WhereEq("list_id", list.ID).Latest("created_at").First(r); err == nil {
		latest = &imp
	} else if !db.IsNotFound(err) {
		return web.Fail(err)
	}

	return inertia.Render("contact_lists/Show", inertia.Props{
		"members": inertia.Scroll(func(ctx context.Context) (any, error) {
			page, err := model.Related[models.ListedContact](&list, "contacts").
				When(status != "", func(q *model.Builder[models.ListedContact]) *model.Builder[models.ListedContact] {
					return q.WhereEq("list_members.status", status)
				}).
				Latest("list_members.created_at").
				Latest("contacts.id").
				Paginate(ctx, r.Page(50))
			if err != nil {
				return nil, err
			}

			return page.Appends(url.Values{"status": {string(status)}}), nil
		}),
		"list":       list,
		"counts":     listCounts,
		"import":     latest,
		"senders":    senders,
		"can_manage": canManage,
	})
}

func Store(r *web.Request) *web.Response {
	workspace, form, err := validated(r)
	if err != nil {
		return web.Fail(err)
	}

	list := models.ContactList{
		WorkspaceID: workspace.ID,
		Name:        form.Name,
		Description: form.Description,
		DoubleOptIn: form.DoubleOptIn,
		FromAddress: form.FromAddress,
	}
	if err := model.Create(r, &list); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "List created.")

	return RedirectToShow(&workspace, &list)
}

func Update(r *web.Request) *web.Response {
	workspace, form, err := validated(r)
	if err != nil {
		return web.Fail(err)
	}
	list, err := model.Related[models.ContactList](&workspace, "contact_lists").FromRoute(r, "contact_list")
	if err != nil {
		return web.Fail(err)
	}

	err = model.Update(r, &list, db.Values{
		"name":          form.Name,
		"description":   form.Description,
		"double_opt_in": form.DoubleOptIn,
		"from_address":  form.FromAddress,
	})
	if err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "List saved.")

	return RedirectToShow(&workspace, &list)
}

func Destroy(r *web.Request) *web.Response {
	workspace, list, err := Find(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.ManageMarketing(&workspace)); err != nil {
		return web.Fail(err)
	}

	if err := model.Delete(r, &list); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "List deleted. Its contacts stay in the workspace.")

	return web.RedirectRoute("contact-lists.index", "workspace", workspace.Slug)
}

// Find is the workspace and the list of it that the route names.
func Find(r *web.Request) (models.Workspace, models.ContactList, error) {
	workspace, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return workspace, models.ContactList{}, err
	}
	list, err := model.Related[models.ContactList](&workspace, "contact_lists").FromRoute(r, "contact_list")

	return workspace, list, err
}

func RedirectToShow(workspace *models.Workspace, list *models.ContactList) *web.Response {
	return web.RedirectRoute("contact-lists.show", "workspace", workspace.Slug, "contact_list", list.ID.String())
}

// validated authorizes the user and checks the sender. Tenants share the platform's reputation, so their lists
// always confirm new members.
func validated(r *web.Request) (models.Workspace, SaveList, error) {
	var form SaveList
	workspace, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return workspace, form, err
	}
	if err := auth.Authorize(r, models.ManageMarketing(&workspace)); err != nil {
		return workspace, form, err
	}
	if err := r.ValidateInto(&form); err != nil {
		return workspace, form, err
	}

	if workspace.Mode == models.Tenant && !form.DoubleOptIn {
		return workspace, form, actions.Invalid("double_opt_in", "Lists on shared AWS always ask new contacts to confirm.")
	}
	if form.FromAddress == nil {
		if form.DoubleOptIn {
			return workspace, form, actions.Invalid("from_address", "Pick who sends the confirmation email.")
		}
		return workspace, form, nil
	}
	verified, err := model.Related[models.Identity](&workspace, "identities").Scope(models.SendsAs(*form.FromAddress)).Exists(r)
	if err != nil {
		return workspace, form, err
	}
	if !verified {
		return workspace, form, actions.Invalid("from_address", *form.FromAddress+" isn't a verified sender of this workspace.")
	}

	return workspace, form, nil
}

func memberCounts(ctx context.Context, workspace *models.Workspace) ([]MemberCounts, error) {
	return db.Select[MemberCounts](ctx, `
		select list_id,
			count(*) filter (where list_members.status = ?) as subscribed,
			count(*) filter (where list_members.status = ?) as pending,
			count(*) filter (where list_members.status = ?) as unsubscribed
		from list_members join contact_lists on contact_lists.id = list_members.list_id
		where contact_lists.workspace_id = ?
		group by list_id`,
		models.MemberSubscribed, models.MemberPending, models.MemberUnsubscribed, workspace.ID)
}
