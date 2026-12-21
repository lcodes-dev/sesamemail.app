package feature_test

import (
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"
	"go.laravel.com/workflowtest"

	"app/aws"
	"app/aws/fake"
	"app/models"
	"app/tests"
	"app/workflows"
)

func setUpReceiving(client *laraveltest.Client, user *models.User, workspace *models.Workspace, domain *models.Identity) *webtest.Response {
	return client.ActingAs(user).PostJSON("/w/"+workspace.Slug+"/identities/"+domain.ID.String()+"/receiving", nil)
}

// anotherSesamesRule is the rule another Sesame on the same AWS account keeps for in.acme.io: same name and
// bucket, but its own workspace's prefix.
func anotherSesamesRule() aws.ReceiptRule {
	return aws.ReceiptRule{
		Name:       "sesame-in-acme-io",
		Recipients: []string{"in.acme.io"},
		Bucket:     workflows.InboundBucket(fake.AccountID, "eu-west-1"),
		Prefix:     "0192d5c4-0000-7000-8000-000000000000/",
		TopicARN:   "arn:aws:sns:eu-west-1:" + fake.AccountID + ":sesame-inbound",
	}
}

func receivingSubDomains(client *laraveltest.Client) int {
	return must(model.Query[models.Identity]().WhereEq("receiving", true).Count(client.Context()))
}

func TestAnImportedDomainReceivesAtItsInSubDomain(t *testing.T) {
	client := tests.New(t)
	started := workflowtest.New(client)
	user, workspace := tests.Member(client, models.Owner)
	domain := tests.VerifiedDomain(client, &workspace, "acme.io")
	check(model.Update(client.Context(), &domain, db.Values{"imported": true}))

	setUpReceiving(client, &user, &workspace, &domain).AssertRedirect("/w/" + workspace.Slug + "/identities")

	subDomain := must(model.Query[models.Identity]().WhereEq("name", "in.acme.io").First(client.Context()))
	if !subDomain.Receiving || subDomain.Imported {
		t.Errorf("sub-domain receiving = %v, imported = %v", subDomain.Receiving, subDomain.Imported)
	}
	started.AssertStarted(func(w workflows.EnableReceiving) bool { return w.IdentityID == subDomain.ID })
}

func TestAnInSubDomainAlreadyInSESIsLeftAlone(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.Owner)
	domain := tests.VerifiedDomain(client, &workspace, "acme.io")
	must(tests.FakeAWS(client).CreateEmailIdentity(client.Context(), domain.Target(), "in.acme.io", ""))

	setUpReceiving(client, &user, &workspace, &domain).AssertInvalid("identity")

	if count := receivingSubDomains(client); count != 0 {
		t.Errorf("receiving sub-domains = %d; want none", count)
	}
}

func TestAnAccountsOwnRuleForTheInSubDomainBlocksReceiving(t *testing.T) {
	for name, rule := range map[string]aws.ReceiptRule{
		"the sub-domain":  {Name: "archive", Recipients: []string{"in.acme.io"}},
		"an address":      {Name: "archive", Recipients: []string{"Ops@in.acme.io"}},
		"all sub-domains": {Name: "archive", Recipients: []string{".acme.io"}},
		"same name":       anotherSesamesRule(),
	} {
		t.Run(name, func(t *testing.T) {
			client := tests.New(t)
			fake := tests.FakeAWS(client)
			fake.WithActiveRuleSet("eu-west-1", "existing")
			fake.WithReceiptRule("eu-west-1", "existing", rule)
			user, workspace := tests.Member(client, models.Owner)
			domain := tests.VerifiedDomain(client, &workspace, "acme.io")

			setUpReceiving(client, &user, &workspace, &domain).AssertInvalid("identity")

			if count := receivingSubDomains(client); count != 0 {
				t.Errorf("receiving sub-domains = %d; want none", count)
			}
		})
	}
}

func TestDisabledAndCatchAllRulesDontBlockReceiving(t *testing.T) {
	client := tests.New(t)
	fake := tests.FakeAWS(client)
	fake.WithActiveRuleSet("eu-west-1", "existing")
	fake.WithReceiptRule("eu-west-1", "existing", aws.ReceiptRule{Name: "everything"})
	fake.WithReceiptRule("eu-west-1", "existing", aws.ReceiptRule{Name: "old", Recipients: []string{"in.acme.io"}, Disabled: true})
	user, workspace := tests.Member(client, models.Owner)
	domain := tests.VerifiedDomain(client, &workspace, "acme.io")

	setUpReceiving(client, &user, &workspace, &domain).AssertRedirect("/w/" + workspace.Slug + "/identities")

	if count := receivingSubDomains(client); count != 1 {
		t.Errorf("receiving sub-domains = %d; want 1", count)
	}
}

