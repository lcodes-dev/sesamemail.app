use laravel::db::AnyTransaction;

pub async fn migrate(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .create("oauth_clients", |table| {
            table.uuid("id").primary();
            table.string("client_id").unique();
            table.string("name");
            table.jsonb("redirect_uris");
            table.timestamps();
        })
        .await?;

    tx.schema()
        .alter("personal_access_tokens", |table| {
            table.foreign_uuid("oauth_client_id").nullable().constrained().cascade_on_delete();
            table.string("refresh_token_hash").length(64).nullable().unique();
        })
        .await
}
