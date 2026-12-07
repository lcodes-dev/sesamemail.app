package contactimports

import (
	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/queue"
	"go.laravel.com/storage"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/audience"
	"app/handlers/contactlists"
	"app/models"
)

type UploadContacts struct {
	File     *web.Upload `json:"file"`
	Attested bool        `json:"attested"`
}

func (f *UploadContacts) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.File, rule.Required, rule.Extensions("csv", "txt"), rule.Max(16384)),
	)
}

func Store(r *web.Request) *web.Response {
	workspace, list, err := contactlists.Find(r)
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
	user := auth.User[models.User](r)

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
	if _, err := form.File.StoreAs(r, storage.From(r), "imports", imp.ID.String()+".csv"); err != nil {
		return web.Fail(err)
	}
	if _, err := queue.Dispatch(r, audience.ImportContacts{ImportID: imp.ID}); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Importing "+imp.Filename+".")

	return contactlists.RedirectToShow(&workspace, &list)
}
