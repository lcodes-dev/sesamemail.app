use laravel::db::AnyTransaction;

pub async fn migrate(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .create("identities", |table| {
            table.uuid("id").primary();
            table.foreign_uuid("workspace_id").constrained().cascade_on_delete();
            table.foreign_uuid("workspace_region_id").constrained().cascade_on_delete();
            table.foreign_uuid("aws_connection_id").constrained().cascade_on_delete();
            table.string("account_id").length(12).nullable();
            table.string("region").length(32);
            table.enumeration("kind", ["domain", "email"]);
            table.string("name");
            table.enumeration("status", ["pending", "verifying", "verified", "failed"]);
            table.string("dkim_status").length(32).nullable();
            table.string("mail_from_domain").nullable();
            table.string("mail_from_status").length(32).nullable();
            table.string("identity_arn").nullable();
            table.text("last_error").nullable();
            table.timestamp("next_check_at").nullable();
            table.integer("check_attempts").default(0);
            table.timestamp("ses_checked_at").nullable();
            table.timestamp("verify_deadline_at");
            table.timestamp("verified_at").nullable();
            table.timestamps();

            table.unique(["aws_connection_id", "region", "name"]);
            table.index("workspace_id");
        })
        .await?;

    tx.schema()
        .create("dns_records", |table| {
            table.uuid("id").primary();
            table.foreign_uuid("identity_id").constrained().cascade_on_delete();
            table.enumeration("purpose", ["dkim", "mail_from_mx", "mail_from_spf", "dmarc"]);
            table.enumeration("record_type", ["CNAME", "MX", "TXT"]);
            table.string("host");
            table.text("value");
            table.integer("priority").nullable();
            table.enumeration("status", ["pending", "verified", "failed"]);
            table.timestamp("checked_at").nullable();

            table.unique(["identity_id", "purpose", "host"]);
        })
        .await?;

    tx.schema()
        .create("senders", |table| {
            table.uuid("id").primary();
            table.foreign_uuid("workspace_id").constrained().cascade_on_delete();
            table.foreign_uuid("identity_id").constrained().cascade_on_delete();
            table.string("local_part").length(64);
            table.string("reply_to").nullable();
            table.timestamps();

            table.unique(["identity_id", "local_part"]);
            table.index("workspace_id");
        })
        .await
}
