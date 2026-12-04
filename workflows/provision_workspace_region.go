package workflows

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/workflow"
	"uuid"

	"app/models"
	"app/services"
	"app/services/aws"
)

var transactionalEvents = []string{"SEND", "REJECT", "BOUNCE", "COMPLAINT", "DELIVERY", "DELIVERY_DELAY", "RENDERING_FAILURE"}

var errNoTenant = errors.New("the SES tenant wasn't created")

// stream is one of a workspace's two configuration sets: marketing mail also tracks opens and clicks.
type stream struct {
	label  string
	suffix string
	column string
	events []string
}

var streams = []stream{
	{label: "transactional", column: "config_set", events: transactionalEvents},
	{label: "marketing", suffix: "-mktg", column: "mktg_config_set", events: slices.Concat(transactionalEvents, []string{"OPEN", "CLICK"})},
}

func (s stream) configurationSet(workspace *models.Workspace) string {
	return "sesame-" + workspace.Slug + s.suffix
}

// ProvisionWorkspaceRegion creates a workspace's configuration sets in a region and points their events at the
// region's topic. A tenant workspace also gets its own SES tenant, with the platform's reputation policy.
type ProvisionWorkspaceRegion struct {
	WorkspaceRegionID uuid.UUID `json:"workspace_region_id"`
	CredentialVersion int32     `json:"credential_version"`
}

func (ProvisionWorkspaceRegion) WorkflowName() string { return "workspace.provision_region" }

func (w ProvisionWorkspaceRegion) Key() string {
	return fmt.Sprintf("workspace.provision_region.%s.v%d", w.WorkspaceRegionID, w.CredentialVersion)
}

func (w ProvisionWorkspaceRegion) Handle(run *workflow.Run) error {
	throttled := workflow.Tries(aws.ThrottledStepTries)

	for _, stream := range streams {
		if err := run.Do("create "+stream.label+" configuration set", w.createConfigurationSet(stream), throttled); err != nil {
			return err
		}
		if err := run.Do("put "+stream.label+" event destination", w.putEventDestination(stream), throttled); err != nil {
			return err
		}
	}

	tenant, err := run.Step("read workspace mode", w.servesTenant)
	if err != nil {
		return err
	}
	if tenant {
		if err := run.Do("create tenant", w.createTenant, throttled); err != nil {
			return err
		}
		for _, stream := range streams {
			if err := run.Do("associate "+stream.label+" configuration set", w.associateConfigurationSet(stream), throttled); err != nil {
				return err
			}
		}
		if err := run.Do("set reputation policy", w.setReputationPolicy, throttled); err != nil {
			return err
		}
	}

	return run.Do("mark active", w.markActive)
}

func (w ProvisionWorkspaceRegion) Failed(ctx context.Context, err error) error {
	region, findErr := model.Find[models.WorkspaceRegion](ctx, w.WorkspaceRegionID)
	if findErr != nil {
		return ignoreNotFound(findErr)
	}
	connectionRegion, findErr := model.Find[models.ConnectionRegion](ctx, region.ConnectionRegionID)
	if findErr != nil {
		return findErr
	}
	connection, findErr := model.Find[models.AwsConnection](ctx, connectionRegion.AwsConnectionID)
	if findErr != nil || connection.CredentialVersion != w.CredentialVersion {
		return findErr
	}

	return model.Update(ctx, &region, db.Values{"status": models.WorkspaceRegionFailed, "provision_error": failureMessage(err)})
}

// provisioning is what each step loads afresh: steps may run on different advances, hours apart.
type provisioning struct {
	region           models.WorkspaceRegion
	workspace        models.Workspace
	connectionRegion models.ConnectionRegion
	target           aws.Target
	aws              aws.Driver
}

func (w ProvisionWorkspaceRegion) load(ctx context.Context) (provisioning, error) {
	var loaded provisioning
	var err error

	if loaded.region, err = model.Find[models.WorkspaceRegion](ctx, w.WorkspaceRegionID); err != nil {
		return loaded, err
	}
	if loaded.workspace, err = model.Find[models.Workspace](ctx, loaded.region.WorkspaceID); err != nil {
		return loaded, err
	}
	if loaded.connectionRegion, err = model.Find[models.ConnectionRegion](ctx, loaded.region.ConnectionRegionID); err != nil {
		return loaded, err
	}
	connection, err := models.CurrentConnection(ctx, loaded.connectionRegion.AwsConnectionID, w.CredentialVersion)
	if err != nil {
		return loaded, err
	}
	loaded.target = connection.Target(loaded.region.Region)
	loaded.aws, err = services.From(ctx).AWS()

	return loaded, err
}

