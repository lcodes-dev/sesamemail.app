package actions

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"uuid"

	"app/models"
	"app/services"
	"app/workflows"
)

// DeleteInbox deletes the inbox and its conversations. When it was the domain's last inbox, Sesame stops receiving
// the domain's email first, by removing its receipt rule; adding an inbox again puts the rule back.
func DeleteInbox(ctx context.Context, inbox *models.Inbox) error {
	others, err := model.Query[models.Inbox]().WhereEq("identity_id", inbox.IdentityID).WhereNe("id", inbox.ID).Exists(ctx)
	if err != nil {
		return err
	}
	if !others {
		if err := stopReceiving(ctx, inbox.IdentityID); err != nil {
			return err
		}
	}

	return model.Delete(ctx, inbox)
}

// stopReceiving removes the receipt rule that brings the domain's email to Sesame: the domain's own when it
// receives directly, else its in. sub-domain's.
func stopReceiving(ctx context.Context, domainID uuid.UUID) error {
	domain, err := model.Find[models.Identity](ctx, domainID)
	if err != nil {
		return err
	}
	if domain.ReceivesDirectly {
		return removeReceiptRule(ctx, &domain)
	}
	subDomain, err := models.TakenIdentity(ctx, domain.AwsConnectionID, domain.Region, models.ReceivingFor(domain.Name))
	if db.IsNotFound(err) || err == nil && !subDomain.Receiving {
		return nil
	} else if err != nil {
		return err
	}

	return removeReceiptRule(ctx, &subDomain)
}

// removeReceiptRule deletes the identity's receipt rule from its region's rule set.
func removeReceiptRule(ctx context.Context, identity *models.Identity) error {
	region, err := model.Find[models.ConnectionRegion](ctx, identity.ConnectionRegionID)
	if err != nil || region.InboundRuleSet == nil {
		return err
	}
	driver, err := services.From(ctx).AWS()
	if err != nil {
		return err
	}

	return driver.DeleteReceiptRule(ctx, identity.Target(), *region.InboundRuleSet, workflows.RuleName(identity))
}
