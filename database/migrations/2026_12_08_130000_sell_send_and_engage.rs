use laravel::db::{self, AnyTransaction};

/// Billing never ran in production, so its table is rebuilt for the new plans rather than converted.
pub async fn migrate(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema().drop("billing_subscriptions").await?;

    tx.schema()
        .create("billing_subscriptions", |table| {
            table.uuid("id").primary();
            table.foreign_uuid("workspace_id").constrained().cascade_on_delete();
            table.enumeration("plan", ["send", "send_inbox", "send_marketing", "engage"]);
            table.enumeration("interval", ["monthly", "yearly"]);
            table.enumeration(
                "status",
                ["active", "trialing", "past_due", "unpaid", "paused", "scheduled_cancel", "canceled", "expired", "disputed"],
            );
            table.string("creem_subscription_id").nullable().unique();
            table.string("creem_customer_id").nullable();
            table.string("product_id");
            table.timestamp("current_period_start").nullable();
            table.timestamp("current_period_end").nullable();
            table.timestamp("past_due_since").nullable();
            table.timestamps();

            table.unique(["workspace_id"]);
        })
        .await?;

    tx.schema()
        .alter("workspaces", |table| {
            table.timestamp("trial_ends_at").nullable();
            table.timestamp("trial_reminded_at").nullable();
        })
        .await?;

    db::query!("UPDATE workspaces SET trial_ends_at = created_at + INTERVAL '7 days'")
        .statement()
        .await
        .map(drop)
}
