package models

import (
	"time"

	"uuid"
)

// TrackingDomain is the customer's own address for a region's tracked links, such as links.acme.com, in place of
// Amazon's awstrack.me.
type TrackingDomain struct {
	ID                 uuid.UUID      `json:"id"`
	WorkspaceID        uuid.UUID      `json:"-"`
	ConnectionRegionID uuid.UUID      `json:"-"`
	Host               string         `json:"host"`
	Status             TrackingStatus `json:"status"`
	CertificateARN     *string        `json:"-" db:"certificate_arn"`
	// CertificateHost and CertificateValue are the CNAME that proves the domain to AWS, which also renews the
	// certificate for as long as it stays.
	CertificateHost  *string `json:"certificate_host"`
	CertificateValue *string `json:"certificate_value"`
	DistributionID   *string `json:"-"`
	// DistributionHost is what Host's own CNAME points at.
	DistributionHost *string    `json:"distribution_host"`
	Error            *string    `json:"error"`
	CheckedAt        *time.Time `json:"checked_at"`
	StartedAt        time.Time  `json:"-"`
	CreatedAt        time.Time  `json:"-"`
	UpdatedAt        time.Time  `json:"-"`
}

type TrackingStatus string

const (
	// TrackingProving waits for AWS to see the certificate's CNAME.
	TrackingProving TrackingStatus = "proving"
	// TrackingPointing waits for Host to answer from the region's tracking servers.
	TrackingPointing TrackingStatus = "pointing"
	TrackingOn       TrackingStatus = "on"
	// TrackingOff domains still answer for emails already sent, and can be used again.
	TrackingOff TrackingStatus = "off"
)
