use laravel::db::AnyTransaction;

pub async fn migrate(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .create("contact_imports", |table| {
            table.uuid("id").primary();
            table.foreign_uuid("workspace_id").constrained().cascade_on_delete();
            table.foreign_uuid("list_id").references("contact_lists").cascade_on_delete();
            table.string("filename");
            table.boolean("attested");
            table.enumeration("status", ["queued", "running", "done", "failed"]).default("queued");
            for count in ["total", "imported", "updated", "invalid", "duplicates", "suppressed"] {
                table.integer(count).default(0);
            }
            table.text("error").nullable();
            table.foreign_uuid("created_by").nullable().references("users").null_on_delete();
            table.timestamps();
            table.timestamp("finished_at").nullable();

            table.index("list_id");
        })
        .await
        .map(drop)
}
