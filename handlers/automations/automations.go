// Package automations is where people make automations and see who is in them.
package automations

import (
	"context"
	"reflect"
	"slices"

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
)

type NewAutomation struct {
	Recipe   string `json:"recipe"`
	TimeZone string `json:"time_zone"`
	// ListID is whose people it writes to. Left out, it's picked when there is only one.
	ListID *uuid.UUID `json:"list_id"`
}

type SaveAutomation struct {
	Name        string                `json:"name"`
	Kind        models.AutomationKind `json:"kind"`
	ListID      *uuid.UUID            `json:"list_id"`
	FromAddress *string               `json:"from_address" transform:"lowercase"`
	Draft       models.Flow           `json:"draft"`
}

func Index(r *web.Request) *web.Response {
	workspace := access.Workspace(r)
	made, err := models.AutomationsOf(r, workspace.ID)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("automations/Index", inertia.Props{"automations": made, "recipes": automations.Recipes})
}

type Start struct {
	Recipe string `json:"recipe"`
}

func (f *Start) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Recipe, rule.Max(50)))
}

// Create picks what to start from, and then what that recipe needs: a list, or an event from the customer's app.
func Create(r *web.Request) *web.Response {
	workspace := access.Workspace(r)
	form, err := r.Query[Start]()
	if err != nil {
		return web.Fail(err)
	}
	recipe, _ := recipeOf(form.Recipe)

	return inertia.Render("automations/Create", inertia.Props{
		"recipes": automations.Recipes,
		"recipe":  form.Recipe,
		// Whether the customer's app has reported the event yet.
		"arrived": func(ctx context.Context) (bool, error) {
			if recipe.Event == "" {
				return false, nil
			}

			return model.Query[models.ContactEvent]().WhereEq("workspace_id", workspace.ID).WhereEq("name", recipe.Event).Exists(ctx)
		},
		"lists": model.Related[models.ContactList](&workspace, "contact_lists").OrderBy("name").Get,
		"counts": func(ctx context.Context) ([]models.MemberCounts, error) {
			return models.MemberCountsOf(ctx, workspace.ID)
		},
		"senders": func(ctx context.Context) ([]models.SenderOption, error) {
			return models.SenderOptions(ctx, &workspace)
		},
	})
}

func recipeOf(key string) (automations.Recipe, bool) {
	at := slices.IndexFunc(automations.Recipes, func(recipe automations.Recipe) bool { return recipe.Key == key })
	if at < 0 {
		return automations.Recipe{}, false
	}

	return automations.Recipes[at], true
}

func Store(r *web.Request) *web.Response {
	workspace := access.Workspace(r)
	var form NewAutomation
	err := r.ValidateInto(&form,
		rule.Field(&form.Recipe, rule.Required),
		rule.Field(&form.TimeZone, rule.Required, rule.Timezone),
		rule.Field(&form.ListID, rule.Message(model.Exists[models.ContactList]().Where("workspace_id", workspace.ID), "Pick one of this workspace's lists.")),
	)
	if err != nil {
		return web.Fail(err)
	}
	recipe, ok := recipeOf(form.Recipe)
	if !ok {
		return web.Invalid("recipe", "Pick what to start from.")
	}
	automation := models.Automation{
		WorkspaceID: workspace.ID, Name: recipe.Name, Kind: recipe.Kind, CreatedBy: &models.CurrentUser(r).ID,
	}
	if recipe.Key == "blank" {
		automation.Name = "New automation"
	}
	if recipe.Kind == models.MarketingAutomation {
		automation.ListID = form.ListID
	}
	flow := recipe.Flow
	flow.TimeZone, flow.Entry = form.TimeZone, models.Entry{Rule: models.EnterOnce}
	automation.Draft = db.NewJSON(flow)
	if err := prefill(r, &workspace, &automation); err != nil {
		return web.Fail(err)
	}
	if err := model.Create(r, &automation); err != nil {
		return web.Fail(err)
	}

	return web.RedirectRoute("automations.show", "workspace", &workspace, "automation", &automation)
}

// prefill picks the list and sender when there's only one to pick.
func prefill(ctx context.Context, workspace *models.Workspace, automation *models.Automation) error {
	if automation.Kind == models.MarketingAutomation {
		lists, err := model.Related[models.ContactList](workspace, "contact_lists").
			When(automation.ListID != nil, func(q *model.Builder[models.ContactList]) *model.Builder[models.ContactList] {
				return q.WhereEq("id", *automation.ListID)
			}).
			Limit(2).Get(ctx)
		if err != nil {
			return err
		}
		if len(lists) == 1 {
			automation.ListID = &lists[0].ID
			if lists[0].FromAddress != nil {
				automation.FromAddress = *lists[0].FromAddress
			}
		}
	}
	if automation.FromAddress != "" {
		return nil
	}
	senders, err := models.SenderOptions(ctx, workspace)
	if err != nil {
		return err
	}
	for _, sender := range senders {
		if sender.Verified && len(sender.Addresses) > 0 {
			automation.FromAddress = sender.Addresses[0]
			break
		}
	}

	return nil
}

