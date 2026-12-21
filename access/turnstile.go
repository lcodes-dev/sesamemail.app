package access

import (
	"context"
	"log/slog"
	"net/url"

	"go.laravel.com/httpclient"
	"go.laravel.com/validation"

	"app/services"
)

const turnstileVerifyURL = "https://challenges.cloudflare.com/turnstile/v0/siteverify"

// Human passes a form only when Cloudflare Turnstile vouches for the token its widget put in it, which keeps bots
// from signing up. It passes everything unless both Turnstile keys are set, as on a self-hosted install. The
// visitor's IP isn't sent: Cloudflare's check doesn't need it.
type Human struct{}

// Implicit makes the rule check a form that left the token out, which is what a bot sends.
func (Human) Implicit() bool { return true }

func (Human) Validate(ctx context.Context, field validation.Field) error {
	sesame := services.From(ctx).Sesame
	if !sesame.TurnstileOn() {
		return nil
	}
	secret := sesame.TurnstileSecretKey
	token := field.String()
	if token == "" {
		return field.Fail("Confirm you're human, then try again.")
	}

	verdict, err := httpclient.Form(url.Values{"secret": {secret}, "response": {token}}).
		PostJSON[struct {
		Success    bool     `json:"success"`
		ErrorCodes []string `json:"error-codes"`
	}](ctx, turnstileVerifyURL)
	if err != nil {
		slog.WarnContext(ctx, "couldn't reach Cloudflare Turnstile", "error", err)
		return field.Fail("We couldn't confirm you're human. Try again in a moment.")
	}
	if !verdict.Success {
		return field.Fail("We couldn't confirm you're human. Try again.")
	}

	return nil
}
