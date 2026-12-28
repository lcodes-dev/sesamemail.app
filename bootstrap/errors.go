package bootstrap

import (
	"errors"
	"net/http"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/middleware"
	"go.laravel.com/web"

	"app/actions"
)

// renderError answers the API's refusals in one shape: {"error": {"code", "message", "details"}}.
func renderError(r *web.Request, err error) *web.Response {
	if errors.Is(err, middleware.ErrCSRFTokenMismatch) && r.Header.Get("X-Inertia") != "" {
		inertia.Flash(r, "toast", "The page expired. Please try again.")
		return web.Back().WithStatus(http.StatusSeeOther)
	}
	if strings.HasPrefix(r.URL.Path, "/v3/") {
		return mailgunError(err)
	}
	if refused, ok := errors.AsType[*actions.SendError](err); ok {
		return apiError(refused.Status, refused.Code, refused.Message, refused.Details)
	}
	if invalid, ok := errors.AsType[*web.InputError](err); ok && strings.HasPrefix(r.URL.Path, "/v1/") {
		return apiError(web.StatusOf(err), "validation", invalid.Error(), invalid.Fields)
	}
	if db.IsNotFound(err) && strings.HasPrefix(r.URL.Path, "/v1/") {
		return apiError(http.StatusNotFound, "not_found", "Nothing matches this path in your workspace.", map[string]any{})
	}

	return nil
}

// mailgunError answers as Mailgun does. Apps show the message to whoever runs them, so it says what to do.
func mailgunError(err error) *web.Response {
	status, message := web.StatusOf(err), "Sesame couldn't do this. Try again in a minute."
	if refused, ok := errors.AsType[*actions.SendError](err); ok {
		message = refused.Message
	} else if db.IsNotFound(err) {
		message = "Sesame has nothing at this address."
	} else if status < http.StatusInternalServerError {
		message = err.Error()
	}
	if status == http.StatusUnprocessableEntity {
		status = http.StatusBadRequest
	}

	return web.JSON(map[string]string{"message": message}).WithStatus(status)
}

func apiError(status int, code, message string, details any) *web.Response {
	return web.JSON(map[string]any{
		"error": map[string]any{"code": code, "message": message, "details": details},
	}).WithStatus(status)
}
