// Package postmaster reads what Gmail thinks of a workspace's domains from Google Postmaster Tools.
package postmaster

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"time"

	"go.laravel.com/crypt"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/httpclient"
	"go.laravel.com/model"
	"go.laravel.com/urls"
	"uuid"

	"app/models"
	"app/notifications"
	"app/services"
)

const (
	authURL   = "https://accounts.google.com/o/oauth2/v2/auth"
	revokeURL = "https://oauth2.googleapis.com/revoke"
	tokenURL  = "https://oauth2.googleapis.com/token"
	apiURL    = "https://gmailpostmastertools.googleapis.com/v2/domains/"
	// readOnly can't list or change domains: a domain the account doesn't have answers with an error instead.
	readOnly = "https://www.googleapis.com/auth/postmaster.traffic.readonly"
	// daysBack re-reads a week, since Google fills in days late.
	daysBack = 7
	// tooMuchSpam is close enough to Google's 0.1% to warn before it hurts.
	tooMuchSpam = 0.0008
	alertEvery  = 7 * 24 * time.Hour
)

// ErrRevoked means Google no longer accepts the connection, usually because its owner removed it.
var ErrRevoked = errors.New("Google no longer accepts this connection. Connect it again")

// AuthURL is where a person lets Sesame read their Postmaster Tools.
func AuthURL(ctx context.Context, state string) (string, error) {
	callback, err := urls.Route(ctx, "postmaster.callback")
	if err != nil {
		return "", err
	}

	return authURL + "?" + url.Values{
		"client_id": {services.From(ctx).Sesame.GoogleClientID}, "redirect_uri": {callback}, "response_type": {"code"}, "scope": {readOnly},
		"access_type": {"offline"}, "prompt": {"consent"}, "state": {state},
	}.Encode(), nil
}

type tokens struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
}

func tokensFor(ctx context.Context, grant url.Values) (tokens, error) {
	google := services.From(ctx).Sesame
	grant.Set("client_id", google.GoogleClientID)
	grant.Set("client_secret", google.GoogleClientSecret)
	response, err := httpclient.Form(grant).Post(ctx, tokenURL)
	if err != nil {
		return tokens{}, err
	}
	if response.Status == http.StatusBadRequest || response.Status == http.StatusUnauthorized {
		return tokens{}, ErrRevoked
	}
	if response.Status != http.StatusOK {
		return tokens{}, fmt.Errorf("Google answered %d to a token request", response.Status)
	}

	return response.JSON[tokens]()
}

