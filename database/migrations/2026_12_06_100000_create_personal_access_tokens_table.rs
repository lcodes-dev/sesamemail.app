use laravel::db::AnyTransaction;

pub async fn migrate(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .create("personal_access_tokens", |table| {
            table.uuid("id").primary();
            table.foreign_uuid("user_id").constrained().cascade_on_delete();
            table.foreign_uuid("workspace_id").nullable().constrained().cascade_on_delete();
            table.string("name");
            table.string("public_id").unique();
            table.string("token_hash").length(64).unique();
            table.string("hint").length(4);
            table.jsonb("abilities");
            table.timestamp("last_used_at").nullable();
            table.timestamp("expires_at").nullable();
            table.timestamp("revoked_at").nullable();
            table.timestamps();
        })
        .await
        .map(drop)
}
