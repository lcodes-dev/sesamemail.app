use laravel::db::AnyTransaction;

pub async fn migrate(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .create("templates", |table| {
            table.uuid("id").primary();
            table.foreign_uuid("workspace_id").constrained().cascade_on_delete();
            table.string("name");
            table.string("slug");
            table.enumeration("kind", ["marketing", "transactional"]);
            table.uuid("draft_version_id").nullable();
            table.uuid("approved_version_id").nullable();
            table.timestamps();

            table.unique(["workspace_id", "slug"]);
        })
        .await?;

    tx.schema()
        .create("template_versions", |table| {
            table.uuid("id").primary();
            table.foreign_uuid("template_id").constrained().cascade_on_delete();
            table.foreign_uuid("workspace_id").constrained().cascade_on_delete();
            table.integer("number");
            table.string("subject").length(998);
            table.text("html");
            table.text("text").nullable();
            table.foreign_uuid("created_by_user").nullable().references("users").null_on_delete();
            table.uuid("created_by_token").nullable();
            table.enumeration("source", ["ui", "mcp", "api"]);
            table.text("note").nullable();
            table.jsonb("lint").default("[]");
            table.timestamp("created_at");

            table.unique(["template_id", "number"]);
        })
        .await?;

    tx.schema()
        .create("template_approvals", |table| {
            table.uuid("id").primary();
            table.foreign_uuid("template_id").constrained().cascade_on_delete();
            table.foreign_uuid("template_version_id").constrained().cascade_on_delete();
            table.foreign_uuid("approved_by").nullable().references("users").null_on_delete();
            table.timestamp("created_at");

            table.index("template_id");
        })
        .await
        .map(drop)
}
