use laravel::db::AnyTransaction;

pub async fn migrate(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .create("inbound_receipts", |table| {
            table.string("sns_message_id").primary();
            table.foreign_uuid("connection_region_id").constrained().cascade_on_delete();
            table.timestamp("received_at").index();
        })
        .await?;

    tx.schema()
        .create("email_events", |table| {
            table.uuid("id").primary();
            table.foreign_uuid("workspace_id").constrained().cascade_on_delete();
            table.string("region").length(32);
            table.foreign_uuid("message_id").nullable().constrained().null_on_delete();
            table.uuid("campaign_id").nullable();
            table.uuid("campaign_recipient_id").nullable();
            table.enumeration("stream", ["transactional", "marketing", "external"]);
            table.enumeration(
                "event_type",
                [
                    "send",
                    "reject",
                    "bounce",
                    "complaint",
                    "delivery",
                    "delivery_delay",
                    "open",
                    "click",
                    "rendering_failure",
                    "subscription",
                ],
            );
            table.string("subtype").length(64).nullable();
            table.string("recipient");
            table.string("ses_message_id");
            table.text("detail").nullable();
            table.string("client_ref").nullable();
            table.jsonb("payload");
            table.timestamp("occurred_at");
            table.timestamp("received_at");

            table.index(["workspace_id", "occurred_at", "id"]);
            table.index("message_id");
        })
        .await?;

    tx.schema()
        .create("ingest_drops", |table| {
            table.date("day");
            table.enumeration("reason", ["unregistered_source", "unregistered_config_set", "malformed"]);
            table.big_integer("count").default(0);

            table.primary(["day", "reason"]);
        })
        .await?;

    tx.schema()
        .alter("messages", |table| {
            table.index("ses_message_id");
        })
        .await
}
