package models

import (
	"time"

	"uuid"

	"app/services/dns"
)

type DnsRecord struct {
	ID         uuid.UUID    `json:"id"`
	IdentityID uuid.UUID    `json:"identity_id"`
	Purpose    dns.Purpose  `json:"purpose"`
	RecordType dns.Type     `json:"record_type"`
	Host       string       `json:"host"`
	Value      string       `json:"value"`
	Priority   *int32       `json:"priority"`
	Status     RecordStatus `json:"status"`
	CheckedAt  *time.Time   `json:"checked_at"`

	Identity *Identity `json:"identity,omitzero" model:"belongs_to"`
}

type RecordStatus string

const (
	RecordPending  RecordStatus = "pending"
	RecordVerified RecordStatus = "verified"
	RecordFailed   RecordStatus = "failed"
)

func (r *DnsRecord) Expected() dns.Record {
	return dns.Record{Purpose: r.Purpose, Type: r.RecordType, Host: r.Host, Value: r.Value, Priority: r.Priority}
}
