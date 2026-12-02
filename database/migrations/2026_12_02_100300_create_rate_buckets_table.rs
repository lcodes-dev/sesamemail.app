use laravel::db::AnyTransaction;

pub async fn migrate(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .create("rate_buckets", |table| {
            table.string("key").primary();
            table.double("tokens");
            table.timestamp("updated_at");
        })
        .await
}
