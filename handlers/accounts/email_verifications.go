package accounts

import (
	"context"
	"errors"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/mail"
	"go.laravel.com/urls"
	"go.laravel.com/web"

	"app/audience"
	"app/mails"
	"app/models"
)

// EmailVerifications asks a new account to confirm its email.
type EmailVerifications struct{}

func (EmailVerifications) Create(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if user.EmailVerifiedAt != nil {
		return auth.RedirectIntendedRoute("overview")
	}

	return inertia.Render("auth/VerifyEmail", inertia.Props{"email": user.Email})
}

func (EmailVerifications) Store(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if user.EmailVerifiedAt != nil {
		return auth.RedirectIntendedRoute("overview")
	}

	if err := sendVerification(r, user); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "We've sent you a new link.")

	return web.Back()
}

func (EmailVerifications) Show(r *web.Request) *web.Response {
	user, err := auth.VerifyEmail[models.User](r)
	switch {
	case errors.Is(err, urls.ErrExpired), errors.Is(err, urls.ErrInvalidSignature),
		errors.Is(err, auth.ErrInvalidVerificationLink):
		inertia.Flash(r, "toast", "That link has expired. We can send you a new one.")
		return web.RedirectRoute("verification.notice")
	case err != nil:
		return web.Fail(err)
	}
	if user.MarketingConsentAt != nil {
		if err := audience.FollowConsent(r, user, newsConsent(r, models.ConsentForm, "sign_up")); err != nil {
			return web.Fail(err)
		}
	}

	return afterVerification(r, user)
}

func afterVerification(r *web.Request, user *models.User) *web.Response {
	workspace, err := models.WorkspacesOf(user).First(r)
	if db.IsNotFound(err) {
		return auth.RedirectIntendedRoute("overview")
	}
	if err != nil {
		return web.Fail(err)
	}

	connection, err := models.ConnectionOf(r, &workspace)
	if err != nil {
		return web.Fail(err)
	}
	if connection != nil {
		return auth.RedirectIntendedRoute("overview")
	}
	canManage, err := auth.Can(r, models.ManageAwsConnection(&workspace))
	if err != nil {
		return web.Fail(err)
	}
	if canManage {
		return auth.RedirectIntendedRoute("aws-connections.create", "workspace", &workspace)
	}

	return auth.RedirectIntendedRoute("overview")
}

// sendVerification emails the user a link that confirms their address.
func sendVerification(r *web.Request, user *models.User) error {
	return auth.SendVerificationLinkWith(r, user, func(ctx context.Context, user *models.User, link string) error {
		return mail.To(user).Queue(ctx, mails.VerifyEmail{Name: user.Name, URL: link})
	})
}
