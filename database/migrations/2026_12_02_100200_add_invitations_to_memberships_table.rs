use laravel::db::AnyTransaction;

pub async fn migrate(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .alter("memberships", |table| {
            table.string("invite_token_hash").length(64).nullable().unique();
            table.foreign_uuid("invited_by").nullable().references("users").null_on_delete();
            table.timestamp("invited_at").nullable();
        })
        .await
}
