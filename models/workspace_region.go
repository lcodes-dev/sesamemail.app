package models

import (
	"context"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"uuid"

	"app/services/aws"
)

type WorkspaceRegion struct {
	ID                 uuid.UUID             `json:"id"`
	WorkspaceID        uuid.UUID             `json:"workspace_id"`
	ConnectionRegionID uuid.UUID             `json:"connection_region_id"`
	Region             string                `json:"region"`
	Status             WorkspaceRegionStatus `json:"status"`
	ConfigSet          *string               `json:"config_set"`
	MktgConfigSet      *string               `json:"mktg_config_set"`
	SesTenantName      *string               `json:"ses_tenant_name"`
	SesTenantARN       *string               `json:"ses_tenant_arn" db:"ses_tenant_arn"`
	SesTenantAwsStatus *aws.TenantSending    `json:"ses_tenant_aws_status"`
	DailyQuota         *int32                `json:"daily_quota"`
	MaxRate            *float64              `json:"max_rate"`
	ProvisionError     *string               `json:"provision_error"`
	CreatedAt          time.Time             `json:"created_at"`
	UpdatedAt          time.Time             `json:"updated_at"`

	Workspace        *Workspace        `json:"workspace,omitzero" model:"belongs_to"`
	ConnectionRegion *ConnectionRegion `json:"connection_region,omitzero" model:"belongs_to"`
}

type WorkspaceRegionStatus string

const (
	WorkspaceRegionProvisioning WorkspaceRegionStatus = "provisioning"
	WorkspaceRegionActive       WorkspaceRegionStatus = "active"
	WorkspaceRegionReview       WorkspaceRegionStatus = "review"
	WorkspaceRegionFailed       WorkspaceRegionStatus = "failed"
)

// Sent24h counts the recipients admitted in the last 24 hours: quotas are a true rolling window, not a calendar day.
func (r *WorkspaceRegion) Sent24h(ctx context.Context) (int64, error) {
	return db.SelectOne[int64](ctx, `
		select coalesce(sum(to_count + cc_count + bcc_count), 0)::bigint from messages
		where workspace_region_id = ? and created_at >= ?`,
		r.ID, date.Now(ctx).Add(-24*time.Hour))
}

func (r *WorkspaceRegion) Subject() Subject {
	return Subject{Kind: "workspace_region", ID: r.ID}
}

// ActiveRegion accepts only the regions where the workspace has finished setting up.
func ActiveRegion(workspace *Workspace) model.ExistsRule[WorkspaceRegion] {
	return model.Exists[WorkspaceRegion]("region").
		Where("workspace_id", workspace.ID).
		Where("status", WorkspaceRegionActive)
}
