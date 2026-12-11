package actions

import (
	"context"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/workflow"

	"app/aws"
	"app/models"
	"app/workflows"
)

// ProductionAccessDraft is a first version of the request, written from the workspace's verified domain and what it already sends.
type ProductionAccessDraft struct {
	MailType aws.MailType `json:"mail_type"`
	Domain   *string      `json:"domain"`
	UseCase  string       `json:"use_case"`
}

func DraftProductionAccess(ctx context.Context, workspace *models.Workspace) (ProductionAccessDraft, error) {
	domains, err := model.Related[models.Identity](workspace, "identities").
		WhereEq("kind", models.DomainIdentity).
		WhereEq("status", models.IdentityVerified).
		OrderBy("created_at").
		Limit(1).
		Pluck[string](ctx, "name")
	if err != nil {
		return ProductionAccessDraft{}, err
	}
	transactional, err := model.Related[models.Message](workspace, "messages").WhereEq("source", models.FromAPI).Exists(ctx)
	if err != nil {
		return ProductionAccessDraft{}, err
	}
	marketing, err := model.Related[models.Campaign](workspace, "campaigns").Exists(ctx)
	if err != nil {
		return ProductionAccessDraft{}, err
	}

	draft := ProductionAccessDraft{MailType: aws.Transactional}
	switch {
	case transactional && marketing:
		draft.MailType = aws.Both
	case marketing:
		draft.MailType = aws.Marketing
	}
	from := ""
	if len(domains) > 0 {
		draft.Domain = &domains[0]
		from = " from " + domains[0]
	}

	useCase := []string{workspace.Name + " sends transactional email" + from + ", such as receipts and password resets, triggered by customers' own actions in our app."}
	if draft.MailType == aws.Marketing {
		useCase[0] = workspace.Name + " sends marketing email" + from + "."
	}
	if draft.MailType != aws.Transactional {
		useCase = append(useCase, "Campaigns go to lists where every contact opted in, with a one-click unsubscribe in each email.")
	}
	useCase = append(useCase, "Bounces and complaints come back through SES notifications, and Sesame stops sending to those addresses automatically.")
	draft.UseCase = strings.Join(useCase, " ")

	return draft, nil
}

// RequestProductionAccess asks AWS to take the region out of the sandbox, puts the region in review and records who
// asked, all or nothing.
func RequestProductionAccess(ctx context.Context, workspace *models.Workspace, connection *models.AwsConnection, region *models.ConnectionRegion, request aws.ProductionAccessRequest, ip string) error {
	run := workflows.RequestProductionAccess{
		ConnectionRegionID: region.ID,
		CredentialVersion:  connection.CredentialVersion,
		Request:            &request,
	}

	return db.Transaction(ctx, func(ctx context.Context) error {
		err := model.Update(ctx, region, db.Values{
			"status":           models.RegionReview,
			"pa_mail_type":     request.MailType,
			"pa_website_url":   request.WebsiteURL,
			"pa_use_case":      request.UseCase,
			"pa_review_status": aws.ReviewPending,
			"pa_case_id":       nil,
			"pa_requested_at":  date.Now(ctx),
		})
		if err != nil {
			return err
		}
		_, err = models.Audit{
			ActorType:   models.ActorUser,
			ActorID:     &models.CurrentUser(ctx).ID,
			Action:      "production_access.requested",
			WorkspaceID: &workspace.ID,
			TargetType:  "connection_region",
			TargetID:    region.ID.String(),
			IP:          ip,
			Summary:     map[string]any{"region": region.Region, "mail_type": request.MailType},
		}.Record(ctx)
		if err != nil {
			return err
		}
		_, err = workflow.StartOnce(ctx, run.Key(), run)

		return err
	})
}
