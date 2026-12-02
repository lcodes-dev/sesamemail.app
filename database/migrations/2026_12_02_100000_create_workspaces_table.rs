use laravel::db::AnyTransaction;

pub async fn migrate(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .create("workspaces", |table| {
            table.uuid("id").primary();
            table.string("slug").length(40).unique();
            table.string("name");
            table.enumeration("mode", ["byo", "tenant"]);
            table.enumeration("sending_status", ["sandbox", "active", "paused", "suspended"]);
            table.text("status_note").nullable();
            table.string("home_region").length(32);
            table.timestamps();
        })
        .await?;

    tx.schema()
        .create("memberships", |table| {
            table.uuid("id").primary();
            table.foreign_uuid("workspace_id").constrained().cascade_on_delete();
            table.foreign_uuid("user_id").constrained().cascade_on_delete();
            table.enumeration("role", ["owner", "admin", "developer", "campaign_manager", "viewer"]);
            table.enumeration("status", ["active", "invited"]);
            table.timestamps();

            table.unique(["workspace_id", "user_id"]);
            table.index("user_id");
        })
        .await
}
