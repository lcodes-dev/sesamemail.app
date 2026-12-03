use laravel::db::AnyTransaction;

pub async fn migrate(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .create("messages", |table| {
            table.uuid("id").primary();
            table.foreign_uuid("workspace_id").constrained().cascade_on_delete();
            table.foreign_uuid("workspace_region_id").constrained().cascade_on_delete();
            table.foreign_uuid("identity_id").nullable().constrained().null_on_delete();
            table.string("region").length(32);
            table.enumeration("source", ["api", "test", "system"]);
            table.foreign_uuid("api_key_id").nullable().constrained().null_on_delete();
            table.string("idempotency_key_digest").length(64).nullable();
            table.string("request_digest").length(64);
            table.string("from_address");
            table.integer("to_count");
            table.integer("cc_count");
            table.integer("bcc_count");
            table.string("recipients_preview");
            table.string("client_ref").nullable();
            table.enumeration("state", ["queued", "sending", "accepted", "rejected", "uncertain"]);
            table.string("state_reason").length(64).nullable();
            table.string("ses_message_id").nullable();
            table.integer("throttle_count").default(0);
            table.string("last_event").length(32).nullable();
            table.timestamp("last_event_at").nullable();
            table.timestamp("claimed_at").nullable();
            table.timestamp("terminal_at").nullable();
            table.timestamps();

            table.unique(["workspace_id", "idempotency_key_digest"]);
            table.index(["workspace_id", "created_at"]);
            table.index(["workspace_region_id", "created_at"]);
            table.index(["state", "updated_at"]);
        })
        .await?;

    tx.schema()
        .create("send_attempts", |table| {
            table.uuid("id").primary();
            table.foreign_uuid("message_id").constrained().cascade_on_delete();
            table.integer("ordinal");
            table.timestamp("started_at");
            table.timestamp("finished_at").nullable();
            table.enumeration("outcome", ["accepted", "rejected", "uncertain", "throttled"]).nullable();
            table.integer("http_status").nullable();
            table.string("aws_error_code").nullable();
            table.string("aws_request_id").nullable();
            table.string("ses_message_id").nullable();

            table.unique(["message_id", "ordinal"]);
        })
        .await?;

    tx.schema()
        .create("transient_payloads", |table| {
            table.foreign_uuid("message_id").primary().constrained().cascade_on_delete();
            table.text("content");
            table.timestamp("expires_at").index();
        })
        .await?;

    tx.schema()
        .create("suppressions", |table| {
            table.uuid("id").primary();
            table.foreign_uuid("workspace_id").constrained().cascade_on_delete();
            table.string("email");
            table.enumeration("reason", ["bounce", "complaint", "manual"]);
            table.string("source").nullable();
            table.foreign_uuid("created_by").nullable().references("users").null_on_delete();
            table.timestamp("created_at");

            table.unique(["workspace_id", "email"]);
        })
        .await?;

    tx.schema()
        .create("usage_daily", |table| {
            table.foreign_uuid("workspace_id").constrained().cascade_on_delete();
            table.string("region").length(32);
            table.date("day");
            table.enumeration(
                "metric",
                ["accepted", "sent", "delivered", "bounced", "complained", "opened", "clicked", "rejected"],
            );
            table.big_integer("count").default(0);

            table.primary(["workspace_id", "region", "day", "metric"]);
        })
        .await
}
