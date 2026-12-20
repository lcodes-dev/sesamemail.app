package models

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"go.laravel.com/auth"
	"go.laravel.com/mail"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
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
	PlatformOwner PlatformRole = "owner"
)

func CurrentUser(ctx context.Context) *User {
	return auth.User[User](ctx)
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

// MailAddress leaves the name out until the address is verified: anyone can type anything as their name, and spammers
// sign up with an ad as the name and a victim's address so that our own emails carry the ad to them.
func (u User) MailAddress() mail.Address {
	if !u.HasVerifiedEmail() {
		return mail.Address{Email: u.Email}
	}

	return mail.Address{Name: u.Name, Email: u.Email}
}

// webAddress spots a link or a domain such as "myxa.cc/", which no one's name contains.
var webAddress = regexp.MustCompile(`(?i)://|www\.|@|[\p{L}\p{N}-]{2,}\.\p{L}{2,}`)

// PersonName is the rule for the name a person gives themselves: short, on one line, with no links.
var PersonName = rule.Func(func(_ context.Context, field validation.Field) error {
	name := field.String()
	if utf8.RuneCountInString(name) > 80 {
		return field.Fail("Your name can't be longer than 80 characters.")
	}
	if webAddress.MatchString(name) {
		return field.Fail("Your name can't contain links or web addresses.")
	}
	if strings.IndexFunc(name, func(r rune) bool { return unicode.IsControl(r) || unicode.Is(unicode.Cf, r) }) >= 0 {
		return field.Fail("Your name can't contain hidden characters.")
	}

	return nil
})

// PasswordFingerprint changes whenever the password does, so a link that carries it works only once.
func (u *User) PasswordFingerprint() string {
	sum := sha256.Sum256([]byte(u.Password))

	return hex.EncodeToString(sum[:8])
}
