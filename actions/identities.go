package actions

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/str"
	"go.laravel.com/workflow"
	"uuid"

	"app/aws"
	"app/aws/iam"
	"app/dns"
	"app/models"
	"app/services"
	"app/workflows"
)

// AddIdentity adds a domain or an email address in one of the workspace's regions and starts verifying it.
func AddIdentity(ctx context.Context, user *models.User, workspace *models.Workspace, kind models.IdentityKind, name, region string) (models.Identity, error) {
	if parent, ok := models.ReceivingParent(name); kind == models.DomainIdentity && ok {
		return models.Identity{}, Invalid("name", fmt.Sprintf("%s is where Sesame receives email for %s. "+
			"Add %s and set up receiving there instead.", name, parent, parent))
	}
	return addIdentity(ctx, user, workspace, kind, name, region, false)
}

// Receive receives a verified domain's email at its in. sub-domain, which verifies like any domain. It returns an
// input error on field when something else in the AWS account already has that sub-domain.
func Receive(ctx context.Context, user *models.User, workspace *models.Workspace, domain *models.Identity, field string) (models.Identity, error) {
	if parent, ok := models.ReceivingParent(domain.Name); ok {
		return models.Identity{}, Invalid(field, domain.Name+" is already an in. sub-domain. Set up receiving on "+parent+" instead.")
	}
	name := models.ReceivingFor(domain.Name)
	identity, err := models.TakenIdentity(ctx, domain.AwsConnectionID, domain.Region, name)
	switch {
	case err == nil && identity.WorkspaceID == workspace.ID && identity.Receiving:
		return identity, EnableReceiving(ctx, &identity)
	case err == nil:
		return models.Identity{}, taken(field, identity.WorkspaceID == workspace.ID, name, domain.Region)
	case !db.IsNotFound(err):
		return models.Identity{}, err
	}
	if err := receivingFree(ctx, workspace, domain, name, field); err != nil {
		return models.Identity{}, err
	}
	if identity, err = addIdentity(ctx, user, workspace, models.DomainIdentity, name, domain.Region, true); err != nil {
		return identity, err
	}

	return identity, EnableReceiving(ctx, &identity)
}

// receivingFree refuses an in. sub-domain that is already in SES, or that a rule in the region's active rule set
// already receives for: either way it isn't Sesame's to take over, even for a domain it added itself.
func receivingFree(ctx context.Context, workspace *models.Workspace, domain *models.Identity, name, field string) error {
	driver, err := services.From(ctx).AWS()
	if err != nil {
		return err
	}
	found, err := driver.EmailIdentity(ctx, domain.Target(), name)
	if err != nil {
		return err
	}
	if found != nil {
		return Invalid(field, fmt.Sprintf("%s is already in SES in %s, so something else may receive its email. "+
			"Sesame only receives on an in. sub-domain it adds itself: remove %s from SES first if nothing uses it.", name, domain.Region, name))
	}

	region, err := model.Find[models.ConnectionRegion](ctx, domain.ConnectionRegionID)
	if err != nil {
		return err
	}
	ruleSet := ""
	if region.InboundRuleSet != nil {
		ruleSet = *region.InboundRuleSet
	} else if ruleSet, err = driver.ActiveRuleSet(ctx, domain.Target()); err != nil {
		return permissionsFirst(err, field)
	}
	if ruleSet == "" {
		return nil
	}
	rules, err := driver.ReceiptRules(ctx, domain.Target(), ruleSet)
	if err != nil {
		return permissionsFirst(err, field)
	}
	bucket, err := inboundBucketOf(ctx, &region)
	if err != nil {
		return err
	}
	subDomain := models.Identity{WorkspaceID: workspace.ID, Name: name}
	if err := workflows.ReceivingConflict(&subDomain, ruleSet, rules, bucket); err != nil {
		return Invalid(field, str.UpperFirst(err.Error())+".")
	}

	return nil
}

func inboundBucketOf(ctx context.Context, region *models.ConnectionRegion) (string, error) {
	if region.InboundBucket != nil {
		return *region.InboundBucket, nil
	}
	connection, err := model.Find[models.AwsConnection](ctx, region.AwsConnectionID)
	if err != nil || connection.AccountID == nil {
		return "", err
	}

	return workflows.InboundBucket(*connection.AccountID, region.Region), nil
}

// permissionsFirst asks an account whose Sesame stack can't read receipt rules yet to update it.
func permissionsFirst(err error, field string) error {
	if _, denied := errors.AsType[*aws.AccessDenied](err); denied {
		return Invalid(field, "Update Sesame's AWS permissions first, so it can check your SES receipt rules.")
	}

	return err
}

