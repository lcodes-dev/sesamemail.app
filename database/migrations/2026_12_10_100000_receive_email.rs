use laravel::db::AnyTransaction;

pub async fn migrate(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .alter("identities", |table| {
            table.boolean("receiving").default(false);
        })
        .await?;

    tx.schema()
        .alter("dns_records", |table| {
            table
                .enumeration("purpose", ["dkim", "mail_from_mx", "mail_from_spf", "dmarc", "inbound_mx"])
                .change();
        })
        .await?;

    tx.schema()
        .alter("connection_regions", |table| {
            table.enumeration("receiving_status", ["pending", "ready", "failed"]).nullable();
            table.text("receiving_error").nullable();
            table.string("inbound_bucket").nullable();
            table.string("inbound_topic_arn").nullable();
            table.string("inbound_queue_url").nullable();
            table.string("inbound_rule_set").nullable();
        })
        .await?;

    tx.schema()
        .alter("ingest_drops", |table| {
            table
                .enumeration(
                    "reason",
                    [
                        "unregistered_source",
                        "unregistered_config_set",
                        "malformed",
                        "inbound_malformed",
                        "inbound_unregistered_source",
                        "inbound_virus",
                        "inbound_unknown_address",
                    ],
                )
                .change();
        })
        .await
}
