package actions

import (
	"context"
	"time"

	"go.laravel.com/urls"

	"app/models"
)

// PasswordResetLink carries a fingerprint of the password hash, so it stops working once used.
func PasswordResetLink(ctx context.Context, user *models.User) (string, error) {
	return urls.TemporarySignedRoute(ctx, "password-resets.edit", time.Hour, "user", user.ID, "v", user.PasswordFingerprint())
}
