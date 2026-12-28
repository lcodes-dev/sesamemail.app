package models

import "time"

// Provider runs the mailboxes of a domain. Each one judges senders on its own, so warm-up, pacing and reports are kept
// apart by provider.
type Provider string

const (
	Google        Provider = "google"
	Microsoft     Provider = "microsoft"
	Yahoo         Provider = "yahoo"
	Apple         Provider = "apple"
	Libero        Provider = "libero"
	GMX           Provider = "gmx"
	Orange        Provider = "orange"
	LaPoste       Provider = "laposte"
	TOnline       Provider = "t_online"
	OtherProvider Provider = "other"
)

// Providers are all of them, the biggest first.
var Providers = []Provider{Google, Microsoft, Yahoo, Apple, Libero, GMX, Orange, LaPoste, TOnline, OtherProvider}

// EmailDomain is what Sesame found out about the domain of an address it knows.
type EmailDomain struct {
	Domain   string    `json:"domain"`
	Provider *Provider `json:"provider"`
	// HasMX is false for a domain that receives no mail.
	HasMX      *bool      `json:"has_mx" db:"has_mx"`
	Disposable bool       `json:"disposable"`
	CheckedAt  *time.Time `json:"checked_at"`
	CreatedAt  time.Time  `json:"created_at"`
}
