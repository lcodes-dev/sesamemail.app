use laravel::db::AnyTransaction;

pub async fn migrate(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .create("billing_subscriptions", |table| {
            table.uuid("id").primary();
            table.foreign_uuid("workspace_id").constrained().cascade_on_delete();
            table.enumeration("plan", ["own_aws", "managed"]);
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
        .create("billing_events", |table| {
            table.string("id").primary();
            table.string("event_type").length(64);
            table.timestamp("received_at");
        })
        .await?;

    tx.schema()
        .create("usage_records", |table| {
            table.uuid("id").primary();
            table.foreign_uuid("workspace_id").constrained().cascade_on_delete();
            table.uuid("reference").unique();
            table.integer("emails");
            table.uuid("report_id").nullable().index();
            table.timestamp("reported_at").nullable();
            table.timestamp("created_at");

            table.index(["workspace_id", "created_at"]);
        })
        .await
}
