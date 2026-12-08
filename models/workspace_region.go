package models

import (
	"time"

	"go.laravel.com/model"
	"uuid"
)

type WorkspaceRegion struct {
	ID                 uuid.UUID             `json:"id"`
	WorkspaceID        uuid.UUID             `json:"workspace_id"`
	ConnectionRegionID uuid.UUID             `json:"connection_region_id"`
	Region             string                `json:"region"`
	Status             WorkspaceRegionStatus `json:"status"`
	ConfigSet          *string               `json:"config_set"`
	MktgConfigSet      *string               `json:"mktg_config_set"`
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

func (r *WorkspaceRegion) Subject() Subject {
	return Subject{Kind: "workspace_region", ID: r.ID}
}

// ActiveRegion accepts only the regions where the workspace has finished setting up.
func ActiveRegion(workspace *Workspace) model.ExistsRule[WorkspaceRegion] {
	return model.Exists[WorkspaceRegion]("region").
		Where("workspace_id", workspace.ID).
		Where("status", WorkspaceRegionActive)
}
