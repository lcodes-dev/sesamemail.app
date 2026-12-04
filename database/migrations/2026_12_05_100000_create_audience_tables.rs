use laravel::db::AnyTransaction;

pub async fn migrate(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .create("contact_lists", |table| {
            table.uuid("id").primary();
            table.foreign_uuid("workspace_id").constrained().cascade_on_delete();
            table.string("name");
            table.text("description").nullable();
            table.boolean("double_opt_in").default(true);
            table.string("from_address").length(254).nullable();
            table.timestamps();

            table.index("workspace_id");
        })
        .await?;

    tx.schema()
        .create("contacts", |table| {
            table.uuid("id").primary();
            table.foreign_uuid("workspace_id").constrained().cascade_on_delete();
            table.string("email").length(254);
            table.string("name").nullable();
            table.jsonb("attributes").default("{}");
            table.enumeration("status", ["active", "bounced", "complained"]).default("active");
            table.timestamps();

            table.unique(["workspace_id", "email"]);
        })
        .await?;

    tx.schema()
        .create("list_members", |table| {
            table.foreign_uuid("list_id").references("contact_lists").cascade_on_delete();
            table.foreign_uuid("contact_id").constrained().cascade_on_delete();
            table.enumeration("status", ["pending", "subscribed", "unsubscribed"]);
            table.timestamp("confirm_sent_at").nullable();
            table.timestamp("subscribed_at").nullable();
            table.timestamp("unsubscribed_at").nullable();
            table.timestamps();

            table.primary(["list_id", "contact_id"]);
            table.index("contact_id");
        })
        .await?;

    tx.schema()
        .create("consent_records", |table| {
            table.uuid("id").primary();
            table.foreign_uuid("workspace_id").constrained().cascade_on_delete();
            table.foreign_uuid("contact_id").constrained().cascade_on_delete();
            table.foreign_uuid("list_id").nullable().references("contact_lists").null_on_delete();
            table.enumeration(
                "kind",
                ["form", "api", "import_attested", "confirmed", "unsubscribed", "admin"],
            );
            table.string("ip").length(64).nullable();
            table.text("user_agent").nullable();
            table.jsonb("detail").nullable();
            table.timestamp("created_at");

            table.index(["contact_id", "created_at"]);
        })
        .await
}
