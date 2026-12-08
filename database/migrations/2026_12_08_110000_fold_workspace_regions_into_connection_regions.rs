use laravel::db::AnyTransaction;

pub async fn migrate(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.query("DELETE FROM aws_connections WHERE workspace_id IS NULL")
        .statement()
        .await?;
    tx.schema()
        .alter("aws_connections", |table| {
            table.uuid("workspace_id").change();
        })
        .await?;

    tx.schema()
        .alter("connection_regions", |table| {
            table.foreign_uuid("workspace_id").nullable().constrained().cascade_on_delete();
            table.string("config_set").nullable();
            table.string("mktg_config_set").nullable();
            table.timestamp("archived_at").nullable();
        })
        .await?;
    tx.query(
        "UPDATE connection_regions SET workspace_id = aws_connections.workspace_id
         FROM aws_connections WHERE aws_connections.id = connection_regions.aws_connection_id",
    )
    .statement()
    .await?;
    tx.query(
        "UPDATE connection_regions SET config_set = workspace_regions.config_set,
             mktg_config_set = workspace_regions.mktg_config_set,
             wiring_status = CASE workspace_regions.status
                 WHEN 'active' THEN connection_regions.wiring_status
                 WHEN 'failed' THEN 'failed' ELSE 'pending' END,
             wiring_error = COALESCE(workspace_regions.provision_error, connection_regions.wiring_error)
         FROM workspace_regions WHERE workspace_regions.connection_region_id = connection_regions.id",
    )
    .statement()
    .await?;
    tx.schema()
        .alter("connection_regions", |table| {
            table.uuid("workspace_id").change();
            table.index("workspace_id");
            table.drop_unique(["aws_connection_id", "region"]);
        })
        .await?;
    tx.query(
        "CREATE UNIQUE INDEX connection_regions_live_region_unique ON connection_regions (aws_connection_id, region)
         WHERE archived_at IS NULL",
    )
    .statement()
    .await?;

    for table in ["identities", "messages"] {
        tx.schema()
            .alter(table, |table| {
                table.foreign_uuid("connection_region_id").nullable().constrained().cascade_on_delete();
            })
            .await?;
    }
    tx.query(
        "UPDATE identities SET connection_region_id = workspace_regions.connection_region_id
         FROM workspace_regions WHERE workspace_regions.id = identities.workspace_region_id",
    )
    .statement()
    .await?;
    tx.query(
        "UPDATE messages SET connection_region_id = workspace_regions.connection_region_id
         FROM workspace_regions WHERE workspace_regions.id = messages.workspace_region_id",
    )
    .statement()
    .await?;
    for table in ["identities", "messages"] {
        tx.schema()
            .alter(table, |table| {
                table.uuid("connection_region_id").change();
                table.drop_column("workspace_region_id");
            })
            .await?;
    }
    tx.schema()
        .alter("messages", |table| {
            table.index(["connection_region_id", "created_at"]);
        })
        .await?;

    tx.schema().drop("workspace_regions").await
}
