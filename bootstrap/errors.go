package bootstrap

import (
	"errors"
	"strings"

	"go.laravel.com/web"

	"app/actions"
)

// renderError answers the API's refusals in one shape: {"error": {"code", "message", "details"}}.
func renderError(r *web.Request, err error) *web.Response {
	if refused, ok := errors.AsType[*actions.SendError](err); ok {
		return apiError(refused.Status, refused.Code, refused.Message, refused.Details)
	}
	if invalid, ok := errors.AsType[*web.InputError](err); ok && strings.HasPrefix(r.URL.Path, "/v1/") {
		return apiError(web.StatusOf(err), "validation", invalid.Error(), invalid.Fields)
	}

	return nil
}

func apiError(status int, code, message string, details any) *web.Response {
	return web.JSON(map[string]any{
		"error": map[string]any{"code": code, "message": message, "details": details},
	}).WithStatus(status)
}
