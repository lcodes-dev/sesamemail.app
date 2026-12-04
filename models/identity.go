package models

import (
	"context"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/model"
	"uuid"

	"app/services/aws"
)

type Identity struct {
	ID                uuid.UUID           `json:"id"`
	WorkspaceID       uuid.UUID           `json:"workspace_id"`
	WorkspaceRegionID uuid.UUID           `json:"workspace_region_id"`
	AwsConnectionID   uuid.UUID           `json:"aws_connection_id"`
	AccountID         *string             `json:"account_id"`
	Region            string              `json:"region"`
	Kind              IdentityKind        `json:"kind"`
	Name              string              `json:"name"`
	Status            IdentityStatus      `json:"status"`
	DkimStatus        *aws.DkimStatus     `json:"dkim_status"`
	MailFromDomain    *string             `json:"mail_from_domain"`
	MailFromStatus    *aws.MailFromStatus `json:"mail_from_status"`
	IdentityARN       *string             `json:"identity_arn" db:"identity_arn"`
	LastError         *string             `json:"last_error"`
	NextCheckAt       *time.Time          `json:"next_check_at"`
	CheckAttempts     int32               `json:"check_attempts" db:",default"`
	SesCheckedAt      *time.Time          `json:"ses_checked_at"`
	VerifyDeadlineAt  time.Time           `json:"verify_deadline_at"`
	VerifiedAt        *time.Time          `json:"verified_at"`
	CreatedAt         time.Time           `json:"created_at"`
	UpdatedAt         time.Time           `json:"updated_at"`

	Workspace       *Workspace       `json:"workspace,omitzero" model:"belongs_to"`
	WorkspaceRegion *WorkspaceRegion `json:"workspace_region,omitzero" model:"belongs_to"`
	DnsRecords      []DnsRecord      `json:"dns_records,omitzero" model:"has_many"`
	Senders         []Sender         `json:"senders,omitzero" model:"has_many"`
}

type IdentityKind string

const (
	DomainIdentity IdentityKind = "domain"
	EmailIdentity  IdentityKind = "email"
)

type IdentityStatus string

const (
	IdentityPending   IdentityStatus = "pending"
	IdentityVerifying IdentityStatus = "verifying"
	IdentityVerified  IdentityStatus = "verified"
	IdentityFailed    IdentityStatus = "failed"
)

// SendsAs keeps the verified identities that may send as address: the exact address, or its domain.
func SendsAs(address string) func(*model.Builder[Identity]) *model.Builder[Identity] {
	return func(q *model.Builder[Identity]) *model.Builder[Identity] {
		return q.WhereEq("status", IdentityVerified).WhereGroup(func(q *model.Builder[Identity]) *model.Builder[Identity] {
			return q.
				WhereGroup(func(q *model.Builder[Identity]) *model.Builder[Identity] {
					return q.WhereEq("kind", EmailIdentity).WhereEq("name", address)
				}).
				OrWhereGroup(func(q *model.Builder[Identity]) *model.Builder[Identity] {
					return q.WhereEq("kind", DomainIdentity).WhereEq("name", DomainOf(address))
				})
		})
	}
}

func (i *Identity) Target() aws.Target {
	return aws.Target{Connection: i.AwsConnectionID, Region: i.Region}
}

func (i *Identity) TenantResource() aws.TenantResource {
	return aws.TenantResource{Kind: aws.IdentityResource, Name: i.Name}
}

func VerifyDeadline(ctx context.Context) (time.Time, error) {
	hours, err := Policy[int](ctx, "identity.verify_deadline_hours")

	return date.Now(ctx).Add(time.Duration(hours) * time.Hour), err
}

func MailFromFor(domain string) string {
	return "mail." + domain
}

// TakenIdentity finds the identity by that name: SES identities are account-wide, so a name is taken per
// connection and region, whichever workspace added it.
func TakenIdentity(ctx context.Context, awsConnectionID uuid.UUID, region, name string) (Identity, error) {
	return model.Query[Identity]().
		WhereEq("aws_connection_id", awsConnectionID).
		WhereEq("region", region).
		WhereEq("name", name).
		First(ctx)
}

func DomainOf(address string) string {
	at := strings.LastIndex(address, "@")
	if at < 0 {
		return ""
	}

	return address[at+1:]
}
