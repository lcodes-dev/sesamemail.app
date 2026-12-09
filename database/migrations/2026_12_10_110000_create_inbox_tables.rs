use laravel::db::AnyTransaction;

pub async fn migrate(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .create("inboxes", |table| {
            table.uuid("id").primary();
            table.foreign_uuid("workspace_id").constrained().cascade_on_delete();
            table.foreign_uuid("identity_id").constrained().cascade_on_delete();
            table.string("name");
            table.string("local_part").length(64);
            table.boolean("forwarded").default(true);
            table.text("signature").nullable();
            table.boolean("auto_reply").default(false);
            table.text("auto_reply_text").nullable();
            table.string("forward_code").length(32).nullable();
            table.text("forward_link").nullable();
            table.timestamp("forward_set_up_at").nullable();
            table.timestamp("forward_confirmed_at").nullable();
            table.timestamp("last_email_at").nullable();
            table.timestamps();

            table.unique(["identity_id", "local_part"]);
            table.index("workspace_id");
        })
        .await?;

    tx.schema()
        .create("conversations", |table| {
            table.uuid("id").primary();
            table.foreign_uuid("workspace_id").constrained().cascade_on_delete();
            table.foreign_uuid("inbox_id").constrained().cascade_on_delete();
            table.integer("number");
            table.string("subject").length(998);
            table.enumeration("status", ["open", "waiting", "closed", "spam"]).default("open");
            table.enumeration("priority", ["none", "low", "medium", "high", "urgent"]).default("none");
            table.foreign_uuid("assignee_id").nullable().references("users").null_on_delete();
            table.foreign_uuid("contact_id").nullable().constrained().null_on_delete();
            table.foreign_uuid("campaign_id").nullable().constrained().null_on_delete();
            table.string("customer_email").length(254);
            table.string("customer_name").nullable();
            table.string("preview").length(200).default("");
            table.boolean("last_from_us").default(false);
            table.timestamp("last_message_at");
            table.timestamps();

            table.unique(["workspace_id", "number"]);
            table.index(["workspace_id", "status", "last_message_at"]);
        })
        .await?;

    tx.schema()
        .create("conversation_messages", |table| {
            table.uuid("id").primary();
            table.foreign_uuid("conversation_id").constrained().cascade_on_delete();
            table.foreign_uuid("workspace_id").constrained().cascade_on_delete();
            table.enumeration("kind", ["inbound", "outbound", "note", "draft"]);
            table.foreign_uuid("author_id").nullable().references("users").null_on_delete();
            table.string("author_label").nullable();
            table.string("from_email").length(254);
            table.string("from_name").nullable();
            table.jsonb("to_addresses");
            table.jsonb("cc_addresses");
            table.string("subject").length(998);
            table.text("text");
            table.text("html").nullable();
            table.string("message_id_header").length(998).nullable();
            table.string("in_reply_to").length(998).nullable();
            table.text("references").nullable();
            table.jsonb("verdicts");
            table.jsonb("attachments");
            table.string("raw_key").length(1024).nullable();
            table.foreign_uuid("message_id").nullable().constrained().null_on_delete();
            table.timestamps();

            table.index(["conversation_id", "created_at"]);
            table.index(["workspace_id", "message_id_header"]);
        })
        .await?;

    tx.schema()
        .create("saved_replies", |table| {
            table.uuid("id").primary();
            table.foreign_uuid("workspace_id").constrained().cascade_on_delete();
            table.string("name");
            table.text("body");
            table.timestamps();

            table.index("workspace_id");
        })
        .await?;

    tx.schema()
        .alter("workspaces", |table| {
            table.integer("conversation_count").default(0);
        })
        .await?;

    tx.schema()
        .alter("messages", |table| {
            table.enumeration("source", ["api", "test", "system", "inbox"]).change();
        })
        .await
}