// EnableReceiving adds the receipt rule of a receiving sub-domain or a directly receiving domain, wiring its region
// first if it must.
func EnableReceiving(ctx context.Context, identity *models.Identity) error {
	enable := workflows.EnableReceiving{IdentityID: identity.ID}
	_, err := workflow.StartOnce(ctx, enable.Key(), enable)

	return err
}

// ExistingMail is the mail servers the domain already hands its email to: someone's mailbox, which receiving
// directly would cut off.
func ExistingMail(ctx context.Context, domain *models.Identity) ([]string, error) {
	expected := dns.InboundMxFor(domain.Name, domain.Region)
	answers, err := services.From(ctx).DNS.Lookup(ctx, expected.Type, domain.Name)
	if err != nil {
		return nil, err
	}

	return slices.DeleteFunc(answers, func(answer string) bool { return expected.SatisfiedBy([]string{answer}) }), nil
}

// ReceiveDirectly receives every address on the domain once its own MX points at SES.
func ReceiveDirectly(ctx context.Context, domain *models.Identity) error {
	mx := dns.InboundMxFor(domain.Name, domain.Region)
	err := db.Transaction(ctx, func(ctx context.Context) error {
		if err := model.Update(ctx, domain, db.Values{"receives_directly": true}); err != nil {
			return err
		}
		if err := deleteInboundMx(ctx, domain); err != nil {
			return err
		}

		record := models.NewDnsRecord(domain.ID, mx)

		return model.Create(ctx, &record)
	})
	if err != nil {
		return err
	}

	return EnableReceiving(ctx, domain)
}

// stopReceivingDirectly goes back to receiving through the in. sub-domain. The domain's MX is the customer's to
// change back.
func stopReceivingDirectly(ctx context.Context, domain *models.Identity) error {
	if err := removeReceiptRule(ctx, domain, "mode"); err != nil {
		return err
	}
	if err := deleteInboundMx(ctx, domain); err != nil {
		return err
	}

	return model.Update(ctx, domain, db.Values{"receives_directly": false})
}

func deleteInboundMx(ctx context.Context, domain *models.Identity) error {
	_, err := model.Related[models.DnsRecord](domain, "dns_records").WhereEq("purpose", dns.InboundMx).Delete(ctx)

	return err
}

// RetryReceiving tries receiving again where it failed for lack of permissions, once the stack grants them.
func RetryReceiving(ctx context.Context, connection *models.AwsConnection) error {
	if connection.Lacks(iam.ReceivingSince) {
		return nil
	}
	failed, err := connection.Regions().WhereEq("receiving_status", models.WiringFailed).Pluck[uuid.UUID](ctx, "id")
	if err != nil || len(failed) == 0 {
		return err
	}

	return enableReceivingForRegions(ctx, failed)
}

// FindDnsProviders looks again for the DNS host of the connection's unverified domains, since a stack update may
// have granted what the run's own lookup was denied.
func FindDnsProviders(ctx context.Context, connection *models.AwsConnection) error {
	if connection.Lacks(iam.DnsSetupSince) {
		return nil
	}
	unverified, err := model.Query[models.Identity]().
		WhereEq("aws_connection_id", connection.ID).
		WhereEq("kind", models.DomainIdentity).
		WhereEq("imported", false).
		WhereEq("receiving", false).
		WhereIn("status", []models.IdentityStatus{models.IdentityPending, models.IdentityVerifying}).
		WhereNull("dns_provider").
		Get(ctx)
	if err != nil || len(unverified) == 0 {
		return err
	}
	driver, err := services.From(ctx).AWS()
	if err != nil {
		return err
	}
	for _, identity := range unverified {
		if err := workflows.FindDnsProvider(ctx, &identity, driver); err != nil {
			return err
		}
	}

	return nil
}

func enableReceivingForRegions(ctx context.Context, regionIDs []uuid.UUID) error {
	receiving, err := model.Query[models.Identity]().
		WhereIn("connection_region_id", regionIDs).
		WhereGroup(func(q *model.Builder[models.Identity]) *model.Builder[models.Identity] {
			return q.WhereEq("receiving", true).OrWhereEq("receives_directly", true)
		}).
		Get(ctx)
	if err != nil {
		return err
	}
	for _, identity := range receiving {
		if err := EnableReceiving(ctx, &identity); err != nil {
			return err
		}
	}

	return nil
}

