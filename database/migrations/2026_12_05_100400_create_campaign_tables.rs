use laravel::db::AnyTransaction;

pub async fn migrate(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .create("campaigns", |table| {
            table.uuid("id").primary();
            table.foreign_uuid("workspace_id").constrained().cascade_on_delete();
            table.string("name");
            table
                .enumeration("status", ["draft", "scheduled", "sending", "paused", "completed", "cancelled"])
                .default("draft");
            table.foreign_uuid("list_id").references("contact_lists");
            table.foreign_uuid("template_version_id").constrained();
            table.string("from_address").length(254);
            table.foreign_uuid("identity_id").nullable().constrained().null_on_delete();
            table.string("region").length(32);
            table.string("subject_override").length(998).nullable();
            table.timestamp("scheduled_at").nullable();
            table.double("rate").default(10);
            for count in ["total", "sent", "failed", "uncertain"] {
                table.integer(count).default(0);
            }
            table.timestamp("started_at").nullable();
            table.timestamp("completed_at").nullable();
            table.foreign_uuid("paused_by").nullable().references("users").null_on_delete();
            table.foreign_uuid("created_by").nullable().references("users").null_on_delete();
            table.timestamps();

            table.index("workspace_id");
            table.index(["status", "scheduled_at"]);
        })
        .await?;

    tx.schema()
        .create("campaign_recipients", |table| {
            table.uuid("id").primary();
            table.foreign_uuid("campaign_id").constrained().cascade_on_delete();
            table.foreign_uuid("workspace_id").constrained().cascade_on_delete();
            table.foreign_uuid("contact_id").constrained().cascade_on_delete();
            table.string("email").length(254);
            table
                .enumeration("status", ["queued", "sending", "sent", "failed", "uncertain", "skipped", "cancelled"])
                .default("queued");
            table.integer("attempts").default(0);
            table.timestamp("next_attempt_at").nullable();
            table.text("last_error").nullable();
            table.string("ses_message_id").nullable();
            table.timestamp("sent_at").nullable();
            table.timestamps();

            table.unique(["campaign_id", "contact_id"]);
            table.index(["campaign_id", "status", "next_attempt_at"]);
        })
        .await
        .map(drop)
}
