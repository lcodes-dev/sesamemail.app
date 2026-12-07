package models

import (
	"context"
	"errors"
	"strings"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/str"
	"go.laravel.com/workflow"
	"uuid"

	"app/aws"
	"app/services"
)

type AwsConnection struct {
	ID                uuid.UUID                `json:"id"`
	WorkspaceID       *uuid.UUID               `json:"workspace_id"`
	ServesTenants     bool                     `json:"serves_tenants" db:",default"`
	CredentialMode    CredentialMode           `json:"credential_mode"`
	RoleARN           *string                  `json:"role_arn" db:"role_arn"`
	ExternalID        *crypt.Encrypted[string] `json:"-"`
	AccessKeyID       *string                  `json:"access_key_id"`
	SecretAccessKey   *crypt.Encrypted[string] `json:"-"`
	AccountID         *string                  `json:"account_id"`
	CredentialVersion int32                    `json:"credential_version" db:",default"`
	Status            ConnectionStatus         `json:"status"`
	LastError         *string                  `json:"last_error"`
	LastVerifiedAt    *time.Time               `json:"last_verified_at"`
	CreatedAt         time.Time                `json:"created_at"`
	UpdatedAt         time.Time                `json:"updated_at"`

	Workspace *Workspace         `json:"workspace,omitzero" model:"belongs_to"`
	Regions   []ConnectionRegion `json:"regions,omitzero" model:"has_many"`
}

type CredentialMode string

const (
	Workload   CredentialMode = "workload"
	StaticKeys CredentialMode = "static"
	AssumeRole CredentialMode = "assume_role"
)

type ConnectionStatus string

const (
	ConnectionPending  ConnectionStatus = "pending"
	ConnectionReady    ConnectionStatus = "ready"
	ConnectionDegraded ConnectionStatus = "degraded"
	ConnectionFailed   ConnectionStatus = "failed"
)

// Allowed says whether a connection may use this mode, given whether the server has a workload identity.
func (m CredentialMode) Allowed(ctx context.Context, workloadAvailable bool) bool {
	sesame := services.From(ctx).Sesame

	switch m {
	case AssumeRole:
		return workloadAvailable
	case Workload:
		return workloadAvailable && !sesame.SaasEnabled
	case StaticKeys:
		return sesame.AllowStaticKeys && !sesame.SaasEnabled
	}

	return false
}

func NewExternalID() string {
	return "sesame-" + strings.ToLower(str.Random(24))
}

// ConnectionOf is the workspace's own connection, or nil before it has one.
func ConnectionOf(ctx context.Context, workspace *Workspace) (*AwsConnection, error) {
	connection, err := model.Query[AwsConnection]().WhereEq("workspace_id", workspace.ID).First(ctx)
	if db.IsNotFound(err) {
		return nil, nil
	}

	return &connection, err
}

// ServingConnection is the one connection tenant workspaces send through, once an admin has turned it on.
func ServingConnection(ctx context.Context) (AwsConnection, error) {
	return model.Query[AwsConnection]().WhereEq("serves_tenants", true).First(ctx)
}

// ErrSuperseded stops a workflow run once newer credentials are saved: a later run owns the connection now.
var ErrSuperseded = errors.New("superseded by newer credentials")

// CurrentConnection is the connection, as long as its credentials are still the version a run started with.
func CurrentConnection(ctx context.Context, id uuid.UUID, credentialVersion int32) (AwsConnection, error) {
	connection, err := model.Find[AwsConnection](ctx, id)
	if err == nil && connection.CredentialVersion != credentialVersion {
		err = workflow.Fatal(ErrSuperseded)
	}

	return connection, err
}

func (c *AwsConnection) SortedRegions(ctx context.Context) ([]ConnectionRegion, error) {
	return model.Related[ConnectionRegion](c, "regions").OrderBy("region").Get(ctx)
}

func (c *AwsConnection) Target(region string) aws.Target {
	return aws.Target{Connection: c.ID, Region: region}
}

func (c *AwsConnection) Subject() Subject {
	return Subject{Kind: "aws_connection", ID: c.ID}
}

func (c *AwsConnection) AccountTaken(ctx context.Context, accountID string) (bool, error) {
	return model.Query[AwsConnection]().WhereEq("account_id", accountID).WhereNe("id", c.ID).Exists(ctx)
}

func (c *AwsConnection) HasIdentitiesOutside(ctx context.Context, accountID string) (bool, error) {
	return model.Query[Identity]().WhereEq("aws_connection_id", c.ID).WhereNe("account_id", accountID).Exists(ctx)
}

func ManageAwsConnection(workspace *Workspace) auth.Ability[User] {
	return byoOnly(workspace, roleAbility(workspace, "Only workspace owners and admins can change the AWS connection.", Owner, Admin))
}

func byoOnly(workspace *Workspace, ability auth.Ability[User]) auth.Ability[User] {
	return func(ctx context.Context, user *User) error {
		if workspace.Mode != Byo {
			return auth.DenyAsNotFound()
		}

		return ability(ctx, user)
	}
}

// StepSubjects are the connection and the workspace regions it provisions, whose steps the setup log shows.
func (c *AwsConnection) StepSubjects(provisioning []WorkspaceRegion) []Subject {
	subjects := []Subject{c.Subject()}
	for _, region := range provisioning {
		subjects = append(subjects, region.Subject())
	}

	return subjects
}
