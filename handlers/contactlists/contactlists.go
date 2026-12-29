package contactlists

import (
	"context"
	"net/url"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"
	"uuid"

	"app/access"
	"app/automations"
	"app/models"
	"app/segments"
	"app/services"
)

type SaveList struct {
	Name        string  `json:"name"`
	Description *string `json:"description"`
	DoubleOptIn bool    `json:"double_opt_in"`
	FromAddress *string `json:"from_address" transform:"lowercase"`
	// InPlace stays on the page that needed the list, and tells it which one was made.
	InPlace bool `json:"in_place"`
}

func (f *SaveList) Rules(r *web.Request) (validation.Rules, error) {
	workspace := access.Workspace(r)

	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
		rule.Field(&f.Description, rule.Max(1000)),
		rule.Field(&f.FromAddress,
			rule.When(f.DoubleOptIn, rule.Required.Message("Pick who sends the confirmation email.")),
			rule.Email,
			rule.Max(254),
			models.VerifiedSender(&workspace),
		),
	), nil
}

type MemberFilters struct {
	Status models.MemberStatus `json:"status"`
	Search string              `json:"q"`
	// Segment shows who a campaign to it would reach.
	Segment *uuid.UUID `json:"segment"`
}

func (f *MemberFilters) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Status, rule.In(models.MemberPending, models.MemberSubscribed, models.MemberUnsubscribed)),
		rule.Field(&f.Search, rule.Max(254)),
	)
}

// members are the people on the list that the filters keep.
func (f *MemberFilters) members(ctx context.Context, list *models.ContactList) (*model.Builder[models.ListedContact], error) {
	members := model.Related[models.ListedContact](list, "contacts")
	if f.Status != "" {
		members = members.WhereEq("list_members.status", f.Status)
	}
	if f.Search != "" {
		members = members.Scope(models.Containing[models.ListedContact](f.Search, "contacts.email", "contacts.name"))
	}
	if f.Segment == nil {
		return members, nil
	}
	segment, err := model.Related[models.Segment](list, "segments").Find(ctx, *f.Segment)
	if db.IsNotFound(err) {
		return members, nil
	} else if err != nil {
		return nil, err
	}
	reached, args, err := segments.Audience(ctx, list.WorkspaceID, list.ID, &segment.Filter.V)
	if err != nil {
		return nil, err
	}

	return members.WhereRaw("contacts.id in (select contacts.id "+reached+")", args...), nil
}

func Index(r *web.Request) *web.Response {
	workspace := access.Workspace(r)
	lists, err := model.Related[models.ContactList](&workspace, "contact_lists").OrderBy("name").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	counts, err := models.MemberCountsOf(r, workspace.ID)
	if err != nil {
		return web.Fail(err)
	}
	tabs, err := workspace.AudienceTabs(r)
	if err != nil {
		return web.Fail(err)
	}
	senders, err := models.SenderOptions(r, &workspace)
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("contact_lists/Index", inertia.Props{
		"tabs":    tabs,
		"lists":   lists,
		"counts":  counts,
		"senders": senders,
	})
}

func Show(r *web.Request) *web.Response {
	workspace, list, err := listFromRoute(r)
	if err != nil {
		return web.Fail(err)
	}
	filters, err := r.Query[MemberFilters]()
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("contact_lists/Show", inertia.Props{
		"members": inertia.Scroll(func(ctx context.Context) (any, error) {
			members, err := filters.members(ctx, &list)
			if err != nil {
				return nil, err
			}
			page, err := members.Latest("list_members.created_at").Latest("contacts.id").Paginate(ctx, r.Page(50))
			if err != nil {
				return nil, err
			}

			query := url.Values{"status": {string(filters.Status)}, "q": {filters.Search}}
			if filters.Segment != nil {
				query.Set("segment", filters.Segment.String())
			}

			return page.Appends(query), nil
		}),
		"signup_form": inertia.Lazy(func(ctx context.Context) (*models.SignupForm, error) {
			form, err := model.Query[models.SignupForm]().WhereEq("list_id", list.ID).First(ctx)
			if db.IsNotFound(err) {
				return nil, nil
			}

			return &form, err
		}),
		"feed": inertia.Lazy(func(ctx context.Context) (*models.Feed, error) {
			if !services.From(ctx).Sesame.BlogNewsletters {
				return nil, nil
			}
			feed, err := model.Query[models.Feed]().WhereEq("list_id", list.ID).First(ctx)
			if db.IsNotFound(err) {
				return nil, nil
			}

			return &feed, err
		}),
		"blog": services.From(r).Sesame.BlogNewsletters,
		"list": list,
		"welcome": inertia.Lazy(func(ctx context.Context) (*models.Automation, error) {
			return models.WelcomeOf(ctx, list.ID)
		}),
		"segments": inertia.Lazy(func(ctx context.Context) ([]models.Segment, error) {
			return model.Related[models.Segment](&list, "segments").OrderBy("name").Get(ctx)
		}),
		"filter_options": inertia.Lazy(func(ctx context.Context) (segments.Options, error) {
			return segments.OptionsOf(ctx, workspace.ID)
		}),
		"counts": inertia.Lazy(func(ctx context.Context) (*models.MemberCounts, error) {
			counts, err := models.MemberCountsOf(ctx, workspace.ID, list.ID)
			if err != nil || len(counts) == 0 {
				return nil, err
			}

			return &counts[0], nil
		}),
		"import": inertia.Lazy(func(ctx context.Context) (*models.ContactImport, error) {
			imp, err := model.Query[models.ContactImport]().WhereEq("list_id", list.ID).Latest("created_at").First(ctx)
			if db.IsNotFound(err) {
				return nil, nil
			}
			if err != nil {
				return nil, err
			}

			return &imp, nil
		}),
		"senders": inertia.Lazy(func(ctx context.Context) ([]models.SenderOption, error) {
			return models.SenderOptions(ctx, &workspace)
		}),
	})
}

func Store(r *web.Request) *web.Response {
	workspace := access.Workspace(r)
	form, err := r.Validate[SaveList]()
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
	if form.InPlace {
		inertia.Flash(r, "list_id", list.ID)

		return web.Back()
	}
	inertia.Flash(r, "toast", "List created.")

	return web.RedirectRoute("contact-lists.show", "workspace", &workspace, "contact_list", &list)
}

func Update(r *web.Request) *web.Response {
	workspace, list, err := listFromRoute(r)
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[SaveList]()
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

	return web.RedirectRoute("contact-lists.show", "workspace", &workspace, "contact_list", &list)
}

func Destroy(r *web.Request) *web.Response {
	workspace, list, err := listFromRoute(r)
	if err != nil {
		return web.Fail(err)
	}

	name, err := automations.UsingList(r, list.ID)
	if err != nil {
		return web.Fail(err)
	}
	if name != "" {
		return web.Invalid("list", "The automation “"+name+"” uses this list. Delete it first.")
	}
	if used, err := model.Query[models.Campaign]().WhereEq("list_id", list.ID).Exists(r); err != nil {
		return web.Fail(err)
	} else if used {
		return web.Invalid("list", "Campaigns were sent to this list, so it stays. Delete them first.")
	}

	if err := model.Delete(r, &list); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "List deleted. Its contacts stay in the workspace.")

	return web.RedirectRoute("contact-lists.index", "workspace", &workspace)
}

func listFromRoute(r *web.Request) (models.Workspace, models.ContactList, error) {
	workspace := access.Workspace(r)
	list, err := model.Related[models.ContactList](&workspace, "contact_lists").FromRoute(r, "contact_list")

	return workspace, list, err
}
