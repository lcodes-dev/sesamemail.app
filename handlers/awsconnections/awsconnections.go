package awsconnections

import (
	"context"
	"strings"
	"unicode"
	"unicode/utf8"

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
}

func (f *SaveConnection) Rules() validation.Rules {
	assumeRole, static := f.Method == models.AssumeRole, f.Method == models.StaticKeys

	return validation.For(f,
		rule.Field(&f.Method, rule.Required, rule.In(models.Workload, models.StaticKeys, models.AssumeRole)),
		rule.Field(&f.RoleARN, rule.When(assumeRole, rule.Required), rule.Max(2048),
			rule.Regex(`\Aarn:aws[a-z-]*:iam::[0-9]{12}:role/[A-Za-z0-9+=,.@_/-]+\z`)).Label("role ARN"),
		rule.Field(&f.AccessKeyID, rule.When(static, rule.Required), rule.Regex(`\A[A-Z0-9]{16,128}\z`)).Label("access key ID"),
		rule.Field(&f.SecretAccessKey, rule.When(static, rule.Required), rule.Max(128)).Label("secret access key"),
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
	var problem *Problem
	if existing != nil {
		problem = problemOf(existing)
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
		"problem":    problem,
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
	workload, err := workloadIdentity(r)
	if err != nil {
		return web.Fail(err)
	}
	if !form.Method.Allowed(r, workload != nil) {
		return web.Fail(actions.Invalid("method", "This connection method isn't available on this server."))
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
		Summary:     map[string]any{"credential_mode": form.Method},
	}.Record(r)
	if err != nil {
		return web.Fail(err)
	}

	r.Session().Forget(externalIDKey(&workspace))
	regions, err := model.Related[models.ConnectionRegion](&connection, "regions").OrderBy("region").Pluck[string](r, "region")
	if err != nil {
		return web.Fail(err)
	}
	discover := len(regions) == 0
	if discover {
		regions = services.From(r).Sesame.OfferedRegions()
	}
	if err := Connect(r, &workspace, &connection, regions, discover); err != nil {
		return web.Fail(err)
	}

	if form.Method == models.Workload {
		return web.RedirectRoute("dashboard.show", "workspace", workspace.Slug)
	}
	return web.RedirectRoute("aws-connections.create", "workspace", workspace.Slug)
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
func Connect(ctx context.Context, workspace *models.Workspace, connection *models.AwsConnection, regions []string, discover bool) error {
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
		Discover:          discover,
	}
	_, err = workflow.StartOnce(ctx, connect.Key(), connect)

	return err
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

// Problem is what went wrong with the last test, in words that point at the likely fix.
type Problem struct {
	Title  string  `json:"title"`
	Detail string  `json:"detail"`
	Code   *string `json:"code"`
}

func problemOf(connection *models.AwsConnection) *Problem {
	if connection.Status != models.ConnectionFailed {
		return nil
	}
	message := ""
	if connection.LastError != nil {
		message = *connection.LastError
	}
	action, denied := strings.CutPrefix(message, "access denied — add ")
	action, _ = strings.CutSuffix(action, " to the IAM policy")

	switch {
	case denied && strings.HasPrefix(action, "sts:") && connection.CredentialMode == models.AssumeRole:
		return &Problem{
			Title:  "Sesame couldn’t assume this role",
			Detail: "The role exists, but its trust policy doesn’t list this server’s external ID, so AWS refused access. Re-run the stack with the external ID shown above, then test again.",
			Code:   new("AccessDenied · sts:AssumeRole"),
		}
	case denied && strings.HasPrefix(action, "sts:"):
		return &Problem{
			Title:  "AWS refused these credentials",
			Detail: "Check that the access keys belong to an active IAM user, then test again.",
			Code:   new("AccessDenied · " + action),
		}
	case denied:
		return &Problem{
			Title:  "Sesame can’t manage SES with these credentials",
			Detail: "They’re missing " + action + ". Re-run the stack, or add it to the IAM policy, then test again.",
			Code:   new("AccessDenied · " + action),
		}
	default:
		return &Problem{Title: "Sesame couldn’t connect", Detail: upperFirst(message) + "."}
	}
}

func upperFirst(text string) string {
	if text == "" {
		return text
	}
	r, size := utf8.DecodeRuneInString(text)

	return string(unicode.ToUpper(r)) + text[size:]
}