func TestReceivingAsksForPermissionToReadRules(t *testing.T) {
	client := tests.New(t)
	fake := tests.FakeAWS(client)
	fake.WithActiveRuleSet("eu-west-1", "existing")
	fake.Deny("ses:DescribeReceiptRuleSet")
	user, workspace := tests.Member(client, models.Owner)
	domain := tests.VerifiedDomain(client, &workspace, "acme.io")

	setUpReceiving(client, &user, &workspace, &domain).AssertInvalid("identity")
}

func TestAnotherSesamesRuleOfTheSameNameIsNeverReplaced(t *testing.T) {
	client := tests.New(t)
	fake := tests.FakeAWS(client)
	_, workspace := tests.Member(client, models.Owner)
	receivingInbox(client, &workspace)
	subDomain := must(model.Query[models.Identity]().WhereEq("name", "in.acme.io").First(client.Context()))
	region := must(workspace.Regions().First(client.Context()))
	theirs := anotherSesamesRule()
	check(fake.PutReceiptRule(client.Context(), subDomain.Target(), *region.InboundRuleSet, theirs))

	workflowtest.Start(client, workflows.EnableReceiving{IdentityID: subDomain.ID}).AssertFailed()

	if rule, _ := fake.ReceiptRule("eu-west-1", workflows.RuleName(&subDomain)); rule.Prefix != theirs.Prefix {
		t.Errorf("the other Sesame's rule now stores under %s", rule.Prefix)
	}
}

func TestDeletingAnInboxLeavesAnotherSesamesRule(t *testing.T) {
	client := tests.New(t)
	fake := tests.FakeAWS(client)
	user, workspace := tests.Member(client, models.Owner)
	inbox := receivingInbox(client, &workspace)
	subDomain := must(model.Query[models.Identity]().WhereEq("name", "in.acme.io").First(client.Context()))
	region := must(workspace.Regions().First(client.Context()))
	check(fake.PutReceiptRule(client.Context(), subDomain.Target(), *region.InboundRuleSet, anotherSesamesRule()))

	client.ActingAs(&user).DeleteJSON(inboxPath(&workspace, &inbox), nil).AssertRedirect(inboxesPath(&workspace))

	if _, ok := fake.ReceiptRule("eu-west-1", workflows.RuleName(&subDomain)); !ok {
		t.Error("the other Sesame's rule was deleted")
	}
}

func TestAnImportedDomainNeverReceivesDirectly(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.Owner)
	inbox := receivingInbox(client, &workspace)
	domain := must(model.Find[models.Identity](client.Context(), inbox.IdentityID))
	check(model.Update(client.Context(), &domain, db.Values{"imported": true}))

	changeDelivery(client, &user, &workspace, &inbox, "direct").AssertInvalid("mode")

	if mx := inboundMxOf(client, &domain); len(mx) != 0 || must(model.Find[models.Identity](client.Context(), domain.ID)).ReceivesDirectly {
		t.Errorf("the imported domain was pointed at SES: %+v", mx)
	}
}

func TestInSubDomainsAreNeverAddedOrImportedAsDomains(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.Owner)
	domain := tests.VerifiedDomain(client, &workspace, "acme.io")
	must(tests.FakeAWS(client).CreateEmailIdentity(client.Context(), domain.Target(), "in.example.com", ""))

	client.ActingAs(&user).PostJSON("/w/"+workspace.Slug+"/identities", map[string]string{"name": "in.example.com", "region": "eu-west-1"}).
		AssertInvalid("name")

	if exists := must(model.Query[models.Identity]().WhereEq("name", "in.example.com").Exists(client.Context())); exists {
		t.Error("the in. sub-domain was imported")
	}
}

func TestAnInSubDomainImportedEarlierCantSetUpReceiving(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.Owner)
	subDomain := tests.VerifiedDomain(client, &workspace, "in.acme.io")
	check(model.Update(client.Context(), &subDomain, db.Values{"imported": true}))

	setUpReceiving(client, &user, &workspace, &subDomain).AssertInvalid("identity")

	if exists := must(model.Query[models.Identity]().WhereEq("name", "in.in.acme.io").Exists(client.Context())); exists {
		t.Error("in.in.acme.io was added")
	}
}
