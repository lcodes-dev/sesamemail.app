package contactlists

import (
	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/queue"
	"go.laravel.com/storage"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/jobs"
	"app/models"
)

type Imports struct{}

type UploadContacts struct {
	File     *web.Upload `json:"file"`
	Attested bool        `json:"attested"`
}

func (f *UploadContacts) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.File, rule.Required, rule.Extensions("csv", "txt"), rule.Max(16384)),
	)
}

func (Imports) Store(r *web.Request) *web.Response {
	workspace, list, err := listFromRoute(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.ManageMarketing(&workspace)); err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[UploadContacts]()
	if err != nil {
		return web.Fail(err)
	}
	user := models.CurrentUser(r)

	filename := []rune(form.File.Name)
	imp := models.ContactImport{
		WorkspaceID: workspace.ID,
		ListID:      list.ID,
		Filename:    string(filename[:min(len(filename), 255)]),
		Attested:    form.Attested,
		Status:      models.ImportQueued,
		CreatedBy:   &user.ID,
	}
	if err := model.Create(r, &imp); err != nil {
		return web.Fail(err)
	}
	path, err := form.File.StoreAs(r, storage.From(r), "imports", imp.ID.String()+".csv")
	if err != nil {
		_ = model.Delete(r, &imp)
		return web.Fail(err)
	}
	if _, err := queue.Dispatch(r, jobs.ImportContacts{ImportID: imp.ID}); err != nil {
		_ = storage.From(r).Delete(r, path)
		_ = model.Delete(r, &imp)
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Importing "+imp.Filename+".")

	return web.RedirectRoute("contact-lists.show", "workspace", &workspace, "contact_list", &list)
}