func addIdentity(ctx context.Context, user *models.User, workspace *models.Workspace, kind models.IdentityKind, name, region string, receiving bool) (models.Identity, error) {
	connectionRegion, err := workspace.Regions().WhereEq("region", region).First(ctx)
	if err != nil {
		return models.Identity{}, err
	}

	existing, err := models.TakenIdentity(ctx, connectionRegion.AwsConnectionID, region, name)
	switch {
	case err == nil:
		return models.Identity{}, taken("name", existing.WorkspaceID == workspace.ID, name, region)
	case !db.IsNotFound(err):
		return models.Identity{}, err
	}

	ses, err := services.From(ctx).AWS()
	if err != nil {
		return models.Identity{}, err
	}
	found, err := ses.EmailIdentity(ctx, aws.Target{Connection: connectionRegion.AwsConnectionID, Region: region}, name)
	if err != nil {
		return models.Identity{}, err
	}

	deadline, err := models.VerifyDeadline(ctx)
	if err != nil {
		return models.Identity{}, err
	}
	identity := models.Identity{
		WorkspaceID:        workspace.ID,
		ConnectionRegionID: connectionRegion.ID,
		AwsConnectionID:    connectionRegion.AwsConnectionID,
		Region:             region,
		Kind:               kind,
		Name:               name,
		Imported:           found != nil,
		Receiving:          receiving,
		Status:             models.IdentityPending,
		VerifyDeadlineAt:   deadline,
	}
	err = db.Transaction(ctx, func(ctx context.Context) error {
		if err := model.Create(ctx, &identity); err != nil {
			return err
		}
		_, err := models.Audit{
			ActorType:   models.ActorUser,
			ActorID:     &user.ID,
			Action:      "identity.added",
			WorkspaceID: &workspace.ID,
			TargetType:  "identity",
			TargetID:    identity.ID.String(),
			Summary:     map[string]any{"name": name, "kind": kind, "region": region},
		}.Record(ctx)

		return err
	})
	if err != nil {
		return identity, err
	}

	return identity, verifyIdentity(ctx, &identity)
}

func taken(field string, ours bool, name, region string) error {
	message := fmt.Sprintf("%s is already in use by another workspace in %s.", name, region)
	if ours {
		message = fmt.Sprintf("%s is already added in %s.", name, region)
	}
	return Invalid(field, message)
}

// verifyIdentity starts the identity's verification run, unless one is already going.
func verifyIdentity(ctx context.Context, identity *models.Identity) error {
	verify := workflows.VerifyIdentity{IdentityID: identity.ID}
	_, err := workflow.ClaimToken(workflows.CheckNow(identity.ID)).
		Attribute("identity_id", identity.ID.String()).
		StartOnce(ctx, verify.Key(), verify)

	return err
}

// RestartVerification gives a failed or stalled identity a fresh deadline and checks it from the start.
func RestartVerification(ctx context.Context, identity *models.Identity) error {
	deadline, err := models.VerifyDeadline(ctx)
	if err != nil {
		return err
	}
	err = model.Update(ctx, identity, db.Values{
		"status":             models.IdentityPending,
		"last_error":         nil,
		"check_attempts":     0,
		"next_check_at":      nil,
		"verify_deadline_at": deadline,
	})
	if err != nil {
		return err
	}

	return verifyIdentity(ctx, identity)
}

// ResendVerification sends a fresh verification link. SES can't resend one, but creating the identity again
// sends a new link. An imported identity is only checked again.
func ResendVerification(ctx context.Context, identity *models.Identity) error {
	if err := deleteFromSES(ctx, identity); err != nil {
		return err
	}
	if err := cancelVerifying(ctx, identity, "resending the verification email"); err != nil {
		return err
	}

	return RestartVerification(ctx, identity)
}

func cancelVerifying(ctx context.Context, identity *models.Identity, reason string) error {
	runs, err := workflow.From(ctx).Store().List(ctx, workflow.Filter{
		Workflow:   workflows.VerifyIdentity{}.WorkflowName(),
		Attributes: map[string]string{"identity_id": identity.ID.String()},
	})
	if err != nil {
		return err
	}
	for _, run := range runs {
		if !run.Status.Ended() {
			if _, err := workflow.Cancel(ctx, run.ID, reason); err != nil {
				return err
			}
		}
	}
	if waiting, found, err := workflow.WaitingFor(ctx, workflows.CheckNow(identity.ID)); err != nil {
		return err
	} else if found {
		if _, err := workflow.Cancel(ctx, waiting.ID, reason); err != nil {
			return err
		}
	}

	return nil
}

// StopReceiving takes back a domain's receiving, pending or set up: the in. sub-domain's receipt rule, the
// sub-domain in SES and in Sesame. Inboxes on the domain go first, since their email would stop arriving.
func StopReceiving(ctx context.Context, user *models.User, domain *models.Identity) error {
	inboxes, err := model.Query[models.Inbox]().WhereEq("identity_id", domain.ID).Count(ctx)
	if err != nil {
		return err
	}
	if inboxes > 0 {
		noun := str.Plural("inbox", inboxes)
		return Invalid("identity", fmt.Sprintf("%s has %d %s. Delete the %s first.", domain.Name, inboxes, noun, noun))
	}

	return deleteReceivingSubDomain(ctx, user, domain)
}

