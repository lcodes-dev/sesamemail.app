package commands

import (
	"context"
	"fmt"
	"strings"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/console"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/actions"
	"app/models"
)

// Doctor checks a self-hosted install from end to end and says what to fix. It changes nothing.
type Doctor struct {
	// Mail is the `sesame` mailer, set when the application is built.
	Mail *actions.SystemMail
}

func (*Doctor) Name() string { return "doctor" }
func (*Doctor) Description() string {
	return "Check this install: URL, database, setup, AWS, webhooks and Sesame's own mail"
}

type finding struct {
	ok, warn bool
	text     string
}

func (d *Doctor) Run(ctx context.Context, c *console.Console) error {
	cfg := config.From(ctx)
	var findings []finding
	pass := func(format string, args ...any) {
		findings = append(findings, finding{ok: true, text: fmt.Sprintf(format, args...)})
	}
	warn := func(format string, args ...any) {
		findings = append(findings, finding{warn: true, text: fmt.Sprintf(format, args...)})
	}
	fail := func(format string, args ...any) {
		findings = append(findings, finding{text: fmt.Sprintf(format, args...)})
	}
	finish := func() error {
		report(c, findings)
		for _, f := range findings {
			if !f.ok && !f.warn {
				return console.Exit(1)
			}
		}

		return nil
	}

	if strings.HasPrefix(cfg.App.URL, "https://") {
		pass("APP_URL is %s", cfg.App.URL)
	} else {
		fail("APP_URL is %s: AWS only sends events to an https address, so set APP_URL to your https domain", cfg.App.URL)
	}

	done, err := model.Query[models.User]().Exists(ctx)
	if err != nil {
		fail("The database isn't ready: %v. Check DATABASE_URL, then run `start` to migrate", err)
		return finish()
	}
	pass("The database is reachable and migrated")

	if !done {
		link, err := actions.SetupLink(ctx)
		if err != nil {
			return err
		}
		warn("Nobody has set Sesame up yet. Open %s", link)
		return finish()
	}
	pass("Setup is done")

	if account, err := actions.ServerAwsAccount(ctx); err != nil {
		warn("Couldn't check this server's own AWS credentials: %v", err)
	} else if account != "" {
		pass("This server has AWS credentials for account %s", account)
	}

	workspace, err := models.PlatformWorkspace(ctx)
	if err != nil {
		return err
	}
	if workspace == nil {
		warn("No workspace has a platform owner in it, so Sesame has nowhere to send its own mail from")
		return finish()
	}
	if err := checkAws(ctx, workspace, pass, warn, fail); err != nil {
		return err
	}
	if err := d.checkMail(ctx, cfg, pass, warn); err != nil {
		return err
	}

	return finish()
}

type say func(format string, args ...any)

func checkAws(ctx context.Context, workspace *models.Workspace, pass, warn, fail say) error {
	connection, err := models.ConnectionOf(ctx, workspace)
	if err != nil {
		return err
	}
	switch {
	case connection == nil:
		fail("%s has no AWS account connected: open Settings → AWS in Sesame", workspace.Name)
		return nil
	case connection.Status == models.ConnectionReady:
		pass("%s is connected to AWS", workspace.Name)
	case connection.Status == models.ConnectionFailed:
		fail("%s's AWS connection failed: open Settings → AWS in Sesame to see why", workspace.Name)
	default:
		warn("%s's AWS connection is still being set up", workspace.Name)
	}

	regions, err := connection.SortedRegions(ctx)
	if err != nil {
		return err
	}
	for _, region := range regions {
		switch {
		case region.WiringStatus == models.WiringFailed:
			fail("%s: Sesame couldn't set up SES here; open Settings → AWS to retry", region.Region)
		case region.WiringStatus != models.WiringReady:
			warn("%s: still being set up", region.Region)
		case region.Status == models.RegionSandbox:
			warn("%s: in the SES sandbox, so it only sends to verified addresses, 200 a day. Request production access in Settings → AWS", region.Region)
		case region.Status == models.RegionProduction:
			pass("%s: sending in production, %d a day", region.Region, region.Max24h)
		default:
			warn("%s: %s", region.Region, region.Status)
		}
	}

	last, err := model.Query[models.EmailEvent]().WhereEq("workspace_id", workspace.ID).Latest("received_at").First(ctx)
	switch {
	case db.IsNotFound(err):
		warn("AWS hasn't reported any delivery yet. Send a test email; if nothing shows up, check that AWS can reach APP_URL")
	case err != nil:
		return err
	default:
		pass("AWS last reported a delivery %s ago", date.Now(ctx).Sub(last.ReceivedAt).Round(time.Second))
	}

	return nil
}

func (d *Doctor) checkMail(ctx context.Context, cfg *config.Config, pass, warn say) error {
	if cfg.Mail.Mailer != "sesame" || d.Mail == nil {
		pass("Sesame's own mail goes through MAIL_MAILER=%s", cfg.Mail.Mailer)
		return nil
	}
	sender, err := d.Mail.Sender(ctx)
	if err != nil {
		return err
	}
	if sender == "" {
		warn("Sesame can't send its own mail (invitations, password resets) until you verify a domain in your workspace")
		return nil
	}
	pass("Sesame sends its own mail as %s", sender)

	return nil
}

func report(c *console.Console, findings []finding) {
	for _, f := range findings {
		switch {
		case f.ok:
			c.Line(c.Paint(console.Success, "✓") + " " + f.text)
		case f.warn:
			c.Line(c.Paint(console.Warning, "!") + " " + f.text)
		default:
			c.Line(c.Paint(console.Error, "✗") + " " + f.text)
		}
	}
}
