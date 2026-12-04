package models

import (
	"net/netip"
	"time"

	"uuid"
)

type OperatorAcceptance struct {
	ID               uuid.UUID   `json:"id"`
	UserID           uuid.UUID   `json:"user_id"`
	AwsConnectionID  uuid.UUID   `json:"aws_connection_id"`
	StatementVersion string      `json:"statement_version"`
	IP               *netip.Addr `json:"ip"`
	AcceptedAt       time.Time   `json:"accepted_at"`

	User          *User          `json:"user,omitzero" model:"belongs_to"`
	AwsConnection *AwsConnection `json:"aws_connection,omitzero" model:"belongs_to"`
}

// OperatorStatementVersion must change whenever the wording does, so every acceptance records the text it agreed to.
const OperatorStatementVersion = "2026-12-04"

var OperatorStatement = []string{
	"You are responsible for how your tenants use this AWS account, and you must suspend any tenant that breaks the AWS Acceptable Use Policy.",
	"When AWS sends an abuse notice, you have two business days to remove the content or stop the sending it names.",
	"AWS is not the sender of these emails: you and your tenants are, including under laws such as CAN-SPAM.",
	"Tenants may only send from domains and addresses they control and have verified.",
	"Poor bounce or complaint rates from any tenant can get the whole account paused by AWS, so keep guardrails on and act on what they flag.",
	"Reselling AWS services may conflict with the AWS Customer Agreement. Get legal advice before charging for tenant sending.",
}
