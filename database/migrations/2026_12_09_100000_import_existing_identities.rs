use laravel::db::AnyTransaction;

pub async fn migrate(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .alter("identities", |table| {
            table.boolean("imported").default(false);
        })
        .await
}
