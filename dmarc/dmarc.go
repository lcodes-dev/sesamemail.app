package dmarc

import (
	"cmp"
	"context"
	"regexp"
	"slices"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"uuid"

	"app/dns"
	"app/email"
	"app/models"
	"app/services"
)

// LocalPart is the mailbox reports go to, on the domain where Sesame receives a customer's email.
const LocalPart = "dmarc-reports"

// IsReport says whether an address gets reports rather than email for an inbox.
func IsReport(recipient string) bool {
	return strings.HasPrefix(strings.ToLower(recipient), LocalPart+"@")
}

// Receive keeps the report an email brings, once. Anything else sent to the address, or a report about somebody
// else's domain, is dropped.
func Receive(ctx context.Context, workspaceID uuid.UUID, message *email.Parsed) error {
	report, err := Parse(message)
	if err != nil {
		return models.CountDrop(ctx, "inbound_malformed")
	}
	names, err := model.Query[models.Identity]().WhereEq("workspace_id", workspaceID).WhereEq("kind", models.DomainIdentity).Pluck[string](ctx, "name")
	if err != nil {
		return err
	}
	ours := slices.ContainsFunc(names, func(name string) bool {
		return dns.OrganizationalDomain(name) == dns.OrganizationalDomain(report.Domain)
	})
	if !ours {
		return models.CountDrop(ctx, "inbound_unknown_address")
	}
	report.WorkspaceID, report.CreatedAt = workspaceID, date.Now(ctx)
	_, _, err = model.FirstOrCreate[models.DmarcReport](ctx,
		db.Values{"workspace_id": workspaceID, "domain": report.Domain, "reporter": report.Reporter, "report_id": report.ReportID},
		db.Values{"began_at": report.BeganAt, "ended_at": report.EndedAt, "rows": report.Rows, "created_at": report.CreatedAt},
	)

	return err
}

// Domain is how a domain does in the last 30 days of reports, or how to start getting them.
type Domain struct {
	Name string `json:"name"`
	// Record is where the policy is, and Policy what it should say so that reports arrive.
	Record    string `json:"record"`
	Policy    string `json:"policy"`
	Published bool   `json:"published"`
	// Address is where its reports go, or "" while Sesame receives no email for it.
	Address string   `json:"address"`
	Total   int64    `json:"total"`
	Passed  int64    `json:"passed"`
	Sources []Source `json:"sources"`
}

type Source struct {
	Name   string `json:"name"`
	Total  int64  `json:"total"`
	Passed int64  `json:"passed"`
	// Sesame is mail sent through SES, where Sesame's is too.
	Sesame bool `json:"sesame"`
}

const (
	days        = 30
	mostSources = 10
)

// DomainsOf has one entry for each registered domain the workspace sends from, since that's where DMARC policies are.
func DomainsOf(ctx context.Context, workspace *models.Workspace) ([]Domain, error) {
	senders, err := model.Related[models.Identity](workspace, "identities").WhereEq("kind", models.DomainIdentity).
		WhereEq("status", models.IdentityVerified).OrderBy("name").Get(ctx)
	if err != nil {
		return nil, err
	}
	domains := []Domain{}
	for i := range senders {
		if senders[i].Receiving {
			continue
		}
		name := dns.OrganizationalDomain(senders[i].Name)
		if slices.ContainsFunc(domains, func(known Domain) bool { return known.Name == name }) {
			continue
		}
		domains = append(domains, Domain{Name: name, Record: "_dmarc." + name, Address: addressFor(senders, name), Sources: []Source{}})
	}
	for i := range domains {
		if err := domains[i].read(ctx, workspace.ID); err != nil {
			return nil, err
		}
	}

	return domains, nil
}

// addressFor is a report address on the same registered domain: providers only mail reports elsewhere with another
// DNS record that allows it.
func addressFor(identities []models.Identity, name string) string {
	for _, identity := range identities {
		if (identity.Receiving || identity.ReceivesDirectly) && dns.OrganizationalDomain(identity.Name) == name {
			return LocalPart + "@" + identity.Name
		}
	}

	return ""
}

func (d *Domain) read(ctx context.Context, workspaceID uuid.UUID) error {
	current, err := dns.DmarcOf(ctx, services.From(ctx).DNS, d.Name)
	if err != nil {
		// DNS that doesn't answer just now is no reason to hide the numbers.
		current = ""
	}
	if d.Address != "" {
		d.Policy = WithAddress(cmp.Or(current, dns.StarterDmarc), d.Address)
		d.Published = d.Policy == current
	}
	reports, err := model.Query[models.DmarcReport]().WhereEq("workspace_id", workspaceID).
		Where("ended_at", ">=", date.Now(ctx).AddDate(0, 0, -days)).
		WhereRaw("(domain = ? or domain like ?)", d.Name, "%."+models.LikePattern(d.Name)).Get(ctx)
	if err != nil {
		return err
	}
	bySource := map[string]*Source{}
	for _, report := range reports {
		for _, row := range report.Rows.V {
			source := bySource[row.Source]
			if source == nil {
				source = &Source{Name: row.Source, Sesame: row.Source == "amazonses.com"}
				bySource[row.Source] = source
			}
			source.Total += row.Count
			d.Total += row.Count
			if row.Passed {
				source.Passed += row.Count
				d.Passed += row.Count
			}
		}
	}
	for _, source := range bySource {
		d.Sources = append(d.Sources, *source)
	}
	slices.SortFunc(d.Sources, func(a, b Source) int { return cmp.Or(cmp.Compare(b.Total, a.Total), cmp.Compare(a.Name, b.Name)) })
	d.Sources = d.Sources[:min(len(d.Sources), mostSources)]

	return nil
}

var reportTag = regexp.MustCompile(`(?i)(^|;)(\s*rua\s*=\s*)([^;]*)`)

// WithAddress is the policy with the address among those that get its reports.
func WithAddress(policy, address string) string {
	if strings.Contains(strings.ToLower(policy), "mailto:"+strings.ToLower(address)) {
		return policy
	}
	if at := reportTag.FindStringSubmatchIndex(policy); at != nil {
		existing := strings.TrimSpace(policy[at[6]:at[7]])
		return policy[:at[6]] + existing + ",mailto:" + address + policy[at[7]:]
	}

	return strings.TrimRight(strings.TrimSpace(policy), "; ") + "; rua=mailto:" + address
}

// kept is how long reports stay, enough to compare with the same season last year.
const kept = 400

// Prune deletes old reports.
func Prune(ctx context.Context) error {
	_, err := model.Query[models.DmarcReport]().Where("ended_at", "<", date.Now(ctx).AddDate(0, 0, -kept)).Delete(ctx)

	return err
}
