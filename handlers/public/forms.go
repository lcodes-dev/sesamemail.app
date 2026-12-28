package public

import (
	"crypto/rand"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"go.laravel.com/cache"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/access"
	"app/audience"
	"app/models"
	"app/services"
)

// halfway is how long answers from somebody's site wait for the bot check on the form's own page.
const halfway = 10 * time.Minute

// SignupForms are the pages where people join a list.
type SignupForms struct{}

func (SignupForms) Show(r *web.Request) *web.Response {
	form, err := formFromRoute(r)
	if err != nil {
		return failClosed(err)
	}
	query := r.URL.Query()
	var answers audience.Answers
	if with := query.Get("with"); with != "" {
		answers, _, err = cache.Get[audience.Answers](r, "signup:"+with)
		if err != nil {
			return web.Fail(err)
		}
	}

	return inertia.Render("public/SignupForm", inertia.Props{
		"form":               present(&form),
		"answers":            answers,
		"done":               query.Has("done"),
		"turnstile_site_key": siteKey(r),
	}).WithHeader("X-Robots-Tag", "noindex")
}

type publicForm struct {
	ID       string                `json:"id"`
	Settings models.SignupSettings `json:"settings"`
	// Confirms says a confirmation email follows.
	Confirms bool `json:"confirms"`
}

func present(form *models.SignupForm) publicForm {
	return publicForm{form.ID.String(), form.Settings.V, form.List.DoubleOptIn}
}

func siteKey(r *web.Request) string {
	if sesame := services.From(r).Sesame; sesame.TurnstileOn() {
		return sesame.TurnstileSiteKey
	}

	return ""
}

// Signups are sent from the form's own page and from the archive.
type Signups struct{}

type SignUp struct {
	audience.Answers
	// Website is hidden from people, so only bots fill it in.
	Website   string `json:"website"`
	Turnstile string `json:"cf-turnstile-response"`
}

func (f *SignUp) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Email, rule.Required, rule.Email, rule.Max(254)),
		rule.Field(&f.Turnstile, access.Human{}).Label("check"),
	)
}

func (Signups) Store(r *web.Request) *web.Response {
	form, err := formFromRoute(r)
	if err != nil {
		return failClosed(err)
	}
	answers, err := r.Validate[SignUp]()
	if err != nil {
		return web.Fail(err)
	}
	if answers.Website == "" {
		if _, err := audience.SignUp(r, &form, answers.Answers); err != nil {
			return web.Fail(err)
		}
	}
	inertia.Flash(r, "signed_up", answers.Email)

	return web.Back()
}

// EmbeddedSignups come from the customer's own site: a plain HTML form, or a script on one of the form's allowed sites.
type EmbeddedSignups struct{}

func (EmbeddedSignups) Store(r *web.Request) *web.Response {
	form, err := formFromRoute(r)
	if err != nil {
		return failClosed(err)
	}
	if strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		return signUpFromScript(r, &form)
	}
	answers := audience.Answers{Email: strings.ToLower(strings.TrimSpace(r.PostFormValue("email"))), Name: r.PostFormValue("name"), Fields: map[string]*string{}}
	for _, field := range form.Settings.V.Fields {
		answers.Fields[field.Key] = new(r.PostFormValue("fields[" + field.Key + "]"))
	}
	page := "/f/" + form.ID.String()
	if r.PostFormValue("website") != "" {
		return web.Redirect(page + "?done=1")
	}
	wrong, err := validation.Validate(r, &answers, rule.Field(&answers.Email, rule.Required, rule.Email, rule.Max(254)))
	if err != nil {
		return web.Fail(err)
	}
	if siteKey(r) == "" && len(wrong) == 0 {
		_, err := audience.SignUp(r, &form, answers)
		if err == nil {
			return web.Redirect(page + "?done=1")
		} else if _, invalid := errors.AsType[*web.InputError](err); !invalid {
			return web.Fail(err)
		}
	}
	// The form's own page runs the bot check, and explains what's wrong with an address.
	token := rand.Text()
	if err := cache.Put(r, "signup:"+token, answers, halfway); err != nil {
		return web.Fail(err)
	}

	return web.Redirect(page + "?with=" + token)
}

// Options answers a browser asking whether a site's script may post.
func (EmbeddedSignups) Options(r *web.Request) *web.Response {
	form, err := formFromRoute(r)
	if err != nil {
		return failClosed(err)
	}

	return allowing(r, &form, web.NoContent())
}

func signUpFromScript(r *web.Request, form *models.SignupForm) *web.Response {
	if !slices.Contains(form.AllowedOrigins.V, r.Header.Get("Origin")) {
		return web.JSON(map[string]string{"message": "Add this site to the form's allowed sites in Sesame first."}).WithStatus(http.StatusForbidden)
	}
	var answers struct {
		audience.Answers
		Website string `json:"website"`
	}
	err := r.ValidateInto(&answers, rule.Field(&answers.Email, rule.Required, rule.Email, rule.Max(254)))
	status := models.MemberPending
	if err == nil && answers.Website == "" {
		status, err = audience.SignUp(r, form, answers.Answers)
	}
	if invalid, ok := errors.AsType[*web.InputError](err); ok {
		return allowing(r, form, web.JSON(map[string]string{"message": invalid.Fields[0].Messages[0]}).WithStatus(http.StatusUnprocessableEntity))
	} else if err != nil {
		return web.Fail(err)
	}

	return allowing(r, form, web.JSON(map[string]any{"status": status, "message": form.Settings.V.Success}))
}

func allowing(r *web.Request, form *models.SignupForm, response *web.Response) *web.Response {
	response = response.WithHeader("Vary", "Origin")
	if origin := r.Header.Get("Origin"); slices.Contains(form.AllowedOrigins.V, origin) {
		response = response.WithHeader("Access-Control-Allow-Origin", origin).
			WithHeader("Access-Control-Allow-Methods", "POST").
			WithHeader("Access-Control-Allow-Headers", "Content-Type")
	}

	return response
}

func formFromRoute(r *web.Request) (models.SignupForm, error) {
	form, err := model.Query[models.SignupForm]().With("workspace", "list").FromRoute(r, "signup_form")
	if err != nil {
		return form, err
	}
	open, err := audience.FormOpen(r, &form)
	if err == nil && !open {
		err = audience.ErrClosed
	}

	return form, err
}

func failClosed(err error) *web.Response {
	if errors.Is(err, audience.ErrClosed) {
		return web.Abort(http.StatusNotFound)
	}

	return web.Fail(err)
}
