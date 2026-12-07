use laravel::auth::{Access, policy};
use laravel::db::{self, Builder};
use laravel::model::{Faker, HasMany, IntoCreate, create, factory, model};
use laravel::prelude::*;
use laravel::str::{self, Uuid};
use laravel::time::{SignedDuration, Timestamp};
use serde::{Deserialize, Serialize};

use crate::models::{
    ApiKey, AwsConnection, Campaign, Contact, ContactList, EmailEvent, Identity, LimitRequest, McpCall, Membership,
    Message, SubscriptionStatus, Suppression, Template, TemplateAsset, User, Webhook, WorkspaceRegion,
    WorkspaceRegionStatus,
};

#[model(route_key = "slug")]
pub struct Workspace {
    pub id: Uuid,
    pub slug: String,
    pub name: String,
    pub mode: WorkspaceMode,
    pub sending_status: SendingStatus,
    pub status_note: Option<String>,
    pub home_region: String,
    pub created_at: Timestamp,
    pub updated_at: Timestamp,

    #[has_many]
    pub memberships: HasMany<Membership>,
    #[has_many]
    pub identities: HasMany<Identity>,
    #[has_many]
    pub aws_connections: HasMany<AwsConnection>,
    #[has_many]
    pub regions: HasMany<WorkspaceRegion>,
    #[has_many]
    pub api_keys: HasMany<ApiKey>,
    #[has_many]
    pub messages: HasMany<Message>,
    #[has_many]
    pub suppressions: HasMany<Suppression>,
    #[has_many]
    pub email_events: HasMany<EmailEvent>,
    #[has_many]
    pub webhooks: HasMany<Webhook>,
    #[has_many]
    pub limit_requests: HasMany<LimitRequest>,
    #[has_many]
    pub contact_lists: HasMany<ContactList>,
    #[has_many]
    pub contacts: HasMany<Contact>,
    #[has_many]
    pub templates: HasMany<Template>,
    #[has_many]
    pub template_assets: HasMany<TemplateAsset>,
    #[has_many]
    pub campaigns: HasMany<Campaign>,
    #[has_many]
    pub mcp_calls: HasMany<McpCall>,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum WorkspaceMode {
    Byo,
    Tenant,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum SendingStatus {
    Sandbox,
    Active,
    Paused,
    Suspended,
}

/// A tenant with its home region's quota and its last 24 hours of sending.
#[derive(Serialize, db::FromRow)]
pub struct TenantTraffic {
    pub slug: String,
    pub name: String,
    pub sending_status: SendingStatus,
    pub status_note: Option<String>,
    pub home_region: String,
    pub region_status: Option<WorkspaceRegionStatus>,
    pub daily_quota: Option<i32>,
    pub sent: i64,
    pub bounced: i64,
    pub complained: i64,
    pub billing_status: Option<SubscriptionStatus>,
    pub created_at: Timestamp,
}

impl Workspace {
    pub fn of_member(user: &User) -> Builder<Workspace> {
        Workspace::query()
            .has_where(Workspace::memberships, Membership::is_active_for(user))
            .order_by(Workspace::name.asc())
    }

    /// Every tenant, busiest first.
    pub async fn tenant_traffic() -> laravel::Result<Vec<TenantTraffic>> {
        let tenant = WorkspaceMode::Tenant;
        let since = laravel::now().timestamp() - SignedDuration::from_hours(24);

        db::query!(
            "SELECT workspaces.slug, workspaces.name, workspaces.sending_status, workspaces.status_note,
                    workspaces.home_region, workspaces.created_at,
                    workspace_regions.status AS region_status, workspace_regions.daily_quota,
                    (SELECT COALESCE(SUM(to_count + cc_count + bcc_count), 0)::bigint FROM messages
                     WHERE workspace_region_id = workspace_regions.id AND created_at >= {since}) AS sent,
                    events.bounced, events.complained, billing_subscriptions.status AS billing_status
             FROM workspaces
             LEFT JOIN billing_subscriptions ON billing_subscriptions.workspace_id = workspaces.id
             LEFT JOIN workspace_regions ON workspace_regions.workspace_id = workspaces.id
                 AND workspace_regions.region = workspaces.home_region
             CROSS JOIN LATERAL (
                 SELECT COUNT(*) FILTER (WHERE event_type = 'bounce') AS bounced,
                        COUNT(*) FILTER (WHERE event_type = 'complaint') AS complained
                 FROM email_events WHERE workspace_id = workspaces.id AND occurred_at >= {since}
             ) events
             WHERE workspaces.mode = {tenant}
             ORDER BY sent DESC, workspaces.name"
        )
        .select_as::<TenantTraffic>()
        .await
    }

    pub async fn unique_slug(name: &str) -> laravel::Result<String> {
        let base = slug_base(name);

        let mut slug = base.clone();
        while Workspace::query().filter(Workspace::slug.eq(&slug)).exists().await? {
            slug = suffixed(&base);
        }

        Ok(slug)
    }
}

const SLUG_LENGTH: usize = 40;
const SUFFIX_LENGTH: usize = 7;

fn slug_base(name: &str) -> String {
    let base: String = str::slug(name).chars().take(SLUG_LENGTH - SUFFIX_LENGTH).collect();
    let base = base.trim_end_matches('-');

    if base.len() < 3 {
        "workspace".to_owned()
    } else {
        base.to_owned()
    }
}

fn suffixed(base: &str) -> String {
    format!("{base}-{}", str::random(SUFFIX_LENGTH - 1).to_lowercase())
}

pub struct WorkspacePolicy;

#[policy]
impl WorkspacePolicy {
    pub async fn view(user: &User, workspace: &Workspace) -> laravel::Result<Access> {
        Ok(match Membership::role_of(workspace.id, user.id).await? {
            Some(_) => Access::allow(),
            None => Access::deny_as_not_found(),
        })
    }
}

#[factory(Workspace)]
pub struct WorkspaceFactory;

impl WorkspaceFactory {
    fn definition(fake: &mut Faker) -> impl IntoCreate<Workspace> {
        let name = fake.company();

        create!(Workspace {
            slug: suffixed(&slug_base(&name)),
            name: name,
            mode: WorkspaceMode::Byo,
            sending_status: SendingStatus::Active,
            home_region: "eu-west-1",
        })
    }

    pub fn tenant(self) -> Self {
        self.state(|workspace, _| {
            workspace
                .mode(WorkspaceMode::Tenant)
                .sending_status(SendingStatus::Sandbox)
        })
    }
}
