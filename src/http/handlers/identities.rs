pub mod dns_checks;
pub mod imports;
pub mod receiving;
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
    ActorType, Audit, Campaign, CampaignStatus, ConnectionRegion, DnsRecord, Identity, IdentityKind, IdentityStatus,
    Inbox, RegionStatus, Sender, SendingPolicy, User, WiringStatus, Workspace,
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
            ConnectionRegion::region,
            filter = ConnectionRegion::workspace_id.eq(route::<Workspace>("workspace"))
                & ConnectionRegion::wiring_status.eq(WiringStatus::Ready)
                & ConnectionRegion::archived_at.is_null()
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

/// One address the workspace uses: an address identity, a named sender at a domain, or an inbox.
#[derive(Serialize)]
struct Address {
    address: String,
    /// The identity it sends through: itself, or its domain.
    identity_id: Uuid,
    kind: IdentityKind,
    status: IdentityStatus,
    imported: bool,
    sent: Option<i64>,
    inbox: Option<InboxLink>,
}

#[derive(Serialize)]
struct InboxLink {
    id: Uuid,
    name: String,
    forwards_to: Option<String>,
}

/// A domain's `in.` sub-domain, and the records that point its mail at SES.
#[derive(Serialize)]
pub struct Receiving {
    id: Uuid,
    name: String,
    status: IdentityStatus,
    records: Vec<DnsRecord>,
}

impl Receiving {
    pub async fn of(sub_domain: &Identity) -> laravel::Result<Receiving> {
        Ok(Receiving {
            id: sub_domain.id,
            name: sub_domain.name.clone(),
            status: sub_domain.status,
            records: sub_domain
                .dns_records()
                .order_by(DnsRecord::purpose.desc())
                .order_by(DnsRecord::host.asc())
                .get()
                .await?,
        })
    }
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
        .filter(ConnectionRegion::wiring_status.eq(WiringStatus::Ready))
        .order_by(ConnectionRegion::region.asc())
        .get()
        .await?
        .into_iter()
        .map(|region| RegionChoice {
            production: region.status == RegionStatus::Production,
            region: region.region,
        })
        .collect::<Vec<_>>();
    let sent = sent_in_30_days(&workspace).await?;
    let addresses = addresses(&workspace, &identities, &sent).await?;
    let receiving = receiving(&identities).await?;

    Ok(inertia::render(
        "identities/Index",
        props! {
            identities => identities.into_iter().filter(|identity| !identity.receiving).collect::<Vec<_>>(),
            addresses,
            receiving,
            sent,
            regions,
            can_manage => user.can(SendingPolicy::manage, &workspace).await?,
        },
    ))
}

async fn addresses(
    workspace: &Workspace,
    identities: &[Identity],
    sent: &HashMap<Uuid, i64>,
) -> laravel::Result<Vec<Address>> {
    let domains: HashMap<Uuid, &Identity> = identities
        .iter()
        .filter(|identity| identity.kind == IdentityKind::Domain && !identity.receiving)
        .map(|identity| (identity.id, identity))
        .collect();
    let at_domain = |domain: &Identity, local_part: &str| Address {
        address: format!("{local_part}@{}", domain.name),
        identity_id: domain.id,
        kind: IdentityKind::Domain,
        status: domain.status,
        imported: domain.imported,
        sent: None,
        inbox: None,
    };

    let mut addresses: Vec<Address> = identities
        .iter()
        .filter(|identity| identity.kind == IdentityKind::Email)
        .map(|identity| Address {
            address: identity.name.clone(),
            identity_id: identity.id,
            kind: IdentityKind::Email,
            status: identity.status,
            imported: identity.imported,
            sent: Some(sent.get(&identity.id).copied().unwrap_or_default()),
            inbox: None,
        })
        .collect();
    for sender in Sender::query()
        .filter(Sender::workspace_id.eq(workspace.id))
        .get()
        .await?
    {
        if let Some(domain) = domains.get(&sender.identity_id) {
            addresses.push(at_domain(domain, &sender.local_part));
        }
    }
    for inbox in workspace.inboxes().order_by(Inbox::name.asc()).get().await? {
        let Some(domain) = domains.get(&inbox.identity_id) else {
            continue;
        };
        let link = InboxLink {
            id: inbox.id,
            forwards_to: inbox.forwarded.then(|| inbox.receiving_address(&domain.name)),
            name: inbox.name.clone(),
        };
        let address = inbox.address(&domain.name);
        match addresses.iter_mut().find(|row| row.address == address) {
            Some(row) => row.inbox = Some(link),
            None => addresses.push(Address {
                inbox: Some(link),
                ..at_domain(domain, &inbox.local_part)
            }),
        }
    }
    addresses.sort_by(|a, b| (a.inbox.is_none(), &a.address).cmp(&(b.inbox.is_none(), &b.address)));

    Ok(addresses)
}

/// Each domain that receives email, keyed by the domain's id.
async fn receiving(identities: &[Identity]) -> laravel::Result<HashMap<Uuid, Receiving>> {
    let mut receiving = HashMap::new();
    for sub_domain in identities.iter().filter(|identity| identity.receiving) {
        let Some(domain) = identities.iter().find(|domain| {
            !domain.receiving
                && domain.region == sub_domain.region
                && Identity::receiving_for(&domain.name) == sub_domain.name
        }) else {
            continue;
        };
        receiving.insert(domain.id, Receiving::of(sub_domain).await?);
    }

    Ok(receiving)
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
    let region = identity.connection_region().first_or_fail().await?;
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
    ses: Inject<dyn SesGateway>,
    Valid(form): Valid<AddSender>,
) -> laravel::Result<Redirect> {
    let name = form.name.trim_end_matches('.');
    let kind = if name.contains('@') {
        IdentityKind::Email
    } else {
        IdentityKind::Domain
    };
    let identity = actions::identities::add(&user, &workspace, kind, name, &form.region, false, &*ses).await?;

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
    let (target, name, imported) = (identity.target(), identity.name.clone(), identity.imported);
    identity.delete().await?;
    if !imported {
        ses.delete_email_identity(&target, &name).await?;
    }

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
