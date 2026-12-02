use laravel::db::AnyTransaction;

pub async fn migrate(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .create("aws_connections", |table| {
            table.uuid("id").primary();
            table.foreign_uuid("workspace_id").nullable().constrained().cascade_on_delete();
            table.boolean("serves_tenants").default(false);
            table.enumeration("credential_mode", ["workload", "static", "assume_role"]);
            table.string("role_arn").nullable();
            table.text("external_id").nullable();
            table.string("access_key_id").length(128).nullable();
            table.text("secret_access_key").nullable();
            table.string("account_id").length(12).nullable().unique();
            table.integer("credential_version").default(1);
            table.enumeration("status", ["pending", "ready", "degraded", "failed"]);
            table.text("last_error").nullable();
            table.timestamp("last_verified_at").nullable();
            table.timestamps();

            table.unique("workspace_id");
        })
        .await?;

    tx.schema()
        .create("connection_regions", |table| {
            table.uuid("id").primary();
            table.foreign_uuid("aws_connection_id").constrained().cascade_on_delete();
            table.string("region").length(32);
            table.enumeration("status", ["enabling", "sandbox", "review", "production", "failed"]);
            table.enumeration("wiring_status", ["pending", "ready", "failed"]);
            table.text("wiring_error").nullable();
            table.string("topic_arn").nullable();
            table.string("queue_url").nullable();
            table.string("queue_arn").nullable();
            table.string("subscription_arn").nullable();
            table.string("enforcement_status").length(16).nullable();
            table.boolean("sending_enabled").default(false);
            table.double("max_24h").default(0);
            table.double("max_rate").default(0);
            table.double("sent_24h").default(0);
            table.timestamp("quota_checked_at").nullable();
            table.string("pa_mail_type").length(16).nullable();
            table.string("pa_website_url").nullable();
            table.text("pa_use_case").nullable();
            table.string("pa_case_id").nullable();
            table.string("pa_review_status").length(16).nullable();
            table.timestamp("pa_requested_at").nullable();
            table.boolean("tenants_supported").nullable();
            table.timestamp("last_event_at").nullable();
            table.timestamps();

            table.unique(["aws_connection_id", "region"]);
        })
        .await?;

    tx.schema()
        .create("provision_steps", |table| {
            table.uuid("id").primary();
            table.string("subject_type").length(32);
            table.uuid("subject_id");
            table.string("label");
            table.enumeration("status", ["running", "ok", "failed"]);
            table.text("detail").nullable();
            table.timestamp("created_at");

            table.index(["subject_type", "subject_id"]);
        })
        .await
}
