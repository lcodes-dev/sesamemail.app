use laravel::db::AnyTransaction;

pub async fn migrate(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .alter("suppressions", |table| {
            table.string("detail").nullable();
            table.foreign_uuid("email_event_id").nullable().references("email_events").null_on_delete();
            table.string("note").length(500).nullable();
        })
        .await
}
