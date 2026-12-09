pub mod forward;
pub mod forward_confirmation;

use laravel::db::{self, Builder};
use laravel::inertia::{self, Page, props};
use laravel::model::{create, update};
use laravel::prelude::*;
use laravel::str::Uuid;
use laravel::validation::invalid;
use serde::{Deserialize, Serialize};

use crate::actions;
use crate::http::handlers::identities::Receiving;
use crate::models::{
    Conversation, ConversationMessage, ConversationStatus, Identity, IdentityKind, IdentityStatus, Inbox, InboxPolicy,
    MessageKind, Priority, SavedReply, User, Workspace,
};
use crate::services::aws::SesGateway;

#[laravel::input]
#[validate(authorize(InboxPolicy::manage, route("workspace")))]
pub struct CreateInbox {
    #[validate(required, max_length(80))]
    name: String,
    #[transform(lowercase)]
    #[validate(
        required,
        max_length(64),
        regex(r"\A[a-z0-9!#$%&'*/=?^_`{|}~-]+(?:\.[a-z0-9!#$%&'*/=?^_`{|}~-]+)*\z")
            .message("Use letters, numbers and dots, like support."),
        label = "address"
    )]
    local_part: String,
    #[validate(
        required,
        exists(
            Identity::id,
            filter = Identity::workspace_id.eq(route::<Workspace>("workspace"))
                & Identity::kind.eq(IdentityKind::Domain)
                & Identity::receiving.eq(false)
                & Identity::status.eq(IdentityStatus::Verified)
        ),
        label = "domain"
    )]
    identity_id: Uuid,
    forwarded: bool,
    auto_reply: bool,
    #[validate(max_length(2000))]
    auto_reply_text: Option<String>,
}

#[laravel::input]
#[validate(authorize(InboxPolicy::manage, route("workspace")))]
pub struct UpdateInbox {
    #[validate(required, max_length(80))]
    name: String,
    #[validate(max_length(2000))]
    signature: Option<String>,
    auto_reply: bool,
    #[validate(max_length(2000))]
    auto_reply_text: Option<String>,
}

#[derive(Clone, Copy, Debug, Default, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum View {
    Mine,
    Unassigned,
    #[default]
    Open,
    Waiting,
    Closed,
    Spam,
    Campaigns,
}

#[laravel::query]
#[derive(Serialize)]
pub struct Filters {
    view: Option<View>,
    inbox: Option<Uuid>,
    priority: Option<Priority>,
    #[validate(max_length(200))]
    q: Option<String>,
}

#[derive(Serialize)]
struct InboxRow {
    id: Uuid,
    name: String,
    address: String,
    open: i64,
}

#[derive(Serialize, db::FromRow)]
struct Counts {
    mine: i64,
    unassigned: i64,
    open: i64,
    waiting: i64,
    closed: i64,
    spam: i64,
    campaigns: i64,
}

#[derive(db::FromRow)]
struct OpenCount {
    inbox_id: Uuid,
    open: i64,
}

#[derive(Serialize)]
struct DomainChoice {
    id: Uuid,
    name: String,
}

pub async fn index(
    Authenticated(user): Authenticated<User>,
    workspace: Workspace,
    Query(filters): Query<Filters>,
) -> laravel::Result<Page> {
    let inboxes = inbox_rows(&workspace).await?;
    let counts = counts(&workspace, &user).await?;
    let view = filters.view.unwrap_or_default();
    let (workspace_id, user_id) = (workspace.id, user.id);

    Ok(inertia::render(
        "inboxes/Index",
        props! {
            conversations => inertia::scroll_with(async move || {
                in_view(view, user_id)
                    .filter(Conversation::workspace_id.eq(workspace_id))
                    .filter(filters.inbox.map(|inbox| Conversation::inbox_id.eq(inbox)))
                    .filter(filters.priority.map(|priority| Conversation::priority.eq(priority)))
                    .filter(filters.q.as_deref().map(|q| {
                        Conversation::subject.contains(q)
                            | Conversation::customer_email.contains(q)
                            | Conversation::customer_name.contains(q)
                    }))
                    .with((Conversation::assignee, Conversation::campaign))
                    .order_by(Conversation::last_message_at.desc())
                    .order_by(Conversation::id.desc())
                    .paginate(50)
                    .await
                    .map(|page| page.appends(&filters))
            }),
            view,
            inboxes,
            counts,
            domains => domain_choices(&workspace).await?,
            can_manage => user.can(InboxPolicy::manage, &workspace).await?,
        },
    ))
}

