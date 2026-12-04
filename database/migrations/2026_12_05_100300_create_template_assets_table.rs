use laravel::db::AnyTransaction;

pub async fn migrate(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .create("template_assets", |table| {
            table.uuid("id").primary();
            table.foreign_uuid("workspace_id").constrained().cascade_on_delete();
            table.string("path");
            table.string("filename");
            table.string("content_type");
            table.big_integer("bytes");
            table.string("sha256").length(64);
            table.foreign_uuid("created_by").nullable().references("users").null_on_delete();
            table.timestamp("created_at");

            table.unique(["workspace_id", "sha256"]);
        })
        .await
        .map(drop)
}
