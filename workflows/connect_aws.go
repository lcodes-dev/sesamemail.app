package workflows

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/workflow"
	"uuid"

	"app/aws"
	"app/models"
	"app/services"
)

var (
	errAccountTaken   = errors.New("this AWS account is already connected to Sesame")
	errAccountChanged = errors.New("this connection has domains in another AWS account; delete them before switching accounts")
	errRootKeys       = errors.New("use an IAM user's keys, not the root account's")
)

// ConnectAws checks a connection's credentials, reads the SES account in each region, then wires the regions.
type ConnectAws struct {
	ConnectionID      uuid.UUID `json:"connection_id"`
	CredentialVersion int32     `json:"credential_version"`
	Regions           []string  `json:"regions"`
	// Discover reads every region and keeps only those the account already uses, rather than the ones given.
	Discover bool `json:"discover"`
}

func (ConnectAws) WorkflowName() string { return "aws.connect" }

func (c ConnectAws) Key() string {
	return fmt.Sprintf("aws.connect.%s.v%d", c.ConnectionID, c.CredentialVersion)
}

func (c ConnectAws) Handle(run *workflow.Run) error {
	if err := run.Do("verify identity", c.verifyIdentity); err != nil {
		return err
	}
	for _, region := range c.Regions {
		if err := run.Do("read account "+region, c.readAccount(region), workflow.Tries(aws.ThrottledStepTries)); err != nil {
			return err
		}
	}

	kept := c.Regions
	if c.Discover {
		var err error
		if kept, err = run.Step("keep regions in use", c.keepRegionsInUse); err != nil {
			return err
		}
	}
	regions, err := run.Step("mark ready", c.markReady(kept))
	if err != nil {
		return err
	}
	// Wired regions keep sending while the connection is tested again; only new and failed ones are wired.
	for _, id := range regions.Unwired {
		wire := WireRegion{ConnectionRegionID: id, CredentialVersion: c.CredentialVersion}
		if err := run.Do("wire "+id.String(), func(ctx context.Context) error { return startOnce(ctx, wire) }); err != nil {
			return err
		}
	}

	return run.Do("watch reviews", func(ctx context.Context) error {
		return watchReviews(ctx, regions.All, c.CredentialVersion)
	})
}

func (c ConnectAws) Failed(ctx context.Context, err error) error {
	connection, findErr := model.Find[models.AwsConnection](ctx, c.ConnectionID)
	if findErr != nil || connection.CredentialVersion != c.CredentialVersion {
		return ignoreNotFound(findErr)
	}

	return model.Update(ctx, &connection, db.Values{"status": models.ConnectionFailed, "last_error": failureMessage(err)})
}

func (c ConnectAws) verifyIdentity(ctx context.Context) error {
	connection, driver, err := c.load(ctx)
	if err != nil {
		return err
	}
	target := connection.Target("")
	if len(c.Regions) > 0 {
		target = connection.Target(c.Regions[0])
	}

	caller, err := models.Track(ctx, connection.Subject(), "sts:GetCallerIdentity",
		func() (aws.CallerIdentity, error) {
			caller, err := driver.CallerIdentity(ctx, target)
			if err != nil {
				return caller, err
			}
			if connection.CredentialMode == models.StaticKeys && strings.HasSuffix(caller.ARN, ":root") {
				return caller, workflow.Fatal(errRootKeys)
			}
			return caller, c.checkAccount(ctx, &connection, caller.AccountID)
		},
		func(caller aws.CallerIdentity) *string { return detail("account " + caller.AccountID) },
	)
	if err != nil {
		return err
	}
	if connection.AccountID != nil && *connection.AccountID != caller.AccountID {
		if _, err := connection.Regions().Update(ctx, db.Values{"archived_at": date.Now(ctx)}); err != nil {
			return err
		}
	}

	return model.Update(ctx, &connection, db.Values{"account_id": caller.AccountID})
}

func (c ConnectAws) checkAccount(ctx context.Context, connection *models.AwsConnection, accountID string) error {
	taken, err := connection.AccountTaken(ctx, accountID)
	if err != nil {
		return err
	}
	if taken {
		return workflow.Fatal(errAccountTaken)
	}

	changed, err := connection.HasIdentitiesOutside(ctx, accountID)
	if err != nil {
		return err
	}
	if changed {
		return workflow.Fatal(errAccountChanged)
	}

	return nil
}

func (c ConnectAws) readAccount(region string) func(context.Context) error {
	return func(ctx context.Context) error {
		connection, driver, err := c.load(ctx)
		if err != nil {
			return err
		}

		return readSesAccount(ctx, &connection, driver, region)
	}
}

