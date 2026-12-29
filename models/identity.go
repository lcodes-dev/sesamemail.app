package models

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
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
	LastError        *string             `json:"last_error"`
	// DnsProvider names the domain's DNS host when it can publish Sesame's records itself once the owner approves.
	DnsProvider       *string    `json:"dns_provider"`
	DnsSetupStartedAt *time.Time `json:"dns_setup_started_at"`
	// DnsFoundAt is when Sesame first saw the DKIM records in DNS, while SES may not have seen them yet.
	DnsFoundAt       *time.Time `json:"dns_found_at"`
	NextCheckAt      *time.Time `json:"next_check_at"`
	CheckAttempts    int32      `json:"check_attempts" db:",default"`
	SesCheckedAt     *time.Time `json:"ses_checked_at"`
	VerifyDeadlineAt time.Time  `json:"verify_deadline_at"`
	VerifiedAt       *time.Time `json:"verified_at"`
	// Pace is how fast its campaigns grow, or nil until someone chose it. Custom paces keep their numbers in CustomPace.
	Pace       *PaceName      `json:"pace"`
	CustomPace *db.JSON[Pace] `json:"custom_pace"`
	CreatedAt  time.Time      `json:"created_at"`
	UpdatedAt  time.Time      `json:"updated_at"`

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