// Connect keeps the access the person just gave and reads their domains.
func Connect(ctx context.Context, workspace *models.Workspace, user *models.User, code string) error {
	callback, err := urls.Route(ctx, "postmaster.callback")
	if err != nil {
		return err
	}
	granted, err := tokensFor(ctx, url.Values{"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {callback}})
	if err != nil {
		return err
	}
	connection := models.PostmasterConnection{WorkspaceID: workspace.ID, ConnectedBy: &user.ID, RefreshToken: crypt.Encrypted[string]{Value: granted.RefreshToken}}
	err = db.Transaction(ctx, func(ctx context.Context) error {
		if _, err := model.Query[models.PostmasterConnection]().WhereEq("workspace_id", workspace.ID).Delete(ctx); err != nil {
			return err
		}

		return model.Create(ctx, &connection)
	})
	if err != nil {
		return err
	}
	connection.Workspace = workspace

	return Pull(ctx, &connection)
}

// Disconnect gives the access back to Google and forgets what Sesame read with it.
func Disconnect(ctx context.Context, workspace *models.Workspace) error {
	connection, err := model.Query[models.PostmasterConnection]().WhereEq("workspace_id", workspace.ID).First(ctx)
	if db.IsNotFound(err) {
		return nil
	} else if err != nil {
		return err
	}
	if _, err := httpclient.Form(url.Values{"token": {connection.RefreshToken.Value}}).Post(ctx, revokeURL); err != nil {
		slog.WarnContext(ctx, "couldn't tell Google the connection ended", "workspace", workspace.ID, "error", err)
	}

	return db.Transaction(ctx, func(ctx context.Context) error {
		for _, table := range []string{"postmaster_days", "postmaster_domains", "postmaster_connections"} {
			if _, err := db.Table(table).WhereEq("workspace_id", workspace.ID).Delete(ctx); err != nil {
				return err
			}
		}

		return nil
	})
}

// PullAll reads yesterday's numbers for every connected workspace, once a day.
func PullAll(ctx context.Context) error {
	connections, err := model.Query[models.PostmasterConnection]().With("workspace").Get(ctx)
	if err != nil {
		return err
	}
	for i := range connections {
		if err := Pull(ctx, &connections[i]); err != nil {
			slog.WarnContext(ctx, "couldn't read Google Postmaster", "workspace", connections[i].WorkspaceID, "error", err)
		}
	}

	return nil
}

// Pull reads the workspace's domains. A connection Google no longer accepts keeps saying so until it's made again.
func Pull(ctx context.Context, connection *models.PostmasterConnection) error {
	access, err := tokensFor(ctx, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {connection.RefreshToken.Value}})
	if errors.Is(err, ErrRevoked) {
		return model.Update(ctx, connection, db.Values{"last_error": ErrRevoked.Error() + "."})
	} else if err != nil {
		return err
	}
	domains, err := model.Query[models.Identity]().
		WhereEq("workspace_id", connection.WorkspaceID).WhereEq("kind", models.DomainIdentity).WhereEq("receiving", false).
		Distinct().Pluck[string](ctx, "name")
	if err != nil {
		return err
	}
	for _, domain := range domains {
		if err := pullDomain(ctx, connection, access.AccessToken, domain); err != nil {
			return err
		}
	}

	return model.Update(ctx, connection, db.Values{"last_error": nil, "pulled_at": date.Now(ctx)})
}

type civil struct {
	Year  int `json:"year"`
	Month int `json:"month"`
	Day   int `json:"day"`
}

func civilOf(day date.Date) civil { return civil{day.Year, int(day.Month), day.Day} }

type compliance struct {
	ComplianceData struct {
		Verdict struct {
			State struct {
				Status string `json:"status"`
			} `json:"state"`
			Reason string `json:"reason"`
		} `json:"deliverabilityStatusVerdict"`
	} `json:"complianceData"`
}

type stats struct {
	DomainStats []struct {
		Metric string `json:"metric"`
		Date   civil  `json:"date"`
		Value  struct {
			Double *float64 `json:"doubleValue"`
			Float  *float64 `json:"floatValue"`
		} `json:"value"`
	} `json:"domainStats"`
}

func pullDomain(ctx context.Context, connection *models.PostmasterConnection, token, domain string) error {
	known, _, err := model.FirstOrCreate[models.PostmasterDomain](ctx, db.Values{"workspace_id": connection.WorkspaceID, "domain": domain}, nil)
	if err != nil {
		return err
	}
	client := httpclient.Token(token).AcceptJSON()
	response, err := client.Get(ctx, apiURL+domain+"/complianceStatus")
	if err != nil {
		return err
	}
	if response.Status == http.StatusForbidden || response.Status == http.StatusNotFound {
		return model.Update(ctx, &known, db.Values{"found": false, "verdict": nil, "reason": nil})
	}
	if response.Status != http.StatusOK {
		return fmt.Errorf("Google answered %d for %s", response.Status, domain)
	}
	status, err := response.JSON[compliance]()
	if err != nil {
		return err
	}
	verdict := status.ComplianceData.Verdict
	err = model.Update(ctx, &known, db.Values{
		"found": true, "verdict": models.OptionalString(verdict.State.Status), "reason": models.OptionalString(verdict.Reason),
	})
	if err != nil {
		return err
	}

	today := models.Today(ctx)
	metric := func(name string) map[string]any {
		return map[string]any{"name": name, "baseMetric": map[string]any{"standardMetric": name}}
	}
	response, err = client.JSON(map[string]any{
		"metricDefinitions": []any{metric("SPAM_RATE"), metric("DELIVERY_ERROR_RATE")},
		"timeQuery":         map[string]any{"dateRanges": map[string]any{"dateRanges": []any{map[string]any{"start": civilOf(today.AddDays(-daysBack)), "end": civilOf(today)}}}},
		"pageSize":          200,
	}).Post(ctx, apiURL+domain+"/domainStats:query")
	if err != nil {
		return err
	}
	if response.Status != http.StatusOK {
		// A domain with little mail has no numbers yet.
		return nil
	}
	answer, err := response.JSON[stats]()
	if err != nil {
		return err
	}
	worst := 0.0
	for _, stat := range answer.DomainStats {
		value := stat.Value.Double
		if value == nil {
			value = stat.Value.Float
		}
		column := map[string]string{"SPAM_RATE": "spam_rate", "DELIVERY_ERROR_RATE": "error_rate"}[stat.Metric]
		if value == nil || column == "" {
			continue
		}
		if column == "spam_rate" {
			worst = max(worst, *value)
		}
		day := date.Date{Year: stat.Date.Year, Month: time.Month(stat.Date.Month), Day: stat.Date.Day}
		_, err := db.Exec(ctx, `
			insert into postmaster_days (workspace_id, domain, day, `+column+`) values (?, ?, ?, ?)
			on conflict (workspace_id, domain, day) do update set `+column+` = excluded.`+column,
			connection.WorkspaceID, domain, day, *value)
		if err != nil {
			return err
		}
	}

	return warn(ctx, connection.Workspace, &known, worst)
}

func warn(ctx context.Context, workspace *models.Workspace, domain *models.PostmasterDomain, spamRate float64) error {
	now := date.Now(ctx)
	if spamRate < tooMuchSpam || domain.AlertedAt != nil && domain.AlertedAt.After(now.Add(-alertEvery)) {
		return nil
	}
	if err := model.Update(ctx, domain, db.Values{"alerted_at": now}); err != nil {
		return err
	}
	page, err := urls.Route(ctx, "deliverability.show", "workspace", workspace.Slug)
	if err != nil {
		return err
	}

	return notifications.TellOwners(ctx, workspace, notifications.Notice{
		Subject: "Gmail users mark mail from " + domain.Domain + " as spam",
		Title:   "Spam complaints at Gmail",
		Body: []string{
			fmt.Sprintf("On its worst day this week, %.2f%% of the people at Gmail who got mail from %s marked it as spam.", spamRate*100, domain.Domain),
			"Gmail wants this under 0.1%, and stops helping senders above 0.3%. Sending only to people who opened lately brings it down.",
		},
		Action: "Open deliverability", URL: page,
	})
}

// StatusOf is the workspace's connection and what Google said about its domains, or nil when it isn't connected.
func StatusOf(ctx context.Context, workspaceID uuid.UUID) (*Status, error) {
	connection, err := model.Query[models.PostmasterConnection]().WhereEq("workspace_id", workspaceID).First(ctx)
	if db.IsNotFound(err) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	status := &Status{Connection: connection}
	if status.Domains, err = model.Query[models.PostmasterDomain]().WhereEq("workspace_id", workspaceID).OrderBy("domain").Get(ctx); err != nil {
		return nil, err
	}
	status.Days, err = db.Table("postmaster_days").Select("domain", "day", "spam_rate", "error_rate").
		WhereEq("workspace_id", workspaceID).Where("day", ">=", models.Today(ctx).AddDays(-30)).OrderBy("day").Get[models.PostmasterDay](ctx)

	return status, err
}

type Status struct {
	Connection models.PostmasterConnection `json:"connection"`
	Domains    []models.PostmasterDomain   `json:"domains"`
	Days       []models.PostmasterDay      `json:"days"`
}
