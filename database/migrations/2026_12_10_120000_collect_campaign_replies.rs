use laravel::db::AnyTransaction;

pub async fn migrate(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .alter("campaigns", |table| {
            table.foreign_uuid("reply_inbox_id").nullable().references("inboxes").null_on_delete();
        })
        .await
}
