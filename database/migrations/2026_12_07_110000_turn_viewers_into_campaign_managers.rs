use laravel::db::AnyTransaction;

pub async fn migrate(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.query("UPDATE memberships SET role = 'campaign_manager' WHERE role = 'viewer'")
        .statement()
        .await?;

    Ok(())
}
