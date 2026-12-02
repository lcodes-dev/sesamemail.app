use laravel::db::AnyTransaction;

pub async fn migrate(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .create("workspace_regions", |table| {
            table.uuid("id").primary();
            table.foreign_uuid("workspace_id").constrained().cascade_on_delete();
            table.foreign_uuid("connection_region_id").constrained().cascade_on_delete();
            table.string("region").length(32);
            table.enumeration("status", ["provisioning", "active", "review", "failed"]);
            table.string("config_set").nullable();
            table.string("mktg_config_set").nullable();
            table.string("ses_tenant_name").nullable();
            table.string("ses_tenant_arn").nullable();
            table.string("ses_tenant_aws_status").length(32).nullable();
            table.integer("daily_quota").nullable();
            table.double("max_rate").nullable();
            table.text("provision_error").nullable();
            table.timestamps();

            table.unique(["workspace_id", "region"]);
            table.index("connection_region_id");
        })
        .await
}
