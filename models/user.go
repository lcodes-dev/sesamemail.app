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
	// MarketingConsentAt is when the user agreed to product news by email; nil means they haven't, or took it back.
	MarketingConsentAt *time.Time `json:"marketing_consent_at"`
	CreatedAt          time.Time  `json:"created_at"`
	UpdatedAt          time.Time  `json:"updated_at"`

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

func (u User) AuthIdentifier() string {
	return u.ID.String()
}

func (u User) AuthPassword() string {
	return u.Password
}

func (u User) AuthRememberToken() string {
	if u.RememberToken == nil {
		return ""
	}

	return *u.RememberToken
}

func (u User) HasVerifiedEmail() bool {
	return u.EmailVerifiedAt != nil
}

func (u User) EmailForVerification() string {
	return u.Email
}

func (u User) MailAddress() mail.Address {
	return mail.Address{Name: u.Name, Email: u.Email}
}

// PasswordFingerprint changes whenever the password does, so a link that carries it works only once.
func (u *User) PasswordFingerprint() string {
	sum := sha256.Sum256([]byte(u.Password))

	return hex.EncodeToString(sum[:8])
}
