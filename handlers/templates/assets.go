package templates

import (
	"io"

	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/storage"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

type Assets struct{}

type UploadImage struct {
	Image *web.Upload `json:"image"`
}

func (f *UploadImage) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Image, rule.Required, rule.Image, rule.Max(5120)))
}

func (Assets) Store(r *web.Request) *web.Response {
	workspace, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.EditTemplates(&workspace)); err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[UploadImage]()
	if err != nil {
		return web.Fail(err)
	}

	content, err := read(form.Image)
	if err != nil {
		return web.Fail(err)
	}
	user := auth.User[models.User](r)
	if _, err := actions.StoreAsset(r, &workspace, form.Image.Name, form.Image.ContentType(), content, user.ID); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Image uploaded. Copy its address into the HTML.")

	return web.Back()
}

func read(upload *web.Upload) ([]byte, error) {
	file, err := upload.Open()
	if err != nil {
		return nil, err
	}
	defer file.Close()

	return io.ReadAll(file)
}

func (Assets) Destroy(r *web.Request) *web.Response {
	workspace, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.EditTemplates(&workspace)); err != nil {
		return web.Fail(err)
	}
	asset, err := model.Related[models.TemplateAsset](&workspace, "template_assets").FromRoute(r, "template_asset")
	if err != nil {
		return web.Fail(err)
	}

	if err := storage.Use(models.TemplateAssetDisk).Delete(r, asset.Path); err != nil {
		return web.Fail(err)
	}
	if err := model.Delete(r, &asset); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Image deleted. Emails already sent with it show a broken image.")

	return web.Back()
}
