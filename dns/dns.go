// Package dns knows which records a sending domain needs, and looks them up.
package dns

import (
	"context"
	"errors"
	"fmt"
	"net"
	"slices"
	"strings"

	"golang.org/x/net/publicsuffix"
)

type Purpose string

const (
	Dkim        Purpose = "dkim"
	MailFromMx  Purpose = "mail_from_mx"
	MailFromSpf Purpose = "mail_from_spf"
	Dmarc       Purpose = "dmarc"
	InboundMx   Purpose = "inbound_mx"
)

type Type string

const (
	A     Type = "A"
	CNAME Type = "CNAME"
	MX    Type = "MX"
	TXT   Type = "TXT"
)

// Record is a DNS record a domain needs before SES can verify it.
type Record struct {
	Purpose  Purpose
	Type     Type
	Host     string
	Value    string
	Priority *int32
}

func Expected(domain, region string, dkimTokens []string, dkimZone string) []Record {
	mailFrom := MailFrom(domain)

	var records []Record
	for _, token := range dkimTokens {
		records = append(records, Record{
			Purpose: Dkim,
			Type:    CNAME,
			Host:    token + "._domainkey." + domain,
			Value:   token + "." + dkimZone,
		})
	}

	return append(records,
		Record{
			Purpose:  MailFromMx,
			Type:     MX,
			Host:     mailFrom,
			Value:    "feedback-smtp." + region + ".amazonses.com",
			Priority: new(int32(10)),
		},
		Record{Purpose: MailFromSpf, Type: TXT, Host: mailFrom, Value: "v=spf1 include:amazonses.com ~all"},
		Record{Purpose: Dmarc, Type: TXT, Host: "_dmarc." + OrganizationalDomain(domain), Value: StarterDmarc},
	)
}

// StarterDmarc is the DMARC policy Sesame suggests: it only asks for nothing to be done with failing mail, which is
// all Gmail and Yahoo require, so a domain's other senders that don't align yet keep working. Tighten it to
// quarantine or reject once DMARC reports show everything aligns.
const StarterDmarc = "v=DMARC1; p=none"

// OrganizationalDomain is the registered domain of a host, such as acme.co.uk for news.acme.co.uk, where DMARC
// looks for a policy when the host has none of its own.
func OrganizationalDomain(domain string) string {
	if registered, err := publicsuffix.EffectiveTLDPlusOne(domain); err == nil {
		return registered
	}

	return domain
}

// HasDmarc says whether mail from the domain has a DMARC policy.
func HasDmarc(ctx context.Context, resolver Resolver, domain string) (bool, error) {
	policy, err := DmarcOf(ctx, resolver, domain)

	return policy != "", err
}

// DmarcOf is the DMARC policy for mail from the domain, its own or its organizational domain's, or "" without one.
func DmarcOf(ctx context.Context, resolver Resolver, domain string) (string, error) {
	for _, host := range slices.Compact([]string{domain, OrganizationalDomain(domain)}) {
		answers, err := resolver.Lookup(ctx, TXT, "_dmarc."+host)
		if err != nil {
			return "", err
		}
		for _, answer := range answers {
			if (Record{Purpose: Dmarc}).SatisfiedBy([]string{answer}) {
				return answer, nil
			}
		}
	}

	return "", nil
}

// InboundMxFor hands the domain's mail to SES in its region.
func InboundMxFor(domain, region string) Record {
	return Record{Purpose: InboundMx, Type: MX, Host: domain, Value: "inbound-smtp." + region + ".amazonaws.com", Priority: new(int32(10))}
}

// ForReceiving is what a receiving sub-domain needs: DKIM to prove it's yours, and an MX that hands its mail to SES.
func ForReceiving(domain, region string, dkimTokens []string, dkimZone string) []Record {
	records := []Record{InboundMxFor(domain, region)}
	for _, record := range Expected(domain, region, dkimTokens, dkimZone) {
		if record.Purpose == Dkim {
			records = append(records, record)
		}
	}

	return records
}

// SatisfiedBy matches SPF and DMARC on substance, not text: customers merge them with policies of their own.
func (r Record) SatisfiedBy(answers []string) bool {
	expected := normalize(r.Value)
	if r.Priority != nil {
		expected = fmt.Sprintf("%d %s", *r.Priority, expected)
	}

	for _, answer := range answers {
		answer = normalize(answer)

		switch r.Purpose {
		case Dkim, MailFromMx, InboundMx:
			if answer == expected {
				return true
			}
		case MailFromSpf:
			if strings.HasPrefix(answer, "v=spf1") && strings.Contains(answer, "include:amazonses.com") {
				return true
			}
		case Dmarc:
			if strings.HasPrefix(answer, "v=dmarc1") {
				return true
			}
		}
	}

	return false
}

func normalize(value string) string {
	return strings.ToLower(strings.TrimRight(strings.TrimSpace(value), "."))
}

// MailFrom is the custom MAIL FROM domain Sesame sets up for a sending domain.
func MailFrom(domain string) string {
	return "mail." + domain
}

// DomainOf is the domain part of an email address, or "" when it has none.
func DomainOf(address string) string {
	at := strings.LastIndex(address, "@")
	if at < 0 {
		return ""
	}

	return address[at+1:]
}

type Resolver interface {
	// Lookup is empty when nothing exists. MX answers read "<priority> <exchange>"; TXT answers join their strings.
	Lookup(ctx context.Context, recordType Type, host string) ([]string, error)
}

// System asks the machine's resolver. Go's resolver keeps no cache, so "Check DNS now" right after the customer
// publishes doesn't see a cached miss.
type System struct{}

func (System) Lookup(ctx context.Context, recordType Type, host string) ([]string, error) {
	var resolver net.Resolver
	var answers []string
	var err error

	switch recordType {
	case A:
		answers, err = resolver.LookupHost(ctx, host+".")
	case CNAME:
		var cname string
		if cname, err = resolver.LookupCNAME(ctx, host+"."); err == nil && normalize(cname) != normalize(host) {
			answers = []string{cname}
		}
	case MX:
		var records []*net.MX
		records, err = resolver.LookupMX(ctx, host+".")
		for _, record := range records {
			answers = append(answers, fmt.Sprintf("%d %s", record.Pref, record.Host))
		}
	case TXT:
		answers, err = resolver.LookupTXT(ctx, host+".")
	}

	if dnsErr, ok := errors.AsType[*net.DNSError](err); ok && dnsErr.IsNotFound {
		return nil, nil
	}

	return answers, err
}