func Show(r *web.Request) *web.Response {
	workspace, automation, err := fromRoute(r)
	if err != nil {
		return web.Fail(err)
	}
	var version *models.AutomationVersion
	if automation.VersionID != nil {
		found, err := model.Find[models.AutomationVersion](r, *automation.VersionID)
		if err != nil {
			return web.Fail(err)
		}
		version = &found
	}
	emails, err := emailsFor(r, &workspace, &automation)
	if err != nil {
		return web.Fail(err)
	}
	todos, err := automations.Unfinished(r, &workspace, &automation)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("automations/Show", inertia.Props{
		"automation": automation,
		"version":    version,
		"changed":    version == nil || !reflect.DeepEqual(version.Flow.V, automation.Draft.V),
		"todos":      todos,
		"emails":     emails,
		"started":    inertia.Lazy(func(ctx context.Context) (models.Started, error) { return models.StartedOf(ctx, automation.ID) }),
		"running": inertia.Lazy(func(ctx context.Context) (int, error) {
			return model.Query[models.Enrollment]().WhereEq("automation_id", automation.ID).WhereEq("status", models.Enrolled).Count(ctx)
		}),
		"counts": inertia.Lazy(func(ctx context.Context) ([]models.StepCount, error) { return models.StepCountsOf(ctx, automation.ID) }),
		"people": inertia.Scroll(func(ctx context.Context) (any, error) {
			return model.Query[models.Enrollment]().With("contact", "steps").WhereEq("automation_id", automation.ID).
				Latest("started_at").Latest("id").CursorPaginate(ctx, r.Page(50))
		}),
		"lists":     inertia.Lazy(model.Related[models.ContactList](&workspace, "contact_lists").OrderBy("name").Get),
		"endpoints": inertia.Lazy(model.Query[models.WebhookEndpoint]().WhereEq("workspace_id", workspace.ID).OrderBy("url").Get),
		"senders": inertia.Lazy(func(ctx context.Context) ([]models.SenderOption, error) {
			return models.SenderOptions(ctx, &workspace)
		}),
		"filter_options": inertia.Lazy(func(ctx context.Context) (segments.Options, error) {
			return segments.OptionsOf(ctx, workspace.ID)
		}),
	})
}

// emailsFor are the approved emails it can send, and the earlier versions it already sends.
func emailsFor(ctx context.Context, workspace *models.Workspace, automation *models.Automation) ([]models.ApprovedEmail, error) {
	kind := models.TemplateMarketing
	if automation.Kind == models.AccountAutomation {
		kind = models.TemplateTransactional
	}
	emails, err := models.ApprovedEmailsOf(ctx, workspace.ID, kind)
	if err != nil {
		return nil, err
	}
	pinned := automations.EmailsIn(automation.Draft.V.Steps)
	pinned = slices.DeleteFunc(pinned, func(id uuid.UUID) bool {
		return slices.ContainsFunc(emails, func(email models.ApprovedEmail) bool { return email.VersionID == id })
	})
	if len(pinned) == 0 {
		return emails, nil
	}
	earlier, err := models.EmailVersionsOf(ctx, workspace.ID, pinned)

	return append(emails, earlier...), err
}

// Update saves the draft. People only go through it once it's published, except for the name.
func Update(r *web.Request) *web.Response {
	workspace, automation, err := fromRoute(r)
	if err != nil {
		return web.Fail(err)
	}
	var form SaveAutomation
	err = r.ValidateInto(&form,
		rule.Field(&form.Name, rule.Required.Message("Give it a name."), rule.Max(120)),
		rule.Field(&form.Kind, rule.In(models.MarketingAutomation, models.AccountAutomation)),
		rule.Field(&form.ListID, rule.Message(model.Exists[models.ContactList]().Where("workspace_id", workspace.ID), "Pick one of this workspace's lists.")),
		rule.Field(&form.FromAddress, rule.Email, rule.Max(254), models.VerifiedSender(&workspace)),
	)
	if err != nil {
		return web.Fail(err)
	}
	if automation.VersionID != nil && form.Kind != automation.Kind {
		return web.Invalid("kind", "This can't change once an automation has been on. Make a new one.")
	}
	from := ""
	if form.FromAddress != nil {
		from = *form.FromAddress
	}
	if form.Draft.Steps == nil {
		form.Draft.Steps = []models.Step{}
	}
	if form.Kind == models.AccountAutomation {
		form.ListID = nil
	}
	err = model.Update(r, &automation, db.Values{
		"name": form.Name, "kind": form.Kind, "list_id": form.ListID, "from_address": from, "draft": db.NewJSON(form.Draft),
	})
	if err != nil {
		return web.Fail(err)
	}

	return web.RedirectRoute("automations.show", "workspace", &workspace, "automation", &automation)
}

func Destroy(r *web.Request) *web.Response {
	workspace, automation, err := fromRoute(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := model.Delete(r, &automation); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", automation.Name+" deleted. Nobody gets its emails anymore.")

	return web.RedirectRoute("automations.index", "workspace", &workspace)
}

func fromRoute(r *web.Request) (models.Workspace, models.Automation, error) {
	workspace := access.Workspace(r)
	automation, err := model.Query[models.Automation]().WhereEq("workspace_id", workspace.ID).FromRoute(r, "automation")

	return workspace, automation, err
}
