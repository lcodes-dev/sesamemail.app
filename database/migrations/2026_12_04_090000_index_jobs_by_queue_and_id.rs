use laravel::db::AnyTransaction;

/// Fresh installs already get this index from `queue::tables!()`; older ones only had the single-column one...
pub async fn migrate(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.query("DROP INDEX IF EXISTS jobs_queue_index").statement().await?;
    tx.query("CREATE INDEX IF NOT EXISTS jobs_queue_id_index ON jobs (queue, id)")
        .statement()
        .await
        .map(drop)
}
