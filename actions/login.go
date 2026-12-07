package actions

import (
	"errors"
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/rate"
	"go.laravel.com/web"
)

// AttemptLogin logs the user in, allowing five failed tries a minute for each account and address.
func AttemptLogin(r *web.Request, email, password string, remember bool) error {
	limit := rate.PerMinute(5)
	key := "login:" + strings.ToLower(email) + "|" + r.IP()

	if _, err := rate.Check(r, key, limit); err != nil {
		return err
	}

	if err := auth.Attempt(r, email, password, remember); err != nil {
		if _, invalid := errors.AsType[*web.InputError](err); invalid {
			if err := rate.Hit(r, key, limit); err != nil {
				return err
			}
		}

		return err
	}

	return rate.Clear(r, key)
}
