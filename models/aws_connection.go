package models

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/crypt"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/str"
	"go.laravel.com/workflow"
	"uuid"

	"app/aws"
	"app/aws/iam"
	"app/services"
)

type AwsConnection struct {
	ID             uuid.UUID                `json:"id"`
	WorkspaceID    uuid.UUID                `json:"workspace_id"`
	CredentialMode CredentialMode           `json:"credential_mode"`
	RoleARN        *string                  `json:"role_arn" db:"role_arn"`
	ExternalID     *crypt.Encrypted[string] `json:"-"`
	// ExternalIDDigest finds the connection a CloudFormation callback is for, since the external ID is encrypted.
	ExternalIDDigest   *string                  `json:"-"`
	StackID            *string                  `json:"-"`
	TemplateVersion    *int32                   `json:"template_version"`
	AccessKeyID        *string                  `json:"access_key_id"`
	SecretAccessKey    *crypt.Encrypted[string] `json:"-"`
	CredentialsSavedAt *time.Time               `json:"credentials_saved_at"`
	AccountID          *string                  `json:"account_id"`
	CredentialVersion  int32                    `json:"credential_version" db:",default"`
	Status             ConnectionStatus         `json:"status"`
	LastError          *string                  `json:"last_error"`
	LastVerifiedAt     *time.Time               `json:"last_verified_at"`
	CreatedAt          time.Time                `json:"created_at"`
	UpdatedAt          time.Time                `json:"updated_at"`

	Workspace *Workspace `json:"workspace,omitzero" model:"belongs_to"`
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
		return sesame.AllowStaticKeys
	}

	return false
}

func NewExternalID() string {
	return "sesame-" + strings.ToLower(str.Random(24))
}

func ExternalIDDigest(externalID string) string {
	sum := sha256.Sum256([]byte(externalID))

	return hex.EncodeToString(sum[:])
}

// ConnectionByExternalID is the connection the external ID was given to, or nil when none has it.
func ConnectionByExternalID(ctx context.Context, externalID string) (*AwsConnection, error) {
	connection, err := model.Query[AwsConnection]().WhereEq("external_id_digest", ExternalIDDigest(externalID)).First(ctx)
	if db.IsNotFound(err) {
		return nil, nil
	}

	return &connection, err
}

// linkLifetime is how long a console link stays open: after it the page offers a fresh one.
const linkLifetime = 24 * time.Hour

// AwaitingStack is a connection waiting for the customer to create the CloudFormation stack, which reports its
// role by itself.
func (c *AwsConnection) AwaitingStack() bool {
	return c.CredentialMode == AssumeRole && c.RoleARN == nil && c.Status == ConnectionPending
}

func (c *AwsConnection) LinkExpired(ctx context.Context) bool {
	return c.AwaitingStack() && date.Now(ctx).Sub(c.UpdatedAt) >= linkLifetime
}

// PermissionsOutdated says the role was made from an older template, so it lacks permissions newer features need.
func (c *AwsConnection) PermissionsOutdated() bool {
	return c.StackID != nil && c.TemplateVersion != nil && *c.TemplateVersion < iam.TemplateVersion
}

// ConnectionOf is the workspace's own connection, or nil before it has one.
func ConnectionOf(ctx context.Context, workspace *Workspace) (*AwsConnection, error) {
	connection, err := model.Query[AwsConnection]().WhereEq("workspace_id", workspace.ID).First(ctx)
	if db.IsNotFound(err) {
		return nil, nil
	}

	return &connection, err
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

// Regions are the regions in use; ones left behind by an account change or a discovery are archived, so past
// messages keep their region.
func (c *AwsConnection) Regions() *model.Builder[ConnectionRegion] {
	return model.Query[ConnectionRegion]().WhereEq("aws_connection_id", c.ID).WhereNull("archived_at")
}

func (c *AwsConnection) RegionNames(ctx context.Context) ([]string, error) {
	return c.Regions().OrderBy("region").Pluck[string](ctx, "region")
}

func (c *AwsConnection) SortedRegions(ctx context.Context) ([]ConnectionRegion, error) {
	return c.Regions().OrderBy("region").Get(ctx)
}

func (c *AwsConnection) Target(region string) aws.Target {
	return aws.Target{Connection: c.ID, Region: region}
}

// CredentialsOf is how the connection signs in to AWS, for the real driver.
func CredentialsOf(ctx context.Context, id uuid.UUID) (aws.Credentials, error) {
	connection, err := model.Find[AwsConnection](ctx, id)
	if err != nil {
		return aws.Credentials{}, err
	}
	credentials := aws.Credentials{Version: connection.CredentialVersion}
	switch connection.CredentialMode {
	case AssumeRole:
		if connection.RoleARN == nil || connection.ExternalID == nil {
			return credentials, errors.New("the connection has no role")
		}
		credentials.RoleARN, credentials.ExternalID = *connection.RoleARN, connection.ExternalID.Value
	case StaticKeys:
		if connection.AccessKeyID == nil || connection.SecretAccessKey == nil {
			return credentials, errors.New("the connection has no access keys")
		}
		credentials.AccessKeyID, credentials.SecretAccessKey = *connection.AccessKeyID, connection.SecretAccessKey.Value
	}

	return credentials, nil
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
	return roleAbility(workspace, "Only workspace owners and admins can change the AWS connection.", Owner, Admin)
}

// CantReadEvents and CantReadReceivedEmail start the problem a degraded connection shows, naming the queue Sesame
// can't read, so reading that same queue again can clear it.
func CantReadEvents(region string) string { return "Sesame can't read SES events in " + region }

func CantReadReceivedEmail(region string) string {
	return "Sesame can't read received email in " + region
}

// DegradeConnection marks a connection whose queue Sesame can no longer read, with the problem shown to its owners.
//
// newly is false when the connection was already degraded by the same problem, so its owners hear about it once.
func DegradeConnection(ctx context.Context, id uuid.UUID, problem, detail string) (connection AwsConnection, newly bool, err error) {
	connection, err = model.Find[AwsConnection](ctx, id)
	if err != nil {
		return connection, false, err
	}
	newly = connection.Status != ConnectionDegraded || connection.LastError == nil || !strings.HasPrefix(*connection.LastError, problem+":")

	return connection, newly, model.Update(ctx, &connection, db.Values{"status": ConnectionDegraded, "last_error": problem + ": " + detail})
}

// RestoreConnection makes a connection degraded by problem ready again, once Sesame reads that queue again. A
// connection degraded by another queue stays degraded.
func RestoreConnection(ctx context.Context, id uuid.UUID, problem string) error {
	_, err := model.Query[AwsConnection]().
		WhereEq("id", id).
		WhereEq("status", ConnectionDegraded).
		WhereLike("last_error", problem+":%", true).
		Update(ctx, db.Values{"status": ConnectionReady, "last_error": nil})

	return err
}
