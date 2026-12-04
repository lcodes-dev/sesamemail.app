package awsconnections

import (
	"context"
	"fmt"
	"slices"

	"go.laravel.com/auth"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"
	"go.laravel.com/workflow"

	"app/actions"
	"app/models"
	"app/services"
	"app/services/aws"
	"app/workflows"
)

type SaveConnection struct {
	Method          models.CredentialMode `json:"method"`
	RoleARN         string                `json:"role_arn"`
	AccessKeyID     string                `json:"access_key_id"`
	SecretAccessKey string                `json:"secret_access_key"`
	Regions         []string              `json:"regions"`
}

func (f *SaveConnection) Rules() validation.Rules {
	assumeRole, static := f.Method == models.AssumeRole, f.Method == models.StaticKeys

	return validation.For(f,
		rule.Field(&f.Method, rule.Required, rule.In(models.Workload, models.StaticKeys, models.AssumeRole)),
		rule.Field(&f.RoleARN, rule.When(assumeRole, rule.Required), rule.Max(2048),
			rule.Regex(`\Aarn:aws[a-z-]*:iam::[0-9]{12}:role/[A-Za-z0-9+=,.@_/-]+\z`)).Label("role ARN"),
		rule.Field(&f.AccessKeyID, rule.When(static, rule.Required), rule.Regex(`\A[A-Z0-9]{16,128}\z`)).Label("access key ID"),
		rule.Field(&f.SecretAccessKey, rule.When(static, rule.Required), rule.Max(128)).Label("secret access key"),
		rule.Field(&f.Regions, rule.Required, rule.Each(rule.Distinct)),
	)
}

type methods struct {
	AssumeRole bool `json:"assume_role"`
	Static     bool `json:"static"`
	Workload   bool `json:"workload"`
}

type regionView struct {
	Region          string                        `json:"region"`
	Status          models.RegionStatus           `json:"status"`
	WiringStatus    models.WiringStatus           `json:"wiring_status"`
	WiringError     *string                       `json:"wiring_error"`
	ProvisionStatus *models.WorkspaceRegionStatus `json:"provision_status"`
	ProvisionError  *string                       `json:"provision_error"`
}

func Create(r *web.Request) *web.Response {
	workspace, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.ManageAwsConnection(&workspace)); err != nil {
		return web.Fail(err)
	}

	workload, err := workloadIdentity(r)
	if err != nil {
		return web.Fail(err)
	}
	existing, err := models.ConnectionOf(r, &workspace)
	if err != nil {
		return web.Fail(err)
	}
	selected := []string{workspace.HomeRegion}
	if existing != nil {
		if selected, err = model.Related[models.ConnectionRegion](existing, "regions").Pluck[string](r, "region"); err != nil {
			return web.Fail(err)
		}
	}

	var workloadAccount *string
	if workload != nil {
		workloadAccount = &workload.AccountID
	}

	return inertia.Render("aws_connections/Create", inertia.Props{
		"external_id":      externalID(r, &workspace, existing),
		"workload_account": workloadAccount,
		"methods": methods{
			AssumeRole: models.AssumeRole.Allowed(r, workload != nil),
			Static:     models.StaticKeys.Allowed(r, workload != nil),
			Workload:   models.Workload.Allowed(r, workload != nil),
		},
		"regions":    services.From(r).Sesame.OfferedRegions(),
		"selected":   selected,
		"connection": existing,
	})
}

func Store(r *web.Request) *web.Response {
	workspace, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.ManageAwsConnection(&workspace)); err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[SaveConnection]()
	if err != nil {
		return web.Fail(err)
	}
	if err := checkChoices(r, &workspace, form); err != nil {
		return web.Fail(err)
	}

	existing, err := models.ConnectionOf(r, &workspace)
	if err != nil {
		return web.Fail(err)
	}
	externalID := externalID(r, &workspace, existing)
	connection, err := db.TransactionValue(r, func(ctx context.Context) (models.AwsConnection, error) {
		return save(ctx, &workspace, form, externalID)
	})
	if err != nil {
		return web.Fail(err)
	}

	_, err = models.Audit{
		ActorType:   models.ActorUser,
		ActorID:     &models.CurrentUser(r).ID,
		Action:      "aws_connection.saved",
		WorkspaceID: &workspace.ID,
		TargetType:  "aws_connection",
		TargetID:    connection.ID.String(),
		IP:          r.IP(),
		Summary:     map[string]any{"credential_mode": form.Method, "regions": form.Regions},
	}.Record(r)
	if err != nil {
		return web.Fail(err)
	}

	r.Session().Forget(externalIDKey(&workspace))
	if err := Connect(r, &workspace, &connection, form.Regions); err != nil {
		return web.Fail(err)
	}

	return web.RedirectRoute("aws-connections.show", "workspace", workspace.Slug, "aws_connection", connection.ID)
}

func Show(r *web.Request) *web.Response {
	workspace, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return web.Fail(err)
	}
	connection, err := model.Related[models.AwsConnection](&workspace, "aws_connections").FromRoute(r, "aws_connection")
	if err != nil {
		return web.Fail(err)
	}

	regions, err := connection.SortedRegions(r)
	if err != nil {
		return web.Fail(err)
	}
	provisioning, err := model.Related[models.WorkspaceRegion](&workspace, "regions").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	steps, err := models.StepsOf(r, logSubjects(&connection, provisioning)...)
	if err != nil {
		return web.Fail(err)
	}

	views := make([]regionView, len(regions))
	for i, region := range regions {
		views[i] = viewOf(region, provisioning)
	}

	return inertia.Render("aws_connections/Show", inertia.Props{
		"connection": connection,
		"regions":    views,
		"steps":      steps,
	})
}

