use laravel::db::AnyTransaction;

pub async fn migrate(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.query(
        "UPDATE workspaces SET sending_status = CASE sending_status
             WHEN 'sandbox' THEN 'active' WHEN 'suspended' THEN 'paused' ELSE sending_status END",
    )
    .statement()
    .await?;
    tx.query(
        "DELETE FROM policy_parameters
         WHERE key LIKE 'tenant.%' OR key IN ('guardrail.applies_to_byo', 'aws.ses_price_per_1000_usd')",
    )
    .statement()
    .await?;

    tx.schema()
        .alter("workspaces", |table| {
            table.drop_column("mode");
            table.enumeration("sending_status", ["active", "paused"]).change();
        })
        .await?;
    tx.schema()
        .alter("memberships", |table| {
            table
                .enumeration("role", ["owner", "admin", "developer", "campaign_manager"])
                .change();
        })
        .await?;
    tx.schema()
        .alter("workspace_regions", |table| {
            table.drop_column("ses_tenant_name");
            table.drop_column("ses_tenant_arn");
            table.drop_column("ses_tenant_aws_status");
            table.drop_column("daily_quota");
        })
        .await?;
    tx.schema()
        .alter("aws_connections", |table| {
            table.drop_column("serves_tenants");
        })
        .await?;

    for table in ["limit_requests", "operator_acceptances", "usage_records"] {
        tx.schema().drop(table).await?;
    }

    Ok(())
}
