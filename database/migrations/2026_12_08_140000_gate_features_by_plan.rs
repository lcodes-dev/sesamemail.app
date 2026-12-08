use laravel::db::AnyTransaction;

pub async fn migrate(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .alter("billing_subscriptions", |table| {
            table
                .enumeration("previous_plan", ["send", "send_inbox", "send_marketing", "engage"])
                .nullable();
            table.timestamp("previous_plan_until").nullable();
        })
        .await?;

    tx.schema()
        .alter("campaigns", |table| {
            table.string("pause_reason").nullable();
        })
        .await
}
