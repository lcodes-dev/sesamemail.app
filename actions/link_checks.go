package actions

import (
	"context"
	"fmt"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/queue"
	"go.laravel.com/urls"
	"uuid"

	"app/links"
	"app/models"
	"app/notifications"
	"app/services"
)

const (
	// linksStayGoodFor is how long a check counts, so launching doesn't repeat the one from the approval.
	linksStayGoodFor = 24 * time.Hour
	// recheckBefore is how long before a scheduled campaign its links are checked again: enough to fix a page.
	recheckBefore = time.Hour
	// launchBudget is how long a person waits for the check when they launch.
	launchBudget = 15 * time.Second
	jobBudget    = 45 * time.Second
)

// CheckLinks checks the links of one version of an email.
type CheckLinks struct {
	VersionID uuid.UUID `json:"version_id"`
}

func (CheckLinks) JobName() string { return "links.check" }

func (CheckLinks) JobOptions() queue.Options {
	return queue.Options{Tries: 2, Timeout: time.Minute}
}

func (j CheckLinks) Handle(ctx context.Context) error {
	version, err := model.Find[models.TemplateVersion](ctx, j.VersionID)
	if db.IsNotFound(err) {
		return nil
	} else if err != nil {
		return err
	}
	_, err = checkLinks(ctx, &version, jobBudget)

	return err
}

// StartLinkCheck checks the version's links in the background. The page shows the results as they come in.
func StartLinkCheck(ctx context.Context, version *models.TemplateVersion) error {
	if _, err := saveLinkCheck(ctx, version, db.Values{"started_at": date.Now(ctx)}); err != nil {
		return err
	}
	_, err := queue.Dispatch(ctx, CheckLinks{VersionID: version.ID})

	return err
}

func checkLinks(ctx context.Context, version *models.TemplateVersion, budget time.Duration) (models.LinkCheck, error) {
	workspace, err := model.Find[models.Workspace](ctx, version.WorkspaceID)
	if err != nil {
		return models.LinkCheck{}, err
	}
	vars, err := SampleVars(ctx, &workspace)
	if err != nil {
		return models.LinkCheck{}, err
	}
	found := []links.Link{}
	// An email that doesn't render can't be sent, and that's reported where it's written.
	if rendered, err := RenderVersion(version, vars); err == nil {
		found = links.Extract(rendered.HTML)
	}
	checking, cancel := context.WithTimeout(ctx, budget)
	defer cancel()
	results := links.Check(checking, services.From(ctx).Outbound, found)

	broken, warnings := 0, 0
	for _, result := range results {
		switch result.Verdict {
		case links.Broken:
			broken++
		case links.Warning:
			warnings++
		}
	}

	return saveLinkCheck(ctx, version, db.Values{
		"broken": broken, "warnings": warnings, "results": db.NewJSON(results), "notes": db.NewJSON(links.Notes(found)),
		"checked_at": date.Now(ctx), "started_at": nil,
	})
}

func saveLinkCheck(ctx context.Context, version *models.TemplateVersion, values db.Values) (models.LinkCheck, error) {
	check, _, err := model.FirstOrCreate[models.LinkCheck](ctx,
		db.Values{"template_version_id": version.ID},
		db.Values{"workspace_id": version.WorkspaceID, "results": db.NewJSON([]links.Result{}), "notes": db.NewJSON([]string{})})
	if err != nil {
		return check, err
	}

	return check, model.Update(ctx, &check, values)
}

// brokenLinks is why the version shouldn't be sent, or "". A check younger than maxAge is good enough.
func brokenLinks(ctx context.Context, versionID uuid.UUID, maxAge, budget time.Duration) (string, error) {
	check, err := model.Query[models.LinkCheck]().WhereEq("template_version_id", versionID).First(ctx)
	if err != nil && !db.IsNotFound(err) {
		return "", err
	}
	if check.CheckedAt == nil || date.Now(ctx).Sub(*check.CheckedAt) >= maxAge || check.Broken > 0 {
		version, err := model.Find[models.TemplateVersion](ctx, versionID)
		if err != nil {
			return "", err
		}
		if check, err = checkLinks(ctx, &version, budget); err != nil {
			return "", err
		}
	}
	if check.Broken == 0 {
		return "", nil
	}
	broken := []string{}
	for _, result := range check.Results.V {
		if result.Verdict == links.Broken {
			broken = append(broken, result.URL)
		}
	}
	if len(broken) == 1 {
		return "This link in the email doesn’t work: " + broken[0], nil
	}

	return fmt.Sprintf("%d links in the email don’t work: %s", len(broken), strings.Join(broken, ", ")), nil
}

// RecheckLinks looks at a scheduled campaign's links again while there's still time to fix them.
type RecheckLinks struct {
	CampaignID uuid.UUID `json:"campaign_id"`
}

func (RecheckLinks) JobName() string { return "campaigns.recheck_links" }

func (RecheckLinks) JobOptions() queue.Options {
	return queue.Options{Tries: 2, Timeout: time.Minute}
}

func (j RecheckLinks) Handle(ctx context.Context) error {
	campaign, err := model.Query[models.Campaign]().With("workspace").WhereEq("id", j.CampaignID).First(ctx)
	if db.IsNotFound(err) {
		return nil
	} else if err != nil {
		return err
	}
	now := date.Now(ctx)
	if campaign.Status != models.CampaignScheduled || campaign.SendsBrokenLinks || campaign.ScheduledAt == nil ||
		campaign.ScheduledAt.Sub(now) > recheckBefore+time.Minute {
		return nil
	}
	reason, err := brokenLinks(ctx, *campaign.TemplateVersionID, 0, jobBudget)
	if err != nil || reason == "" {
		return err
	}
	page, err := urls.Route(ctx, "campaigns.show", "workspace", campaign.Workspace.Slug, "campaign", campaign.ID)
	if err != nil {
		return err
	}

	return notifications.TellOwners(ctx, campaign.Workspace, notifications.Notice{
		Subject: "A link in “" + campaign.Name + "” stopped working",
		Title:   "Fix a link before your campaign goes out",
		Body: []string{
			reason,
			"“" + campaign.Name + "” is scheduled for " + campaign.ScheduledAt.UTC().Format("Jan 2, 15:04") +
				" UTC. Sesame checks once more then, and pauses it if the link still doesn’t work.",
		},
		Action: "Open the campaign",
		URL:    page,
	})
}
