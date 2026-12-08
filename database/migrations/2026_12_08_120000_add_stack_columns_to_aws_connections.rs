use laravel::db::AnyTransaction;

pub async fn migrate(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .alter("aws_connections", |table| {
            table.string("external_id_digest").nullable().unique();
            table.text("stack_id").nullable();
            table.integer("template_version").nullable();
            table.timestamp("credentials_saved_at").nullable();
        })
        .await
}
