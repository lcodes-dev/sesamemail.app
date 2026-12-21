package commands

import (
	"context"
	"flag"
	"strconv"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/console"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/actions"
	"app/models"
)

// UserDelete erases one account and everything only it owns, for an erasure request or an abusive sign-up.
type UserDelete struct {
	dryRun bool
	force  bool
}

func (*UserDelete) Name() string { return "user:delete" }
func (*UserDelete) Description() string {
	return "Delete a user's account with the workspaces they alone own and all their data"
}

func (u *UserDelete) Flags(flags *flag.FlagSet) {
	flags.BoolVar(&u.dryRun, "dry-run", false, "Show what would be deleted, and delete nothing")
	flags.BoolVar(&u.force, "force", false, "Delete without asking for confirmation")
}

func (*UserDelete) Arguments() []laravel.Argument {
	return []laravel.Argument{{Name: "email", Description: "The email address the user logs in with", Required: true}}
}

func (u *UserDelete) Run(ctx context.Context, c *console.Console) error {
	email := c.Args[0]

	user, err := model.Query[models.User]().WhereEq("email", strings.ToLower(email)).First(ctx)
	if db.IsNotFound(err) {
		c.Errorf("No user logs in as %s.", email)
		return console.Exit(1)
	}
	if err != nil {
		return err
	}

	plan, err := actions.PlanAccountDeletion(ctx, user)
	if err != nil {
		return err
	}
	describe(c, &plan)

	if len(plan.Blockers) > 0 {
		for _, blocker := range plan.Blockers {
			c.Error(blocker)
		}
		return console.Exit(1)
	}
	if u.dryRun {
		c.Info("Dry run: nothing was deleted.")
		return nil
	}
	if !u.force {
		confirmed, err := c.Confirm(ctx, "Delete "+user.Email+" and everything listed above? This can't be undone.", false)
		if err != nil {
			return err
		}
		if !confirmed {
			c.Info("Nothing was deleted.")
			return console.Exit(1)
		}
	}

	failed, err := plan.Delete(ctx)
	if err != nil {
		return err
	}
	for _, file := range failed {
		c.Warnf("Couldn't delete the file %s. Delete it by hand.", file.Path)
	}

	c.Successf("Deleted %s.", user.Email)

	return nil
}

func describe(c *console.Console, plan *actions.AccountDeletion) {
	c.Linef("User: %s <%s>, signed up %s", plan.User.Name, plan.User.Email, plan.User.CreatedAt.Format("2 Jan 2006"))
	c.Line("Also deleted: their sessions, API tokens, audit entries without a workspace, and their newsletter contact.")

	if len(plan.Workspaces) == 0 {
		c.Line("Workspaces deleted: none")
	} else {
		rows := make([][]string, len(plan.Workspaces))
		for i, workspace := range plan.Workspaces {
			rows[i] = []string{
				workspace.Name,
				workspace.Slug,
				strconv.Itoa(workspace.OtherMembers),
				strconv.Itoa(workspace.Contacts),
				strconv.Itoa(workspace.Campaigns),
				strconv.Itoa(workspace.Messages),
			}
		}
		c.Line("Workspaces deleted, with all their data:")
		c.Table([]string{"Workspace", "Slug", "Other members", "Contacts", "Campaigns", "Messages"}, rows)
	}

	for _, workspace := range plan.LeftWorkspaces {
		c.Linef("Workspace kept, user removed: %s (%s)", workspace.Name, workspace.Slug)
	}

	c.Linef("Stored files deleted: %d", len(plan.Files))
}