// receivingSubDomain is the domain's own in. sub-domain, or nil when it doesn't have one.
func receivingSubDomain(ctx context.Context, domain *models.Identity) (*models.Identity, error) {
	if domain.Kind != models.DomainIdentity || domain.Receiving {
		return nil, nil
	}
	subDomain, err := models.TakenIdentity(ctx, domain.AwsConnectionID, domain.Region, models.ReceivingFor(domain.Name))
	if db.IsNotFound(err) || err == nil && (!subDomain.Receiving || subDomain.WorkspaceID != domain.WorkspaceID) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	return &subDomain, nil
}

// deleteReceivingSubDomain deletes the domain's in. sub-domain, if it has one, the way DeleteIdentity deletes a
// domain: from AWS first, so a failure there leaves it in Sesame to try again.
func deleteReceivingSubDomain(ctx context.Context, user *models.User, domain *models.Identity) error {
	subDomain, err := receivingSubDomain(ctx, domain)
	if subDomain == nil || err != nil {
		return err
	}

	if err := removeReceiptRule(ctx, subDomain, "identity"); err != nil {
		return err
	}
	if err := cancelVerifying(ctx, subDomain, "receiving was stopped"); err != nil {
		return err
	}
	if err := deleteFromSES(ctx, subDomain); err != nil {
		return err
	}

	return db.Transaction(ctx, func(ctx context.Context) error {
		return deleteIdentityRecord(ctx, user, subDomain)
	})
}

func deleteIdentityRecord(ctx context.Context, user *models.User, identity *models.Identity) error {
	if err := model.Delete(ctx, identity); err != nil {
		return err
	}
	_, err := models.Audit{
		ActorType:   models.ActorUser,
		ActorID:     &user.ID,
		Action:      "identity.deleted",
		WorkspaceID: &identity.WorkspaceID,
		TargetType:  "identity",
		TargetID:    identity.ID.String(),
		Summary:     map[string]any{"name": identity.Name, "region": identity.Region},
	}.Record(ctx)

	return err
}

// deleteFromSES removes the identity from SES, unless it was imported: that one isn't Sesame's to delete.
func deleteFromSES(ctx context.Context, identity *models.Identity) error {
	if identity.Imported {
		return nil
	}
	ses, err := services.From(ctx).AWS()
	if err != nil {
		return err
	}

	return ses.DeleteEmailIdentity(ctx, identity.Target(), identity.Name)
}

// IdentityInUse refuses to delete a domain that still has inboxes: deleting it would take their conversations with it.
type IdentityInUse struct {
	Name          string
	Inboxes       int
	Conversations int
}

func (e *IdentityInUse) Error() string {
	return fmt.Sprintf("%s has %d %s and %d %s. Delete the %s first.", e.Name,
		e.Inboxes, str.Plural("inbox", e.Inboxes), e.Conversations, str.Plural("conversation", e.Conversations),
		str.Plural("inbox", e.Inboxes))
}

// DeleteIdentity removes an identity from SES first, so a failure there leaves it in Sesame to try again. Campaigns
// waiting to send from it are paused, in the same transaction as the delete and its audit record.
func DeleteIdentity(ctx context.Context, user *models.User, identity *models.Identity) error {
	inboxIDs, err := model.Query[models.Inbox]().WhereEq("identity_id", identity.ID).Pluck[uuid.UUID](ctx, "id")
	if err != nil {
		return err
	}
	if len(inboxIDs) > 0 {
		conversations, err := model.Query[models.Conversation]().WhereIn("inbox_id", inboxIDs).Count(ctx)
		if err != nil {
			return err
		}

		return &IdentityInUse{Name: identity.Name, Inboxes: len(inboxIDs), Conversations: conversations}
	}
	if identity.ReceivesDirectly {
		if err := removeReceiptRule(ctx, identity, "identity"); err != nil {
			return err
		}
	}
	if err := deleteReceivingSubDomain(ctx, user, identity); err != nil {
		return err
	}

	if err := deleteFromSES(ctx, identity); err != nil {
		return err
	}

	return db.Transaction(ctx, func(ctx context.Context) error {
		campaigns, err := models.CampaignsWaitingToSendFrom(identity.ID).Get(ctx)
		if err != nil {
			return err
		}
		for i := range campaigns {
			if _, err := PauseCampaign(ctx, &campaigns[i], user); err != nil {
				return err
			}
		}

		return deleteIdentityRecord(ctx, user, identity)
	})
}
