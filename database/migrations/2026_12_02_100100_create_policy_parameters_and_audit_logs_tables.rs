use laravel::db::{self, AnyTransaction, values};
use serde_json::{Value, json};

pub async fn migrate(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .create("policy_parameters", |table| {
            table.string("key").length(64).primary();
            table.jsonb("value");
            table.text("description");
            table.timestamp("updated_at").nullable();
            table.foreign_uuid("updated_by").nullable().references("users").null_on_delete();
        })
        .await?;

    tx.schema()
        .create("audit_logs", |table| {
            table.uuid("id").primary();
            table.foreign_uuid("workspace_id").nullable().constrained().null_on_delete();
            table.enumeration("actor_type", ["user", "api_key", "token", "system", "platform_admin"]);
            table.uuid("actor_id").nullable();
            table.string("action");
            table.string("target_type").nullable();
            table.string("target_id").nullable();
            table.ip_address("ip").nullable();
            table.jsonb("summary");
            table.timestamp("created_at");

            table.index(["workspace_id", "created_at"]);
        })
        .await?;

    let rows: Vec<_> = defaults()
        .into_iter()
        .map(|(key, value, description)| values! { key: key, value: value, description: description })
        .collect();

    tx.scope(async |_| db::table("policy_parameters").insert(rows).await.map(drop))
        .await
}

fn defaults() -> Vec<(&'static str, Value, &'static str)> {
    vec![
        ("send.max_recipients", json!(50), "Recipients (to + cc + bcc) allowed in one API send"),
        ("send.max_bytes", json!(10_485_760), "Largest accepted API send payload, in bytes"),
        ("send.payload_ttl_seconds", json!(86_400), "How long an unsent message's content is kept"),
        ("send.stale_claim_seconds", json!(300), "A send claimed longer ago than this is marked uncertain"),
        ("send.max_throttle_retries", json!(5), "SES throttles tolerated before a send is rejected"),
        ("send.account_rate_fraction", json!(0.9), "Share of an account's SES rate Sesame uses"),
        ("aws.control_plane_rps", json!(0.8), "Non-send SES calls per second, per account and region"),
        ("aws.ses_price_per_1000_usd", json!(0.10), "SES price per 1,000 emails, for margin estimates"),
        ("tenant.starting_quota", json!(200), "Daily quota of a new tenant workspace"),
        ("tenant.max_quota_without_review", json!(10_000), "Daily quota above which a request needs explicit approval"),
        ("tenant.reputation_policy", json!("standard"), "SES reputation policy for new tenants"),
        ("tenant.signup_credits", json!(1000), "Credits granted to a new tenant workspace (SaaS)"),
        ("signup.mode", json!("open"), "Self-service signup: open or invite_only (SaaS)"),
        ("guardrail.enabled", json!(true), "Auto-pause workspaces with high bounce or complaint rates"),
        ("guardrail.applies_to_byo", json!(false), "Apply guardrails to BYO workspaces too"),
        ("guardrail.min_volume", json!(500), "Sends in 7 days before guardrails apply"),
        ("guardrail.bounce_rate_pause", json!(0.05), "7-day bounce rate that pauses a workspace"),
        ("guardrail.complaint_rate_pause", json!(0.001), "7-day complaint rate that pauses a workspace"),
        ("attention.bounce_rate", json!(0.03), "Bounce rate that flags a workspace for attention"),
        ("attention.complaint_rate", json!(0.0005), "Complaint rate that flags a workspace for attention"),
        ("identity.verify_deadline_hours", json!(72), "Hours before an unverified identity fails"),
        ("identity.ses_poll_hours", json!(6), "Hours between SES checks while DNS is not yet correct"),
        ("events.retention_days", json!(30), "Days email events are kept"),
        ("import.max_rows", json!(100_000), "Rows accepted in one contact import"),
        ("billing.grace_days", json!(7), "Days a past-due subscription keeps sending (SaaS)"),
    ]
}
