package tests

import (
	"context"
	"fmt"

	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"app/database/factories"
	"app/models"
	"app/services/aws"
	"app/services/aws/fake"
)

// Member is a user with role in a new workspace.
func Member(client *laraveltest.Client, role models.Role) (models.User, models.Workspace) {
	membership := client.Create(factories.Membership.State(factories.WithRole(role)))

	return *membership.User, *membership.Workspace
}

// MemberOf is a new user with role in workspace.
func MemberOf(client *laraveltest.Client, workspace *models.Workspace, role models.Role) models.User {
	membership := client.Create(factories.Membership.For("workspace", workspace).State(factories.WithRole(role)))

	return *membership.User
}

// TenantMember is a user with role in a new tenant workspace.
func TenantMember(client *laraveltest.Client, role models.Role) (models.User, models.Workspace) {
	membership := client.Create(factories.Membership.
		For("workspace", factories.Workspace.State(factories.TenantWorkspace)).
		State(factories.WithRole(role)))

	return *membership.User, *membership.Workspace
}

// PlatformAdmin is a user with role on the platform, in no workspace.
func PlatformAdmin(client *laraveltest.Client, role models.PlatformRole) models.User {
	return client.Create(factories.User.State(factories.Platform(role)))
}

// FastControlPlane lifts the SES control-plane rate, for tests that make many calls on one connection.
func FastControlPlane(client *laraveltest.Client) {
	must(model.Query[models.PolicyParameter]().
		WhereEq("key", "aws.control_plane_rps").
		Update(client.Context(), db.Values{"value": db.NewJSON(1000)}))
}

// SendingRegion is a workspace region as provisioning leaves it: wired, active, with both configuration sets.
func SendingRegion(client *laraveltest.Client, workspace *models.Workspace, region string) models.WorkspaceRegion {
	ctx := client.Context()

	connection := must(models.ConnectionOf(ctx, workspace))
	if connection == nil {
		connection = new(client.Create(factories.AwsConnection, func(c *models.AwsConnection) {
			c.WorkspaceID = &workspace.ID
			c.Status = models.ConnectionReady
		}))
	}

	return activeRegion(ctx, workspace, wiredRegion(ctx, connection, region))
}

// TenantRegion is a tenant workspace region on the platform's serving connection, with its SES tenant created
// in the fake.
func TenantRegion(client *laraveltest.Client, workspace *models.Workspace, region string) models.WorkspaceRegion {
	ctx := client.Context()
	connectionRegion := ServingRegion(client, region)
	workspaceRegion := activeRegion(ctx, workspace, connectionRegion)

	ses := FakeAWS(client)
	target := aws.Target{Connection: connectionRegion.AwsConnectionID, Region: region}
	name := "sesame-" + workspace.Slug
	arn := must(ses.CreateTenant(ctx, target, name))
	for _, set := range []*string{workspaceRegion.ConfigSet, workspaceRegion.MktgConfigSet} {
		check(ses.AssociateWithTenant(ctx, target, name, aws.TenantResource{Kind: aws.ConfigurationSet, Name: *set}))
	}

	check(model.Update(ctx, &workspaceRegion, db.Values{"ses_tenant_name": name, "ses_tenant_arn": arn}))

	return workspaceRegion
}

// ServingRegion is a production region of the platform's serving connection, ready to take tenants.
func ServingRegion(client *laraveltest.Client, region string) models.ConnectionRegion {
	FastControlPlane(client)
	ctx := client.Context()

	connection, err := models.ServingConnection(ctx)
	if db.IsNotFound(err) {
		connection = models.AwsConnection{
			ServesTenants:  true,
			CredentialMode: models.AssumeRole,
			RoleARN:        new("arn:aws:iam::123456789012:role/SesameAccess"),
			ExternalID:     new(crypt.NewEncrypted(models.NewExternalID())),
			Status:         models.ConnectionReady,
		}
		check(model.Create(ctx, &connection))
	} else {
		check(err)
	}

	existing, err := model.Query[models.ConnectionRegion]().
		WhereEq("aws_connection_id", connection.ID).
		WhereEq("region", region).
		First(ctx)
	if db.IsNotFound(err) {
		return wiredRegion(ctx, &connection, region)
	}
	check(err)

	return existing
}

func wiredRegion(ctx context.Context, connection *models.AwsConnection, region string) models.ConnectionRegion {
	wired := models.ConnectionRegion{
		AwsConnectionID: connection.ID,
		Region:          region,
		Status:          models.RegionProduction,
		WiringStatus:    models.WiringReady,
		TopicARN:        new(fmt.Sprintf("arn:aws:sns:%s:%s:sesame-events", region, fake.AccountID)),
		QueueURL:        new(fmt.Sprintf("https://sqs.%s.amazonaws.com/%s/sesame-events", region, fake.AccountID)),
		QueueARN:        new(fmt.Sprintf("arn:aws:sqs:%s:%s:sesame-events", region, fake.AccountID)),
		SendingEnabled:  true,
		Max24h:          50_000,
		MaxRate:         14,
	}
	check(model.Create(ctx, &wired))

	return wired
}

func activeRegion(ctx context.Context, workspace *models.Workspace, connectionRegion models.ConnectionRegion) models.WorkspaceRegion {
	active := models.WorkspaceRegion{
		WorkspaceID:        workspace.ID,
		ConnectionRegionID: connectionRegion.ID,
		Region:             connectionRegion.Region,
		Status:             models.WorkspaceRegionActive,
		ConfigSet:          new("sesame-" + workspace.Slug),
		MktgConfigSet:      new("sesame-" + workspace.Slug + "-mktg"),
	}
	check(model.Create(ctx, &active))

	return active
}

// Identity is a pending identity in the region.
func Identity(client *laraveltest.Client, region *models.WorkspaceRegion, kind models.IdentityKind, name string) models.Identity {
	ctx := client.Context()
	connectionRegion := must(model.Find[models.ConnectionRegion](ctx, region.ConnectionRegionID))

	identity := models.Identity{
		WorkspaceID:       region.WorkspaceID,
		WorkspaceRegionID: region.ID,
		AwsConnectionID:   connectionRegion.AwsConnectionID,
		Region:            region.Region,
		Kind:              kind,
		Name:              name,
		Status:            models.IdentityPending,
		VerifyDeadlineAt:  must(models.VerifyDeadline(ctx)),
	}
	check(model.Create(ctx, &identity))

	return identity
}

// VerifiedDomain is a verified domain in an active eu-west-1 region, so the workspace can send as any address at it.
func VerifiedDomain(client *laraveltest.Client, workspace *models.Workspace, domain string) models.Identity {
	region := SendingRegion(client, workspace, "eu-west-1")
	identity := Identity(client, &region, models.DomainIdentity, domain)
	check(model.Update(client.Context(), &identity, db.Values{"status": models.IdentityVerified}))

	return identity
}

// must and check keep fixtures to one line a step: a failed step panics, which fails the test.
func must[T any](value T, err error) T {
	check(err)

	return value
}

func check(err error) {
	if err != nil {
		panic(err)
	}
}
