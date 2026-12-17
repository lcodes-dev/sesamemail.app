package commands

import (
	"context"

	"go.laravel.com/console"

	"app/actions"
)

// SetupLink prints the link that opens the first-run setup page, which needs its code.
type SetupLink struct{}

func (*SetupLink) Name() string { return "setup:link" }
func (*SetupLink) Description() string {
	return "Print the link to the first-run setup page, where you create the owner account"
}

func (*SetupLink) Run(ctx context.Context, c *console.Console) error {
	link, err := actions.SetupLink(ctx)
	if err != nil {
		return err
	}
	if link == "" {
		c.Info("Setup is done. To get into an account, run `user:reset-link <email>`.")
		return nil
	}

	c.Line(link)

	return nil
}