// VerifiedSender accepts an address covered by a verified identity of the workspace.
func VerifiedSender(workspace *Workspace) validation.Rule {
	return rule.Func(func(ctx context.Context, field validation.Field) error {
		address := field.String()
		verified, err := model.Related[Identity](workspace, "identities").Scope(SendsAs(strings.ToLower(address))).Exists(ctx)
		if err != nil {
			return err
		}
		if !verified {
			return field.Fail(address + " isn't a verified sender of this workspace.")
		}

		return nil
	})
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

// ReceivingParent returns the parent domain when name is an in. receiving sub-domain: where a Sesame receives its
// parent's email, never a domain to send from or to import.
func ReceivingParent(name string) (string, bool) {
	if strings.Contains(name, "@") {
		return "", false
	}
	if len(name) > 3 && strings.EqualFold(name[:3], "in.") {
		return name[3:], true
	}

	return "", false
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
	hours, err := Policy[int](ctx, PolicyIdentityVerifyDeadlineHours)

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

// Receiving is where a domain's email reaches SES, its in. sub-domain or the domain itself, and the records that
// point it there.
type Receiving struct {
	ID      uuid.UUID      `json:"id"`
	Name    string         `json:"name"`
	Status  IdentityStatus `json:"status"`
	Records []DnsRecord    `json:"records"`
}

func receivingOf(ctx context.Context, subDomain *Identity) (Receiving, error) {
	records, err := model.Related[DnsRecord](subDomain, "dns_records").OrderByDesc("purpose").OrderBy("host").Get(ctx)

	return Receiving{subDomain.ID, subDomain.Name, subDomain.Status, records}, err
}

// ReceivingByDomain returns each receiving sub-domain keyed by its parent domain's ID, loading all of their DNS
// records in one query.
func ReceivingByDomain(ctx context.Context, identities []Identity) (map[uuid.UUID]Receiving, error) {
	type domainKey struct {
		region string
		name   string
	}
	domains := map[domainKey]uuid.UUID{}
	for _, identity := range identities {
		if !identity.Receiving {
			domains[domainKey{identity.Region, ReceivingFor(identity.Name)}] = identity.ID
		}
	}

	type match struct {
		domainID  uuid.UUID
		subDomain Identity
	}
	var matches []match
	var subDomainIDs []uuid.UUID
	for _, identity := range identities {
		if !identity.Receiving {
			continue
		}
		domainID, ok := domains[domainKey{identity.Region, identity.Name}]
		if !ok {
			continue
		}
		matches = append(matches, match{domainID: domainID, subDomain: identity})
		subDomainIDs = append(subDomainIDs, identity.ID)
	}
	found := map[uuid.UUID]Receiving{}
	if len(matches) == 0 {
		return found, nil
	}

	records, err := model.Query[DnsRecord]().
		WhereIn("identity_id", subDomainIDs).
		OrderByDesc("purpose").
		OrderBy("host").
		Get(ctx)
	if err != nil {
		return nil, err
	}
	recordsByIdentity := map[uuid.UUID][]DnsRecord{}
	for _, record := range records {
		recordsByIdentity[record.IdentityID] = append(recordsByIdentity[record.IdentityID], record)
	}
	for _, m := range matches {
		recs := recordsByIdentity[m.subDomain.ID]
		if recs == nil {
			recs = []DnsRecord{}
		}
		found[m.domainID] = Receiving{
			ID:      m.subDomain.ID,
			Name:    m.subDomain.Name,
			Status:  m.subDomain.Status,
			Records: recs,
		}
	}

	return found, nil
}

// Address is one address the workspace uses: an address identity, a named sender at a domain, or an inbox.
type Address struct {
	Address string `json:"address"`
	// IdentityID is the identity it sends through: itself, or its domain.
	IdentityID uuid.UUID      `json:"identity_id"`
	Kind       IdentityKind   `json:"kind"`
	Region     string         `json:"region"`
	Status     IdentityStatus `json:"status"`
	Imported   bool           `json:"imported"`
	Sent       *int64         `json:"sent"`
	Inbox      *InboxLink     `json:"inbox"`
}

type InboxLink struct {
	ID         uuid.UUID `json:"id"`
	Name       string    `json:"name"`
	ForwardsTo *string   `json:"forwards_to"`
}

// AddressesOf lists every address the workspace uses: email identities, named senders on domains, and inboxes.
func AddressesOf(ctx context.Context, workspace *Workspace, identities []Identity, sent map[uuid.UUID]int64) ([]Address, error) {
	domains := map[uuid.UUID]Identity{}
	addresses := []Address{}
	for _, identity := range identities {
		switch {
		case identity.Kind == DomainIdentity && !identity.Receiving:
			domains[identity.ID] = identity
		case identity.Kind == EmailIdentity:
			addresses = append(addresses, Address{
				Address:    identity.Name,
				IdentityID: identity.ID,
				Kind:       EmailIdentity,
				Region:     identity.Region,
				Status:     identity.Status,
				Imported:   identity.Imported,
				Sent:       new(sent[identity.ID]),
			})
		}
	}
	senders, err := model.Query[Sender]().WhereEq("workspace_id", workspace.ID).Get(ctx)
	if err != nil {
		return nil, err
	}
	for _, sender := range senders {
		if domain, ok := domains[sender.IdentityID]; ok {
			addresses = append(addresses, addressAtDomain(&domain, sender.LocalPart))
		}
	}
	inboxes, err := model.Related[Inbox](workspace, "inboxes").OrderBy("name").Get(ctx)
	if err != nil {
		return nil, err
	}
	for _, inbox := range inboxes {
		domain, ok := domains[inbox.IdentityID]
		if !ok {
			continue
		}
		link := &InboxLink{ID: inbox.ID, Name: inbox.Name}
		if inbox.Forwarded {
			link.ForwardsTo = new(inbox.ReceivingAddress(&domain))
		}
		at := inbox.Address(domain.Name)
		if i := slices.IndexFunc(addresses, func(row Address) bool { return row.Address == at }); i >= 0 {
			addresses[i].Inbox = link
		} else {
			row := addressAtDomain(&domain, inbox.LocalPart)
			row.Inbox = link
			addresses = append(addresses, row)
		}
	}
	slices.SortFunc(addresses, func(a, b Address) int {
		return cmp.Or(cmp.Compare(boolRank(a.Inbox == nil), boolRank(b.Inbox == nil)), cmp.Compare(a.Address, b.Address))
	})

	return addresses, nil
}

func addressAtDomain(domain *Identity, localPart string) Address {
	return Address{
		Address:    localPart + "@" + domain.Name,
		IdentityID: domain.ID,
		Kind:       DomainIdentity,
		Region:     domain.Region,
		Status:     domain.Status,
		Imported:   domain.Imported,
	}
}

func boolRank(b bool) int {
	if b {
		return 1
	}

	return 0
}

// VerifiedSendingDomains keeps verified top-level domains (excluding in. receiving sub-domains).
func VerifiedSendingDomains(q *model.Builder[Identity]) *model.Builder[Identity] {
	return q.WhereEq("kind", DomainIdentity).WhereEq("receiving", false).WhereEq("status", IdentityVerified)
}

// ReceivingDomain is a verified domain of the workspace that an inbox's address can be at.
func ReceivingDomain(workspace *Workspace) model.ExistsRule[Identity] {
	return model.Exists[Identity]("id").
		Where("workspace_id", workspace.ID).
		Where("kind", DomainIdentity).
		Where("receiving", false).
		Where("status", IdentityVerified)
}
