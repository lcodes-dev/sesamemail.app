use laravel::db::AnyTransaction;

pub async fn migrate(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .alter("identities", |table| {
            table.boolean("receives_directly").default(false);
        })
        .await
}
