package access

import (
	"cmp"
	"encoding/json"
	"log/slog"
	"net/http"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/web"

	"app/models"
)

// RecordAPIUsage counts each API request against its key and keeps failed requests for the Developers page.
type RecordAPIUsage struct{}

func (RecordAPIUsage) Handle(r *web.Request, next web.Next) *web.Response {
	key := apiKeyOf(r)
	start := time.Now()
	res := next(r)
	if key == nil || res == nil {
		return res
	}
	durationMs := int(time.Since(start).Milliseconds())

	var code, message string
	if res.Status >= http.StatusBadRequest {
		code, message = apiErrorOf(res.Body)
	}
	if err := models.RecordApiKeyUsage(r, key.WorkspaceID, key.ID, r.Method, r.URL.Path, res.Status, durationMs, code, message); err != nil {
		slog.WarnContext(r, "Could not record API key usage.", "error", err)
	}

	return res
}

func apiKeyOf(r *web.Request) *models.ApiKey {
	if key, ok := r.Context().Value(mailgunKey{}).(models.ApiKey); ok {
		return &key
	}

	return auth.User[models.ApiKey](r)
}

func apiErrorOf(body []byte) (code, message string) {
	var payload struct {
		Code    string `json:"code"`
		Message string `json:"message"`
		Error   *struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if len(body) == 0 || json.Unmarshal(body, &payload) != nil {
		return "", ""
	}
	if payload.Error != nil {
		code, message = payload.Error.Code, payload.Error.Message
	}

	return cmp.Or(code, payload.Code), cmp.Or(message, payload.Message)
}