pub async fn store(
    Authenticated(user): Authenticated<User>,
    workspace: Workspace,
    ses: Inject<dyn SesGateway>,
    Valid(form): Valid<CreateInbox>,
) -> laravel::Result<Redirect> {
    let domain = Identity::find_or_fail(form.identity_id).await?;
    let taken = Inbox::first_where(Inbox::identity_id.eq(domain.id) & Inbox::local_part.eq(&form.local_part)).await?;
    if taken.is_some() {
        invalid!(local_part => format!("{}@{} already has an inbox.", form.local_part, domain.name));
    }

    actions::identities::receive(&user, &workspace, &domain, &*ses).await?;
    let inbox = create!(Inbox {
        workspace_id: workspace.id,
        identity_id: domain.id,
        name: form.name,
        local_part: form.local_part,
        forwarded: form.forwarded,
        auto_reply: form.auto_reply,
        auto_reply_text: form.auto_reply_text,
    })
    .await?;

    Ok(redirect!(show, &workspace, &inbox))
}

/// Setting the inbox up: forward the address, confirm the forward, then send a test.
pub async fn show(workspace: Workspace, inbox: Inbox) -> laravel::Result<Page> {
    let domain = inbox.identity().first_or_fail().await?;
    let first_conversation = inbox
        .conversations()
        .order_by(Conversation::created_at.asc())
        .first()
        .await?;
    let first_email = match &first_conversation {
        Some(conversation) => {
            conversation
                .messages()
                .filter(ConversationMessage::kind.eq(MessageKind::Inbound))
                .order_by(ConversationMessage::created_at.asc())
                .first()
                .await?
        }
        None => None,
    };

    Ok(inertia::render(
        "inboxes/Show",
        props! {
            address => inbox.address(&domain.name),
            receiving_address => inbox.receiving_address(&domain.name),
            receiving => receiving(&workspace, &domain).await?,
            first_email,
            inbox,
        },
    ))
}

pub async fn edit(
    Authenticated(user): Authenticated<User>,
    workspace: Workspace,
    inbox: Inbox,
) -> laravel::Result<Page> {
    let domain = inbox.identity().first_or_fail().await?;

    Ok(inertia::render(
        "inboxes/Edit",
        props! {
            address => inbox.address(&domain.name),
            receiving_address => inbox.receiving_address(&domain.name),
            saved_replies => SavedReply::query()
                .filter(SavedReply::workspace_id.eq(workspace.id))
                .count()
                .await?,
            can_manage => user.can(InboxPolicy::manage, &workspace).await?,
            inbox,
        },
    ))
}

pub async fn update(
    workspace: Workspace,
    mut inbox: Inbox,
    Valid(form): Valid<UpdateInbox>,
) -> laravel::Result<Redirect> {
    update!(inbox {
        name: form.name,
        signature: form.signature,
        auto_reply: form.auto_reply,
        auto_reply_text: form.auto_reply_text,
    })
    .await?;
    inertia::flash("toast", "Saved.")?;

    Ok(redirect!(edit, &workspace, &inbox))
}

pub async fn destroy(
    Authenticated(user): Authenticated<User>,
    workspace: Workspace,
    inbox: Inbox,
) -> laravel::Result<Redirect> {
    user.authorize(InboxPolicy::manage, &workspace).await?;

    inertia::flash("toast", format!("{} was deleted.", inbox.name))?;
    inbox.delete().await?;

    Ok(redirect!(index, &workspace))
}

