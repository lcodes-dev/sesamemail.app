pub mod contact_imports;
pub mod contacts;

use laravel::db;
use laravel::inertia::{self, Page, props};
use laravel::model::{create, update};
use laravel::prelude::*;
use laravel::str::Uuid;
use laravel::validation::invalid;
use serde::Serialize;

use crate::models::{
    Contact, ContactImport, ContactList, Identity, ListMember, MarketingPolicy, MemberStatus, User, Workspace,
    WorkspaceMode,
};

#[laravel::input]
#[validate(authorize(MarketingPolicy::manage, route("workspace")))]
pub struct SaveList {
    #[validate(required, max_length(255))]
    name: String,
    #[validate(max_length(1000))]
    description: Option<String>,
    double_opt_in: bool,
    #[transform(lowercase)]
    #[validate(email, max_length(254))]
    from_address: Option<String>,
}

#[laravel::query]
#[derive(Serialize)]
pub struct MemberFilters {
    status: Option<MemberStatus>,
}

pub async fn index(Authenticated(user): Authenticated<User>, workspace: Workspace) -> laravel::Result<Page> {
    let lists = workspace
        .contact_lists()
        .order_by(ContactList::name.asc())
        .get()
        .await?;

    Ok(inertia::render(
        "contact_lists/Index",
        props! {
            tabs => tabs(&workspace).await?,
            lists,
            counts => member_counts(&workspace).await?,
            senders => Identity::sender_options(&workspace).await?,
            can_manage => user.can(MarketingPolicy::manage, &workspace).await?,
        },
    ))
}

pub async fn show(
    Authenticated(user): Authenticated<User>,
    workspace: Workspace,
    list: ContactList,
    Query(filters): Query<MemberFilters>,
) -> laravel::Result<Page> {
    let counts = member_counts(&workspace)
        .await?
        .into_iter()
        .find(|count| count.list_id == list.id);
    let members_of = list.clone();

    Ok(inertia::render(
        "contact_lists/Show",
        props! {
            members => inertia::scroll_with(async move || {
                members_of
                    .contacts()
                    .joined()
                    .query(|contacts| {
                        contacts
                            .filter(filters.status.map(|status| ListMember::status.eq(status)))
                            .order_by(ListMember::created_at.desc())
                            .order_by(Contact::id.desc())
                    })
                    .paginate(50)
                    .await
                    .map(|page| page.appends(&filters))
            }),
            import => ContactImport::query()
                .filter(ContactImport::list_id.eq(list.id))
                .order_by(ContactImport::created_at.desc())
                .first()
                .await?,
            list,
            counts,
            senders => Identity::sender_options(&workspace).await?,
            can_manage => user.can(MarketingPolicy::manage, &workspace).await?,
        },
    ))
}

pub async fn store(workspace: Workspace, Valid(form): Valid<SaveList>) -> laravel::Result<Redirect> {
    check(&workspace, &form).await?;

    let list = create!(ContactList {
        workspace_id: workspace.id,
        name: form.name,
        description: form.description,
        double_opt_in: form.double_opt_in,
        from_address: form.from_address,
    })
    .await?;
    inertia::flash("toast", "List created.")?;

    Ok(redirect!(show, &workspace, &list))
}

pub async fn update(
    workspace: Workspace,
    mut list: ContactList,
    Valid(form): Valid<SaveList>,
) -> laravel::Result<Redirect> {
    check(&workspace, &form).await?;

    update!(list {
        name: form.name,
        description: form.description,
        double_opt_in: form.double_opt_in,
        from_address: form.from_address,
    })
    .await?;
    inertia::flash("toast", "List saved.")?;

    Ok(redirect!(show, &workspace, &list))
}

pub async fn destroy(
    Authenticated(user): Authenticated<User>,
    workspace: Workspace,
    list: ContactList,
) -> laravel::Result<Redirect> {
    user.authorize(MarketingPolicy::manage, &workspace).await?;

    list.delete().await?;
    inertia::flash("toast", "List deleted. Its contacts stay in the workspace.")?;

    Ok(redirect!(index, &workspace))
}

/// Tenants share the platform's reputation, so their lists always confirm new members.
async fn check(workspace: &Workspace, form: &SaveList) -> laravel::Result<()> {
    if workspace.mode == WorkspaceMode::Tenant && !form.double_opt_in {
        invalid!(double_opt_in => "Lists on shared AWS always ask new contacts to confirm.");
    }

    match &form.from_address {
        None if form.double_opt_in => invalid!(from_address => "Pick who sends the confirmation email."),
        Some(address)
            if !workspace
                .identities()
                .filter(Identity::sends_as(address))
                .exists()
                .await? =>
        {
            invalid!(from_address => format!("{address} isn't a verified sender of this workspace."))
        }
        _ => Ok(()),
    }
}

/// How many lists and suppressed addresses Audience's two tabs hold.
#[derive(Serialize)]
pub struct Tabs {
    lists: u64,
    suppressed: u64,
}

pub async fn tabs(workspace: &Workspace) -> laravel::Result<Tabs> {
    Ok(Tabs {
        lists: workspace.contact_lists().count().await?,
        suppressed: workspace.suppressions().count().await?,
    })
}

#[derive(Serialize, db::FromRow)]
pub struct MemberCounts {
    list_id: Uuid,
    subscribed: i64,
    pending: i64,
    unsubscribed: i64,
}

async fn member_counts(workspace: &Workspace) -> laravel::Result<Vec<MemberCounts>> {
    let workspace_id = workspace.id;
    let (subscribed, pending, unsubscribed) = (
        MemberStatus::Subscribed,
        MemberStatus::Pending,
        MemberStatus::Unsubscribed,
    );

    db::query!(
        "SELECT list_id,
                COUNT(*) FILTER (WHERE list_members.status = {subscribed}) AS subscribed,
                COUNT(*) FILTER (WHERE list_members.status = {pending}) AS pending,
                COUNT(*) FILTER (WHERE list_members.status = {unsubscribed}) AS unsubscribed
         FROM list_members JOIN contact_lists ON contact_lists.id = list_members.list_id
         WHERE contact_lists.workspace_id = {workspace_id}
         GROUP BY list_id"
    )
    .select_as::<MemberCounts>()
    .await
}