// readSesAccount records the SES account's limits and access in one region. A new region starts unwired; one that
// exists keeps its wiring, so testing a connection again never stops it sending or receiving events.
func readSesAccount(ctx context.Context, connection *models.AwsConnection, driver aws.Driver, region string) error {
	account, err := models.Track(ctx, connection.Subject(), "ses:GetAccount "+region,
		func() (aws.SesAccount, error) { return driver.Account(ctx, connection.Target(region)) },
		func(account aws.SesAccount) *string { return detail(accountSummary(account)) },
	)
	if err != nil {
		return err
	}

	values := db.Values{
		"workspace_id":       connection.WorkspaceID,
		"status":             models.RegionStatusOf(account),
		"pa_case_id":         nil,
		"pa_review_status":   nil,
		"enforcement_status": account.EnforcementStatus,
		"sending_enabled":    account.SendingEnabled,
		"max_24h":            account.Max24h,
		"max_rate":           account.MaxRate,
		"sent_24h":           account.Sent24h,
		"quota_checked_at":   date.Now(ctx),
	}
	if review := account.Review; review != nil {
		values["pa_case_id"], values["pa_review_status"] = review.CaseID, review.Status
	}

	row, _, err := model.FirstOrCreate[models.ConnectionRegion](ctx,
		db.Values{"aws_connection_id": connection.ID, "region": region, "archived_at": nil},
		db.Values{"workspace_id": connection.WorkspaceID, "status": models.RegionStatusOf(account), "wiring_status": models.WiringPending},
	)
	if err != nil {
		return err
	}

	return model.Update(ctx, &row, values)
}

// keepRegionsInUse archives the regions a fresh account would have: in the sandbox, sending nothing, and not the
// workspace's home region. At least one region always stays.
func (c ConnectAws) keepRegionsInUse(ctx context.Context) ([]string, error) {
	connection, err := models.CurrentConnection(ctx, c.ConnectionID, c.CredentialVersion)
	if err != nil {
		return nil, err
	}
	workspace, err := model.Find[models.Workspace](ctx, connection.WorkspaceID)
	if err != nil {
		return nil, err
	}
	regions, err := connection.SortedRegions(ctx)
	if err != nil {
		return nil, err
	}

	kept := []string{}
	for _, region := range regions {
		if region.Status != models.RegionSandbox || region.Sent24h > 0 || region.Region == workspace.HomeRegion {
			kept = append(kept, region.Region)
		}
	}
	if len(kept) == 0 && len(regions) > 0 {
		kept = append(kept, regions[0].Region)
	}
	// Archived rather than deleted, so past messages keep their region.
	_, err = connection.Regions().WhereNotIn("region", kept).Update(ctx, db.Values{"archived_at": date.Now(ctx)})

	return kept, err
}

// keptRegions are the connection's regions after a check, and those of them that still need wiring.
type keptRegions struct {
	All     []uuid.UUID `json:"all"`
	Unwired []uuid.UUID `json:"unwired"`
}

func (c ConnectAws) markReady(kept []string) func(context.Context) (keptRegions, error) {
	return func(ctx context.Context) (keptRegions, error) {
		connection, err := models.CurrentConnection(ctx, c.ConnectionID, c.CredentialVersion)
		if err != nil {
			return keptRegions{}, err
		}

		err = model.Update(ctx, &connection, db.Values{
			"status":           models.ConnectionReady,
			"last_error":       nil,
			"last_verified_at": date.Now(ctx),
		})
		if err != nil {
			return keptRegions{}, err
		}

		all, err := connection.Regions().WhereIn("region", kept).Pluck[uuid.UUID](ctx, "id")
		if err != nil {
			return keptRegions{}, err
		}
		unwired, err := connection.Regions().WhereIn("region", kept).WhereNe("wiring_status", models.WiringReady).Pluck[uuid.UUID](ctx, "id")

		return keptRegions{All: all, Unwired: unwired}, err
	}
}

// watchReviews follows each region whose production access AWS is still reviewing.
func watchReviews(ctx context.Context, regions []uuid.UUID, credentialVersion int32) error {
	reviewing, err := model.Query[models.ConnectionRegion]().
		WhereIn("id", regions).
		WhereEq("status", models.RegionReview).
		Pluck[uuid.UUID](ctx, "id")
	if err != nil {
		return err
	}

	for _, id := range reviewing {
		if err := startOnce(ctx, RequestProductionAccess{ConnectionRegionID: id, CredentialVersion: credentialVersion}); err != nil {
			return err
		}
	}

	return nil
}

func (c ConnectAws) load(ctx context.Context) (models.AwsConnection, aws.Driver, error) {
	connection, err := models.CurrentConnection(ctx, c.ConnectionID, c.CredentialVersion)
	if err != nil {
		return connection, nil, err
	}
	driver, err := services.From(ctx).AWS()

	return connection, driver, err
}

func accountSummary(account aws.SesAccount) string {
	access := "sandbox"
	if account.ProductionAccess {
		access = "production"
	}

	return fmt.Sprintf("%s · %s / day", access, thousands(account.Max24h))
}

func thousands(value float64) string {
	digits := strconv.FormatFloat(max(value, 0), 'f', 0, 64)
	grouped := []byte{}
	for i := range len(digits) {
		if i > 0 && (len(digits)-i)%3 == 0 {
			grouped = append(grouped, ',')
		}
		grouped = append(grouped, digits[i])
	}

	return string(grouped)
}
