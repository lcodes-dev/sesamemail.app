package templates

import (
	"context"
	"io"

	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/storage"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/access"
	"app/actions"
	"app/models"
)

type Assets struct{}

type UploadImage struct {
	Image *web.Upload `json:"image"`
}

func (f *UploadImage) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Image,
			rule.Required,
			rule.Max(actions.MaxTemplateAssetBytes/1024),
			rule.Func(func(_ context.Context, field validation.Field) error {
				file, ok := field.File()
				if !ok || !actions.AllowedTemplateAssetMIME(file.ContentType()) {
					return field.Fail("Upload a PNG, JPEG, GIF or WebP image.")
				}

				return nil
			}),
		),
	)
}

func (Assets) Store(r *web.Request) *web.Response {
	workspace := access.Workspace(r)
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
	user := models.CurrentUser(r)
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
	workspace := access.Workspace(r)
	if err := auth.Authorize(r, models.EditTemplates(&workspace)); err != nil {
		return web.Fail(err)
	}
	asset, err := model.Related[models.TemplateAsset](&workspace, "template_assets").FromRoute(r, "template_asset")
	if err != nil {
		return web.Fail(err)
	}

	if err := model.Delete(r, &asset); err != nil {
		return web.Fail(err)
	}
	if err := storage.Use(models.TemplateAssetDisk).Delete(r, asset.Path); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Image deleted. Emails already sent with it show a broken image.")

	return web.Back()
}
