use laravel::db::AnyTransaction;

pub async fn migrate(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .create("operator_acceptances", |table| {
            table.uuid("id").primary();
            table.foreign_uuid("user_id").constrained().cascade_on_delete();
            table.foreign_uuid("aws_connection_id").constrained().cascade_on_delete();
            table.string("statement_version").length(32);
            table.ip_address("ip").nullable();
            table.timestamp("accepted_at");

            table.index("aws_connection_id");
        })
        .await?;

    tx.schema()
        .alter("connection_regions", |table| {
            table.drop_column("tenants_supported");
        })
        .await
}
