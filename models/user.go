package models

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/mail"
	"uuid"
)

type User struct {
	ID              uuid.UUID     `json:"id"`
	Name            string        `json:"name"`
	Email           string        `json:"email"`
	EmailVerifiedAt *time.Time    `json:"email_verified_at"`
	Password        string        `json:"-"`
	RememberToken   *string       `json:"-"`
	PlatformRole    *PlatformRole `json:"platform_role"`
	LastSeenAt      *time.Time    `json:"last_seen_at"`
	CreatedAt       time.Time     `json:"created_at"`
	UpdatedAt       time.Time     `json:"updated_at"`

	PersonalAccessTokens []PersonalAccessToken `json:"personal_access_tokens,omitzero" model:"has_many"`
}

type PlatformRole string

const (
	PlatformOwner   PlatformRole = "owner"
	PlatformSupport PlatformRole = "support"
)

func CurrentUser(ctx context.Context) *User {
	return auth.User[User](ctx)
}

// HandleTenants lets platform staff look at and handle tenants day to day.
func HandleTenants() auth.Ability[User] {
	return func(_ context.Context, user *User) error {
		if user.PlatformRole == nil {
			return auth.DenyAsNotFound()
		}

		return nil
	}
}

// OperatePlatform is for platform owners only: they change how the platform itself runs.
func OperatePlatform() auth.Ability[User] {
	return func(_ context.Context, user *User) error {
		switch {
		case user.PlatformRole == nil:
			return auth.DenyAsNotFound()
		case *user.PlatformRole != PlatformOwner:
			return auth.Deny("Only platform owners can do that.")
		}

		return nil
	}
}

func (u User) MailAddress() mail.Address {
	return mail.Address{Name: u.Name, Email: u.Email}
}

// PasswordFingerprint changes whenever the password does, so a link that carries it works only once.
func (u *User) PasswordFingerprint() string {
	sum := sha256.Sum256([]byte(u.Password))

	return hex.EncodeToString(sum[:8])
}
