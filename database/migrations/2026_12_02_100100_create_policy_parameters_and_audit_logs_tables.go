package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

func createPolicyParametersAndAuditLogsTables(ctx context.Context) error {
	err := schema.Create(ctx, "policy_parameters", func(table *schema.Blueprint) {
		table.String("key").Length(64).Primary()
		table.JSONB("value")
		table.Text("description")
		table.Timestamp("updated_at").Nullable()
		table.ForeignUUID("updated_by").Nullable().References("users").NullOnDelete()
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "audit_logs", func(table *schema.Blueprint) {
		table.UUID("id").Primary()
		table.ForeignUUID("workspace_id").Nullable().Constrained().NullOnDelete()
		table.Enum("actor_type", "user", "api_key", "token", "system", "platform_admin")
		table.UUID("actor_id").Nullable()
		table.String("action")
		table.String("target_type").Nullable()
		table.String("target_id").Nullable()
		table.IPAddress("ip").Nullable()
		table.JSONB("summary")
		table.Timestamp("created_at")

		table.Index("workspace_id", "created_at")
	})
	if err != nil {
		return err
	}

	rows := make([]db.Values, len(policyDefaults))
	for i, parameter := range policyDefaults {
		rows[i] = db.Values{"key": parameter.key, "value": db.NewJSON(parameter.value), "description": parameter.description}
	}

	return db.Table("policy_parameters").Insert(ctx, rows...)
}

var policyDefaults = []struct {
	key         string
	value       any
	description string
}{
	{"send.max_recipients", 50, "Recipients (to + cc + bcc) allowed in one API send"},
	{"send.max_bytes", 10_485_760, "Largest accepted API send payload, in bytes"},
	{"send.payload_ttl_seconds", 86_400, "How long an unsent message's content is kept"},
	{"send.stale_claim_seconds", 300, "A send claimed longer ago than this is marked uncertain"},
	{"send.max_throttle_retries", 5, "SES throttles tolerated before a send is rejected"},
	{"send.account_rate_fraction", 0.9, "Share of an account's SES rate Sesame uses"},
	{"aws.control_plane_rps", 0.8, "Non-send SES calls per second, per account and region"},
	{"aws.ses_price_per_1000_usd", 0.10, "SES price per 1,000 emails, for margin estimates"},
	{"tenant.starting_quota", 200, "Daily quota of a new tenant workspace"},
	{"tenant.max_quota_without_review", 10_000, "Daily quota above which a request needs explicit approval"},
	{"tenant.reputation_policy", "standard", "SES reputation policy for new tenants"},
	{"tenant.signup_credits", 1000, "Credits granted to a new tenant workspace (SaaS)"},
	{"signup.mode", "open", "Self-service signup: open or invite_only (SaaS)"},
	{"guardrail.enabled", true, "Auto-pause workspaces with high bounce or complaint rates"},
	{"guardrail.applies_to_byo", false, "Apply guardrails to BYO workspaces too"},
	{"guardrail.min_volume", 500, "Sends in 7 days before guardrails apply"},
	{"guardrail.bounce_rate_pause", 0.05, "7-day bounce rate that pauses a workspace"},
	{"guardrail.complaint_rate_pause", 0.001, "7-day complaint rate that pauses a workspace"},
	{"attention.bounce_rate", 0.03, "Bounce rate that flags a workspace for attention"},
	{"attention.complaint_rate", 0.0005, "Complaint rate that flags a workspace for attention"},
	{"identity.verify_deadline_hours", 72, "Hours before an unverified identity fails"},
	{"identity.ses_poll_hours", 6, "Hours between SES checks while DNS is not yet correct"},
	{"events.retention_days", 30, "Days email events are kept"},
	{"import.max_rows", 100_000, "Rows accepted in one contact import"},
	{"billing.grace_days", 7, "Days a past-due subscription keeps sending (SaaS)"},
}
