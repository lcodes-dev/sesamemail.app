package commands

import (
	"context"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/console"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/handlers/signedpasswordresets"
	"app/models"
)

// UserResetLink prints a password reset link, for installs where email doesn't work yet.
type UserResetLink struct{}

func (*UserResetLink) Name() string { return "user:reset-link" }
func (*UserResetLink) Description() string {
	return "Print a one-hour password reset link, for installs where email doesn't work yet"
}

func (*UserResetLink) Arguments() []laravel.Argument {
	return []laravel.Argument{{Name: "email", Description: "The email address the user logs in with", Required: true}}
}

func (*UserResetLink) Run(ctx context.Context, c *console.Console) error {
	email := c.Args[0]

	user, err := model.Query[models.User]().WhereEq("email", strings.ToLower(email)).First(ctx)
	if db.IsNotFound(err) {
		c.Errorf("No user logs in as %s.", email)
		return console.Exit(1)
	}
	if err != nil {
		return err
	}

	link, err := signedpasswordresets.Link(ctx, &user)
	if err != nil {
		return err
	}

	c.Line(link)

	return nil
}