func (w ProvisionWorkspaceRegion) createConfigurationSet(stream stream) func(context.Context) error {
	return func(ctx context.Context) error {
		p, err := w.load(ctx)
		if err != nil {
			return err
		}
		name := stream.configurationSet(&p.workspace)

		_, err = models.Track(ctx, p.region.Subject(), fmt.Sprintf("ses:CreateConfigurationSet %s · %s", name, p.region.Region),
			func() (struct{}, error) { return done(p.aws.CreateConfigurationSet(ctx, p.target, name)) },
			models.NoDetail,
		)
		if err != nil {
			return err
		}

		return model.Update(ctx, &p.region, db.Values{stream.column: name})
	}
}

func (w ProvisionWorkspaceRegion) putEventDestination(stream stream) func(context.Context) error {
	return func(ctx context.Context) error {
		p, err := w.load(ctx)
		if err != nil {
			return err
		}
		if p.connectionRegion.TopicARN == nil {
			return workflow.Fatal(fmt.Errorf("%s has no event topic; reconnect AWS to wire the region again", p.region.Region))
		}
		name := stream.configurationSet(&p.workspace)
		destination := aws.EventDestination{Name: events, TopicARN: *p.connectionRegion.TopicARN, EventTypes: stream.events}

		_, err = models.Track(ctx, p.region.Subject(), fmt.Sprintf("ses:CreateConfigurationSetEventDestination %s · %s", name, p.region.Region),
			func() (struct{}, error) { return done(p.aws.PutEventDestination(ctx, p.target, name, destination)) },
			func(struct{}) *string { return detail("→ " + events) },
		)

		return err
	}
}

func (w ProvisionWorkspaceRegion) servesTenant(ctx context.Context) (bool, error) {
	p, err := w.load(ctx)

	return p.workspace.Mode == models.Tenant, err
}

func (w ProvisionWorkspaceRegion) createTenant(ctx context.Context) error {
	p, err := w.load(ctx)
	if err != nil {
		return err
	}
	name := "sesame-" + p.workspace.Slug

	arn, err := models.Track(ctx, p.region.Subject(), fmt.Sprintf("ses:CreateTenant %s · %s", name, p.region.Region),
		func() (string, error) { return p.aws.CreateTenant(ctx, p.target, name) },
		func(string) *string { return detail("with its own suppression list") },
	)
	if err != nil {
		return err
	}

	return model.Update(ctx, &p.region, db.Values{"ses_tenant_name": name, "ses_tenant_arn": arn})
}

func (w ProvisionWorkspaceRegion) associateConfigurationSet(stream stream) func(context.Context) error {
	return func(ctx context.Context) error {
		p, err := w.load(ctx)
		if err != nil {
			return err
		}
		if p.region.SesTenantName == nil {
			return workflow.Fatal(errNoTenant)
		}
		tenant := *p.region.SesTenantName
		resource := aws.TenantResource{Kind: aws.ConfigurationSet, Name: stream.configurationSet(&p.workspace)}

		_, err = models.Track(ctx, p.region.Subject(), fmt.Sprintf("ses:CreateTenantResourceAssociation %s · %s", resource.Name, p.region.Region),
			func() (struct{}, error) { return done(p.aws.AssociateWithTenant(ctx, p.target, tenant, resource)) },
			func(struct{}) *string { return detail("→ " + tenant) },
		)

		return err
	}
}

func (w ProvisionWorkspaceRegion) setReputationPolicy(ctx context.Context) error {
	p, err := w.load(ctx)
	if err != nil {
		return err
	}
	if p.region.SesTenantARN == nil {
		return workflow.Fatal(errNoTenant)
	}
	policy, err := models.Policy[string](ctx, "tenant.reputation_policy")
	if err != nil {
		return err
	}
	policyARN := fmt.Sprintf("arn:aws:ses:%s:aws:reputation-policy/%s", p.region.Region, policy)

	_, err = models.Track(ctx, p.region.Subject(), "ses:UpdateReputationEntityPolicy · "+p.region.Region,
		func() (struct{}, error) {
			return done(p.aws.PutTenantReputationPolicy(ctx, p.target, *p.region.SesTenantARN, policyARN))
		},
		func(struct{}) *string { return detail(policy) },
	)

	return err
}

func (w ProvisionWorkspaceRegion) markActive(ctx context.Context) error {
	p, err := w.load(ctx)
	if err != nil {
		return err
	}

	return model.Update(ctx, &p.region, db.Values{"status": models.WorkspaceRegionActive, "provision_error": nil})
}