fn in_view(view: View, user_id: Uuid) -> Builder<Conversation> {
    let open = Conversation::status.eq(ConversationStatus::Open);
    let query = Conversation::query();

    match view {
        View::Mine => query.filter(open & Conversation::assignee_id.eq(user_id)),
        View::Unassigned => query.filter(open & Conversation::assignee_id.is_null()),
        View::Open => query.filter(open),
        View::Waiting => query.filter(Conversation::status.eq(ConversationStatus::Waiting)),
        View::Closed => query.filter(Conversation::status.eq(ConversationStatus::Closed)),
        View::Spam => query.filter(Conversation::status.eq(ConversationStatus::Spam)),
        View::Campaigns => {
            query.filter(Conversation::campaign_id.is_not_null() & Conversation::status.ne(ConversationStatus::Spam))
        }
    }
}

async fn counts(workspace: &Workspace, user: &User) -> laravel::Result<Counts> {
    let (workspace_id, user_id) = (workspace.id, user.id);

    db::query!(
        "SELECT
            COUNT(*) FILTER (WHERE status = 'open' AND assignee_id = {user_id}) AS mine,
            COUNT(*) FILTER (WHERE status = 'open' AND assignee_id IS NULL) AS unassigned,
            COUNT(*) FILTER (WHERE status = 'open') AS open,
            COUNT(*) FILTER (WHERE status = 'waiting') AS waiting,
            COUNT(*) FILTER (WHERE status = 'closed') AS closed,
            COUNT(*) FILTER (WHERE status = 'spam') AS spam,
            COUNT(*) FILTER (WHERE campaign_id IS NOT NULL AND status <> 'spam') AS campaigns
         FROM conversations WHERE workspace_id = {workspace_id}"
    )
    .select_as::<Counts>()
    .await?
    .into_iter()
    .next()
    .ok_or_else(|| laravel::Error::msg("counting returned no row"))
}

async fn inbox_rows(workspace: &Workspace) -> laravel::Result<Vec<InboxRow>> {
    let workspace_id = workspace.id;
    let open = db::query!(
        "SELECT inbox_id, COUNT(*) AS open FROM conversations
         WHERE workspace_id = {workspace_id} AND status = 'open' GROUP BY inbox_id"
    )
    .select_as::<OpenCount>()
    .await?;

    Ok(workspace
        .inboxes()
        .with(Inbox::identity)
        .order_by(Inbox::name.asc())
        .get()
        .await?
        .into_iter()
        .map(|inbox| InboxRow {
            id: inbox.id,
            address: inbox.address(&inbox.identity.name),
            open: open
                .iter()
                .find(|count| count.inbox_id == inbox.id)
                .map_or(0, |count| count.open),
            name: inbox.name,
        })
        .collect())
}

/// Verified domains an inbox's address can be at.
async fn domain_choices(workspace: &Workspace) -> laravel::Result<Vec<DomainChoice>> {
    Ok(workspace
        .identities()
        .filter(
            Identity::kind.eq(IdentityKind::Domain)
                & Identity::receiving.eq(false)
                & Identity::status.eq(IdentityStatus::Verified),
        )
        .order_by(Identity::name.asc())
        .get()
        .await?
        .into_iter()
        .map(|domain| DomainChoice {
            id: domain.id,
            name: domain.name,
        })
        .collect())
}

/// The domain's `in.` sub-domain, which has to verify before any email arrives.
async fn receiving(workspace: &Workspace, domain: &Identity) -> laravel::Result<Option<Receiving>> {
    let sub_domain = Identity::first_where(
        Identity::workspace_id.eq(workspace.id)
            & Identity::region.eq(&domain.region)
            & Identity::name.eq(Identity::receiving_for(&domain.name))
            & Identity::receiving.eq(true),
    )
    .await?;

    match sub_domain {
        Some(sub_domain) => Receiving::of(&sub_domain).await.map(Some),
        None => Ok(None),
    }
}