// Connect clears the setup log and starts checking the connection's credentials.
func Connect(ctx context.Context, workspace *models.Workspace, connection *models.AwsConnection, regions []string) error {
	provisioning, err := model.Related[models.WorkspaceRegion](workspace, "regions").Get(ctx)
	if err != nil {
		return err
	}
	if err := models.ClearSteps(ctx, logSubjects(connection, provisioning)...); err != nil {
		return err
	}

	connect := workflows.ConnectAws{
		ConnectionID:      connection.ID,
		CredentialVersion: connection.CredentialVersion,
		Regions:           regions,
	}
	_, err = workflow.StartOnce(ctx, connect.Key(), connect)

	return err
}

func checkChoices(ctx context.Context, workspace *models.Workspace, form SaveConnection) error {
	workload, err := workloadIdentity(ctx)
	if err != nil {
		return err
	}
	if !form.Method.Allowed(ctx, workload != nil) {
		return actions.Invalid("method", "This connection method isn't available on this server.")
	}

	offered := services.From(ctx).Sesame.OfferedRegions()
	for _, region := range form.Regions {
		if !slices.Contains(offered, region) {
			return actions.Invalid("regions", region+" isn't offered on this server.")
		}
	}

	identity, err := model.Related[models.Identity](workspace, "identities").WhereNotIn("region", form.Regions).First(ctx)
	if db.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}

	return actions.Invalid("regions", fmt.Sprintf("%s still sends for %s; delete its domains before removing the region.", identity.Region, identity.Name))
}

func save(ctx context.Context, workspace *models.Workspace, form SaveConnection, externalID string) (models.AwsConnection, error) {
	if _, err := model.Query[models.Workspace]().WhereEq("id", workspace.ID).LockForUpdate().First(ctx); err != nil {
		return models.AwsConnection{}, err
	}
	existing, err := models.ConnectionOf(ctx, workspace)
	if err != nil {
		return models.AwsConnection{}, err
	}

	connection := models.AwsConnection{WorkspaceID: &workspace.ID}
	if existing != nil {
		connection = *existing
		connection.CredentialVersion++
		connection.AccountID = nil
		connection.LastError = nil
	}
	connection.CredentialMode = form.Method
	connection.Status = models.ConnectionPending
	connection.RoleARN, connection.ExternalID, connection.AccessKeyID, connection.SecretAccessKey = nil, nil, nil, nil
	switch form.Method {
	case models.AssumeRole:
		connection.RoleARN = &form.RoleARN
		connection.ExternalID = new(crypt.NewEncrypted(externalID))
	case models.StaticKeys:
		connection.AccessKeyID = &form.AccessKeyID
		connection.SecretAccessKey = new(crypt.NewEncrypted(form.SecretAccessKey))
	}
	if existing != nil {
		err = model.Save(ctx, &connection)
	} else {
		err = model.Create(ctx, &connection)
	}
	if err != nil {
		return connection, err
	}

	_, err = model.Related[models.ConnectionRegion](&connection, "regions").WhereNotIn("region", form.Regions).Delete(ctx)
	if err != nil {
		return connection, err
	}
	for _, region := range form.Regions {
		_, _, err := model.FirstOrCreate[models.ConnectionRegion](ctx,
			db.Values{"aws_connection_id": connection.ID, "region": region},
			db.Values{"status": models.RegionEnabling, "wiring_status": models.WiringPending})
		if err != nil {
			return connection, err
		}
	}

	return connection, nil
}

// externalID is shown before the role exists, so it's fixed in the session until the connection saves it. It
// must never come from the form: a chosen external ID would let one workspace assume another's role.
func externalID(r *web.Request, workspace *models.Workspace, existing *models.AwsConnection) string {
	if existing != nil && existing.ExternalID != nil {
		return existing.ExternalID.Value
	}

	key := externalIDKey(workspace)
	if id, ok := r.Session().Value[string](key); ok {
		return id
	}
	id := models.NewExternalID()
	r.Session().Put(key, id)

	return id
}

func externalIDKey(workspace *models.Workspace) string {
	return "onboarding.external_id." + workspace.ID.String()
}

func workloadIdentity(ctx context.Context) (*aws.CallerIdentity, error) {
	driver, err := services.From(ctx).AWS()
	if err != nil {
		return nil, err
	}

	return driver.WorkloadIdentity(ctx)
}

func logSubjects(connection *models.AwsConnection, provisioning []models.WorkspaceRegion) []models.Subject {
	subjects := []models.Subject{connection.Subject()}
	for _, region := range provisioning {
		subjects = append(subjects, region.Subject())
	}

	return subjects
}

func viewOf(region models.ConnectionRegion, provisioning []models.WorkspaceRegion) regionView {
	view := regionView{
		Region:       region.Region,
		Status:       region.Status,
		WiringStatus: region.WiringStatus,
		WiringError:  region.WiringError,
	}
	for _, workspaceRegion := range provisioning {
		if workspaceRegion.ConnectionRegionID == region.ID {
			view.ProvisionStatus = &workspaceRegion.Status
			view.ProvisionError = workspaceRegion.ProvisionError
		}
	}

	return view
}
