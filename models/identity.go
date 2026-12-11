package models

import (
	"context"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/model"
	"uuid"

	"app/aws"
	"app/dns"
)

type Identity struct {
	ID                 uuid.UUID    `json:"id"`
	WorkspaceID        uuid.UUID    `json:"workspace_id"`
	ConnectionRegionID uuid.UUID    `json:"connection_region_id"`
	AwsConnectionID    uuid.UUID    `json:"aws_connection_id"`
	AccountID          *string      `json:"account_id"`
	Region             string       `json:"region"`
	Kind               IdentityKind `json:"kind"`
	Name               string       `json:"name"`
	// Imported identities were in SES before Sesame: it sends from them but never changes or deletes them in AWS.
	Imported bool `json:"imported" db:",default"`
	// Receiving identities are the in. sub-domains Sesame receives a domain's email at.
	Receiving bool `json:"receiving" db:",default"`
	// ReceivesDirectly is a domain whose own MX points at SES, so every address on it reaches Sesame without an in.
	// sub-domain.
	ReceivesDirectly bool                `json:"receives_directly" db:",default"`
	Status           IdentityStatus      `json:"status"`
	DkimStatus       *aws.DkimStatus     `json:"dkim_status"`
	MailFromDomain   *string             `json:"mail_from_domain"`
	MailFromStatus   *aws.MailFromStatus `json:"mail_from_status"`
	IdentityARN      *string             `json:"identity_arn" db:"identity_arn"`
	LastError        *string             `json:"last_error"`
	NextCheckAt      *time.Time          `json:"next_check_at"`
	CheckAttempts    int32               `json:"check_attempts" db:",default"`
	SesCheckedAt     *time.Time          `json:"ses_checked_at"`
	VerifyDeadlineAt time.Time           `json:"verify_deadline_at"`
	VerifiedAt       *time.Time          `json:"verified_at"`
	CreatedAt        time.Time           `json:"created_at"`
	UpdatedAt        time.Time           `json:"updated_at"`

	Workspace        *Workspace        `json:"workspace,omitzero" model:"belongs_to"`
	ConnectionRegion *ConnectionRegion `json:"connection_region,omitzero" model:"belongs_to"`
	DnsRecords       []DnsRecord       `json:"dns_records,omitzero" model:"has_many"`
	Senders          []Sender          `json:"senders,omitzero" model:"has_many"`
	SendersCount     *int              `json:"senders_count,omitzero" model:"count"`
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
					return q.WhereEq("kind", DomainIdentity).WhereEq("name", dns.DomainOf(address))
				})
		})
	}
}

// SenderOption is something the workspace can send from: a domain with the addresses already in use there, or a
// single address.
type SenderOption struct {
	Kind      IdentityKind `json:"kind"`
	Name      string       `json:"name"`
	Addresses []string     `json:"addresses"`
	Verified  bool         `json:"verified"`
}

func SenderOptions(ctx context.Context, workspace *Workspace) ([]SenderOption, error) {
	identities, err := model.Related[Identity](workspace, "identities").WhereEq("receiving", false).With("senders").OrderBy("name").Get(ctx)
	if err != nil {
		return nil, err
	}

	options := make([]SenderOption, 0, len(identities))
	for _, identity := range identities {
		addresses := []string{identity.Name}
		if identity.Kind == DomainIdentity {
			addresses = []string{}
			for _, sender := range identity.Senders {
				addresses = append(addresses, sender.LocalPart+"@"+identity.Name)
			}
		}
		options = append(options, SenderOption{identity.Kind, identity.Name, addresses, identity.Status == IdentityVerified})
	}

	return options, nil
}

// ReceivingFor is where Sesame receives a domain's email: a sub-domain only Sesame uses, so the domain's own
// mail is untouched.
func ReceivingFor(domain string) string {
	return "in." + domain
}

// InboundDomain is where SES receives this domain's inbox email.
func (i *Identity) InboundDomain() string {
	if i.ReceivesDirectly {
		return i.Name
	}

	return ReceivingFor(i.Name)
}

// ReplyDomain is where answers to this domain's email come back. A directly receiving domain only gets them once
// its own MX points at SES: until then they'd bounce, so they keep coming through the in. sub-domain.
func (i *Identity) ReplyDomain(ctx context.Context) (string, error) {
	if !i.ReceivesDirectly {
		return ReceivingFor(i.Name), nil
	}
	ready, err := model.Related[DnsRecord](i, "dns_records").
		WhereEq("purpose", dns.InboundMx).WhereEq("status", RecordVerified).Exists(ctx)
	if err != nil || !ready {
		return ReceivingFor(i.Name), err
	}

	return i.Name, nil
}

func (i *Identity) Target() aws.Target {
	return aws.Target{Connection: i.AwsConnectionID, Region: i.Region}
}

func VerifyDeadline(ctx context.Context) (time.Time, error) {
	hours, err := Policy[int](ctx, "identity.verify_deadline_hours")

	return date.Now(ctx).Add(time.Duration(hours) * time.Hour), err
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

// Receiving is a domain's in. sub-domain, and the records that point its mail at SES.
type Receiving struct {
	ID      uuid.UUID      `json:"id"`
	Name    string         `json:"name"`
	Status  IdentityStatus `json:"status"`
	Records []DnsRecord    `json:"records"`
}

func ReceivingOf(ctx context.Context, subDomain *Identity) (Receiving, error) {
	records, err := model.Related[DnsRecord](subDomain, "dns_records").OrderByDesc("purpose").OrderBy("host").Get(ctx)

	return Receiving{subDomain.ID, subDomain.Name, subDomain.Status, records}, err
}

// ReceivingDomain is a verified domain of the workspace that an inbox's address can be at.
func ReceivingDomain(workspace *Workspace) model.ExistsRule[Identity] {
	return model.Exists[Identity]("id").
		Where("workspace_id", workspace.ID).
		Where("kind", DomainIdentity).
		Where("receiving", false).
		Where("status", IdentityVerified)
}
