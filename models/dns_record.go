package models

import (
	"fmt"
	"strings"
	"time"

	"uuid"
)

type DnsRecord struct {
	ID         uuid.UUID     `json:"id"`
	IdentityID uuid.UUID     `json:"identity_id"`
	Purpose    RecordPurpose `json:"purpose"`
	RecordType RecordType    `json:"record_type"`
	Host       string        `json:"host"`
	Value      string        `json:"value"`
	Priority   *int32        `json:"priority"`
	Status     RecordStatus  `json:"status"`
	CheckedAt  *time.Time    `json:"checked_at"`

	Identity *Identity `json:"identity,omitzero" model:"belongs_to"`
}

type RecordPurpose string

const (
	Dkim        RecordPurpose = "dkim"
	MailFromMx  RecordPurpose = "mail_from_mx"
	MailFromSpf RecordPurpose = "mail_from_spf"
	Dmarc       RecordPurpose = "dmarc"
)

type RecordType string

const (
	Cname RecordType = "CNAME"
	Mx    RecordType = "MX"
	Txt   RecordType = "TXT"
)

type RecordStatus string

const (
	RecordPending  RecordStatus = "pending"
	RecordVerified RecordStatus = "verified"
	RecordFailed   RecordStatus = "failed"
)

// ExpectedRecord is a DNS record a domain needs before SES can verify it.
type ExpectedRecord struct {
	Purpose    RecordPurpose
	RecordType RecordType
	Host       string
	Value      string
	Priority   *int32
}

func ExpectedRecordsFor(domain, region string, dkimTokens []string, dkimZone string) []ExpectedRecord {
	mailFrom := MailFromFor(domain)

	var records []ExpectedRecord
	for _, token := range dkimTokens {
		records = append(records, ExpectedRecord{
			Purpose:    Dkim,
			RecordType: Cname,
			Host:       token + "._domainkey." + domain,
			Value:      token + "." + dkimZone,
		})
	}

	return append(records,
		ExpectedRecord{
			Purpose:    MailFromMx,
			RecordType: Mx,
			Host:       mailFrom,
			Value:      "feedback-smtp." + region + ".amazonses.com",
			Priority:   new(int32(10)),
		},
		ExpectedRecord{
			Purpose:    MailFromSpf,
			RecordType: Txt,
			Host:       mailFrom,
			Value:      "v=spf1 include:amazonses.com ~all",
		},
		ExpectedRecord{
			Purpose:    Dmarc,
			RecordType: Txt,
			Host:       "_dmarc." + domain,
			Value:      "v=DMARC1; p=quarantine; rua=mailto:dmarc@" + domain,
		},
	)
}

// SatisfiedBy matches SPF and DMARC on substance, not text: customers merge them with policies of their own.
func (r ExpectedRecord) SatisfiedBy(answers []string) bool {
	expected := normalize(r.Value)
	if r.Priority != nil {
		expected = fmt.Sprintf("%d %s", *r.Priority, expected)
	}

	for _, answer := range answers {
		answer = normalize(answer)

		switch r.Purpose {
		case Dkim, MailFromMx:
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

func (r *DnsRecord) Expected() ExpectedRecord {
	return ExpectedRecord{Purpose: r.Purpose, RecordType: r.RecordType, Host: r.Host, Value: r.Value, Priority: r.Priority}
}
