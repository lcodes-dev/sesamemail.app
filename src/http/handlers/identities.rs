pub mod dns_checks;
pub mod resends;
pub mod senders;
pub mod test_sends;

use std::collections::HashMap;

use laravel::db::{self, Builder};
use laravel::inertia::{self, Page, props};
use laravel::prelude::*;
use laravel::str::Uuid;
use laravel::time::SignedDuration;
use serde::Serialize;

use crate::actions;
use crate::models::{
    ActorType, Audit, Campaign, CampaignStatus, DnsRecord, Identity, IdentityKind, RegionStatus, Sender, SendingPolicy,
    User, Workspace, WorkspaceRegion, WorkspaceRegionStatus,
};
use crate::services::aws::SesGateway;

/// A domain, or an address at one: the @ tells them apart.
#[laravel::input]
#[validate(authorize(SendingPolicy::manage, route("workspace")))]
pub struct AddSender {
    #[transform(lowercase)]
    #[validate(
        required,
        max_length(254),
        regex(r"\A(?:[a-z0-9.!#$%&'*+/=?^_`{|}~-]+@)?(?:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.)+(?:[a-z]{2,63}|xn--[a-z0-9-]{1,59})\.?\z")
            .message("That’s not a domain or an email address."),
    )]
    name: String,
    #[validate(
        required,
        exists(
            WorkspaceRegion::region,
            filter = WorkspaceRegion::workspace_id.eq(route::<Workspace>("workspace"))
                & WorkspaceRegion::status.eq(WorkspaceRegionStatus::Active)
        )
    )]
    region: String,
}

#[derive(Serialize)]
struct RegionChoice {
    region: String,
    production: bool,
}

#[derive(db::FromRow)]
struct SentCount {
    identity_id: Uuid,
    sent: i64,
}

pub async fn index(Authenticated(user): Authenticated<User>, workspace: Workspace) -> laravel::Result<Page> {
    let identities = workspace
        .identities()
        .with_count(Identity::senders)
        .order_by(Identity::created_at.desc())
        .get()
        .await?;
    let regions = workspace
        .regions()
        .filter(WorkspaceRegion::status.eq(WorkspaceRegionStatus::Active))
        .with(WorkspaceRegion::connection_region)
        .order_by(WorkspaceRegion::region.asc())
        .get()
        .await?
        .into_iter()
        .map(|region| RegionChoice {
            production: (region.connection_region.try_loaded())
                .is_some_and(|account| account.status == RegionStatus::Production),
            region: region.region,
        })
        .collect::<Vec<_>>();

    Ok(inertia::render(
        "identities/Index",
        props! {
            identities,
            sent => sent_in_30_days(&workspace).await?,
            regions,
            can_manage => user.can(SendingPolicy::manage, &workspace).await?,
        },
    ))
}

pub async fn show(
    Authenticated(user): Authenticated<User>,
    workspace: Workspace,
    identity: Identity,
) -> laravel::Result<Page> {
    let records = identity
        .dns_records()
        .order_by(DnsRecord::purpose.asc())
        .order_by(DnsRecord::host.asc())
        .get()
        .await?;
    let senders = identity.senders().order_by(Sender::local_part.asc()).get().await?;
    let region = identity.workspace_region().first_or_fail().await?;
    let campaigns = waiting_campaigns(&identity).get().await?;

    Ok(inertia::render(
        "identities/Show",
        props! {
            records,
            senders,
            campaigns,
            configuration_set => region.config_set,
            can_manage => user.can(SendingPolicy::manage, &workspace).await?,
            identity,
        },
    ))
}

pub async fn store(
    Authenticated(user): Authenticated<User>,
    workspace: Workspace,
    Valid(form): Valid<AddSender>,
) -> laravel::Result<Redirect> {
    let name = form.name.trim_end_matches('.');
    let kind = if name.contains('@') {
        IdentityKind::Email
    } else {
        IdentityKind::Domain
    };
    let identity = actions::identities::add(&user, &workspace, kind, name, &form.region).await?;

    Ok(redirect!(show, &workspace, &identity))
}

pub async fn destroy(
    Authenticated(user): Authenticated<User>,
    workspace: Workspace,
    identity: Identity,
    ses: Inject<dyn SesGateway>,
) -> laravel::Result<Redirect> {
    user.authorize(SendingPolicy::manage, &workspace).await?;

    Audit {
        workspace_id: Some(workspace.id),
        target: Some(("identity", identity.id.to_string())),
        summary: serde_json::json!({ "name": identity.name, "region": identity.region }),
        ..Audit::new((ActorType::User, Some(user.id)), "identity.deleted")
    }
    .record()
    .await?;

    for mut campaign in waiting_campaigns(&identity).get().await? {
        actions::campaigns::pause(&mut campaign, &user).await?;
    }

    inertia::flash("toast", format!("{} was deleted.", identity.name))?;
    let (target, name, resource) = (identity.target(), identity.name.clone(), identity.tenant_resource());
    let tenant = identity.workspace_region().first_or_fail().await?.ses_tenant_name;
    identity.delete().await?;
    // SES won't delete an identity that's still associated with a tenant...
    if let Some(tenant) = tenant {
        ses.dissociate_from_tenant(&target, &tenant, &resource).await?;
    }
    ses.delete_email_identity(&target, &name).await?;

    Ok(redirect!(index, &workspace))
}

/// Campaigns that would still send from this identity, so deleting it pauses them.
fn waiting_campaigns(identity: &Identity) -> Builder<Campaign> {
    Campaign::query()
        .filter(
            Campaign::identity_id.eq(identity.id)
                & Campaign::status.is_in([CampaignStatus::Scheduled, CampaignStatus::Sending]),
        )
        .order_by(Campaign::created_at.asc())
}

async fn sent_in_30_days(workspace: &Workspace) -> laravel::Result<HashMap<Uuid, i64>> {
    let workspace_id = workspace.id;
    let since = laravel::now().timestamp() - SignedDuration::from_hours(24 * 30);

    let counts = db::query!(
        "SELECT COALESCE(messages.identity_id, campaigns.identity_id) AS identity_id, COUNT(*) AS sent
         FROM email_events
         LEFT JOIN messages ON messages.id = email_events.message_id
         LEFT JOIN campaigns ON campaigns.id = email_events.campaign_id
         WHERE email_events.workspace_id = {workspace_id} AND email_events.event_type = 'send'
           AND email_events.occurred_at > {since}
           AND COALESCE(messages.identity_id, campaigns.identity_id) IS NOT NULL
         GROUP BY 1"
    )
    .select_as::<SentCount>()
    .await?;

    Ok(counts
        .into_iter()
        .map(|count| (count.identity_id, count.sent))
        .collect())
}
