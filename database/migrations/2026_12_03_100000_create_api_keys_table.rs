use laravel::db::AnyTransaction;

pub async fn migrate(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .create("api_keys", |table| {
            table.uuid("id").primary();
            table.foreign_uuid("workspace_id").constrained().cascade_on_delete();
            table.string("name").length(80);
            table.string("public_id").length(12).unique();
            table.string("key_hash").length(64).unique();
            table.string("hint").length(4);
            table.enumeration("scope", ["full", "send", "read"]);
            table.timestamp("last_used_at").nullable();
            table.timestamp("revoked_at").nullable();
            table.foreign_uuid("created_by").nullable().references("users").null_on_delete();
            table.timestamps();

            table.index("workspace_id");
        })
        .await
}
