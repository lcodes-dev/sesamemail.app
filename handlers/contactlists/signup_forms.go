package contactlists

import (
	"context"
	"net/url"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/str"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

// SignupForm is the form people join the list with.
type SignupForm struct{}

type SaveForm struct {
	Enabled        bool                 `json:"enabled"`
	Title          string               `json:"title"`
	Description    string               `json:"description"`
	AskName        bool                 `json:"ask_name"`
	Fields         []models.SignupField `json:"fields"`
	Consent        string               `json:"consent"`
	Success        string               `json:"success"`
	AllowedOrigins []string             `json:"allowed_origins"`
}

func (f *SaveForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Title, rule.Required, rule.Max(255)),
		rule.Field(&f.Description, rule.Max(1000)),
		rule.Field(&f.Fields, rule.Max(5), rule.Func(func(_ context.Context, field validation.Field) error {
			seen := map[string]bool{}
			for _, asked := range f.Fields {
				key := attributeKey(asked)
				if key == "" || len(asked.Label) > 100 || seen[key] {
					return field.Fail("Give each question its own short name.")
				}
				seen[key] = true
			}

			return nil
		})),
		rule.Field(&f.Consent, rule.Max(1000)),
		rule.Field(&f.Success, rule.Max(255)),
		rule.Field(&f.AllowedOrigins, rule.Max(20), rule.Each(rule.Max(255), rule.Func(func(_ context.Context, field validation.Field) error {
			site, err := url.Parse(field.String())
			if err != nil || site.Host == "" || site.Scheme != "https" && site.Hostname() != "localhost" {
				return field.Fail("Write each site like https://acme.io.")
			}

			return nil
		}))),
	)
}

func (SignupForm) Update(r *web.Request) *web.Response {
	workspace, list, err := listFromRoute(r)
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[SaveForm]()
	if err != nil {
		return web.Fail(err)
	}
	settings := models.SignupSettings{
		Title: form.Title, Description: form.Description, AskName: form.AskName, Fields: []models.SignupField{}, Consent: form.Consent, Success: form.Success,
	}
	for _, field := range form.Fields {
		settings.Fields = append(settings.Fields, models.SignupField{Key: attributeKey(field), Label: strings.TrimSpace(field.Label)})
	}
	origins := []string{}
	for _, origin := range form.AllowedOrigins {
		site, err := url.Parse(origin)
		if err != nil {
			return web.Fail(err)
		}
		origins = append(origins, strings.ToLower(site.Scheme+"://"+site.Host))
	}
	_, _, err = model.UpdateOrCreate[models.SignupForm](r,
		db.Values{"workspace_id": workspace.ID, "list_id": list.ID},
		db.Values{"enabled": form.Enabled, "settings": db.NewJSON(settings), "allowed_origins": db.NewJSON(origins)},
	)
	if err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Sign-up form saved.")

	return web.Back()
}

// attributeKey names the attribute a question fills, keeping the one it already had when its label changes.
func attributeKey(field models.SignupField) string {
	if field.Key != "" {
		return str.SlugWith(field.Key, "_")
	}

	return str.SlugWith(field.Label, "_")
}

// Archive is the list's public page of past campaigns.
type Archive struct{}

type SaveArchive struct {
	Enabled   bool `json:"enabled"`
	Indexable bool `json:"indexable"`
}

func (f *SaveArchive) Rules() validation.Rules { return validation.For(f) }

func (Archive) Update(r *web.Request) *web.Response {
	workspace, list, err := listFromRoute(r)
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[SaveArchive]()
	if err != nil {
		return web.Fail(err)
	}
	if form.Enabled {
		err = actions.OpenArchive(r, &workspace, &list, form.Indexable)
	} else {
		err = model.Update(r, &list, db.Values{"archive_enabled": false})
	}
	if err != nil {
		return web.Fail(err)
	}

	return web.Back()
}
