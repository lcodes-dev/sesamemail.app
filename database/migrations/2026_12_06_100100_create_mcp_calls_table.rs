use laravel::db::AnyTransaction;

pub async fn migrate(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .create("mcp_calls", |table| {
            table.uuid("id").primary();
            table.foreign_uuid("workspace_id").nullable().constrained().cascade_on_delete();
            table
                .foreign_uuid("personal_access_token_id")
                .constrained()
                .cascade_on_delete();
            table.string("tool");
            table.string("summary");
            table.timestamp("created_at");

            table.index(["workspace_id", "created_at"]);
        })
        .await
        .map(drop)
}
