use laravel::db::AnyTransaction;

pub async fn migrate(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .create("webhook_endpoints", |table| {
            table.uuid("id").primary();
            table.foreign_uuid("workspace_id").constrained().cascade_on_delete();
            table.string("url").length(2048);
            table.jsonb("event_types");
            table.boolean("enabled").default(true);
            table.timestamps();

            table.index("workspace_id");
        })
        .await?;

    tx.schema()
        .create("webhook_secrets", |table| {
            table.foreign_uuid("workspace_id").primary().constrained().cascade_on_delete();
            table.text("secret");
            table.text("previous_secret").nullable();
            table.timestamp("previous_expires_at").nullable();
            table.timestamp("rotated_at").nullable();
        })
        .await?;

    tx.schema()
        .create("webhook_deliveries", |table| {
            table.uuid("id").primary();
            table.foreign_uuid("workspace_id").constrained().cascade_on_delete();
            table.foreign_uuid("endpoint_id").references("webhook_endpoints").cascade_on_delete();
            table.uuid("event_id").nullable();
            table.string("event_type").length(64);
            table.jsonb("payload");
            table.enumeration("status", ["pending", "delivered", "failed"]);
            table.integer("attempts").default(0);
            table.integer("response_code").nullable();
            table.integer("duration_ms").nullable();
            table.text("last_error").nullable();
            table.timestamp("next_attempt_at").nullable();
            table.timestamp("created_at").index();
            table.timestamp("delivered_at").nullable();

            table.index(["endpoint_id", "created_at"]);
        })
        .await
}
