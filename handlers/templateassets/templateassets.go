package templateassets

import (
	"crypto/sha256"
	"encoding/hex"
	"io"

	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/storage"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/models"
)

type UploadImage struct {
	Image *web.Upload `json:"image"`
}

func (f *UploadImage) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Image, rule.Required, rule.Image, rule.Max(5120)))
}

func Store(r *web.Request) *web.Response {
	workspace, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.EditMarketing(&workspace)); err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[UploadImage]()
	if err != nil {
		return web.Fail(err)
	}

	digest, err := checksum(form.Image)
	if err != nil {
		return web.Fail(err)
	}
	exists, err := model.Related[models.TemplateAsset](&workspace, "template_assets").WhereEq("sha256", digest).Exists(r)
	if err != nil {
		return web.Fail(err)
	}
	if !exists {
		path, err := form.Image.StoreAs(r, storage.Use(models.TemplateAssetDisk), "template-assets/"+workspace.ID.String(), digest+"."+form.Image.Extension())
		if err != nil {
			return web.Fail(err)
		}
		filename := []rune(form.Image.Name)
		user := auth.User[models.User](r)
		asset := models.TemplateAsset{
			WorkspaceID: workspace.ID,
			Path:        path,
			Filename:    string(filename[:min(len(filename), 255)]),
			ContentType: form.Image.ContentType(),
			Bytes:       form.Image.Size,
			SHA256:      digest,
			CreatedBy:   &user.ID,
		}
		if err := model.Create(r, &asset); err != nil {
			return web.Fail(err)
		}
	}
	inertia.Flash(r, "toast", "Image uploaded. Copy its address into the HTML.")

	return web.Back()
}

func checksum(upload *web.Upload) (string, error) {
	file, err := upload.Open()
	if err != nil {
		return "", err
	}
	defer file.Close()
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return "", err
	}

	return hex.EncodeToString(hash.Sum(nil)), nil
}

func Destroy(r *web.Request) *web.Response {
	workspace, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.EditMarketing(&workspace)); err != nil {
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
