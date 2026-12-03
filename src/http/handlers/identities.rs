pub mod dns_checks;
pub mod senders;

use laravel::inertia::{self, Page, props};
use laravel::prelude::*;

use crate::actions;
use crate::models::{
    ActorType, Audit, DnsRecord, Identity, IdentityKind, IdentityPolicy, Sender, User, Workspace, WorkspaceRegion,
    WorkspaceRegionStatus,
};
use crate::services::aws::SesGateway;

#[laravel::input]
#[validate(authorize(IdentityPolicy::manage, route("workspace")))]
pub struct AddDomain {
    #[transform(lowercase)]
    #[validate(
        required,
        max_length(253),
        regex(r"\A(?:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.)+(?:[a-z]{2,63}|xn--[a-z0-9-]{1,59})\.?\z"),
        label = "domain"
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

pub async fn index(Authenticated(user): Authenticated<User>, workspace: Workspace) -> laravel::Result<Page> {
    let identities = workspace
        .identities()
        .with(Identity::dns_records)
        .with_count(Identity::senders)
        .order_by(Identity::created_at.desc())
        .get()
        .await?;
    let regions = workspace
        .regions()
        .filter(WorkspaceRegion::status.eq(WorkspaceRegionStatus::Active))
        .order_by(WorkspaceRegion::region.asc())
        .pluck(WorkspaceRegion::region)
        .await?;

    Ok(inertia::render(
        "identities/Index",
        props! {
            identities,
            regions,
            can_manage => user.can(IdentityPolicy::manage, &workspace).await?,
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

    Ok(inertia::render(
        "identities/Show",
        props! {
            records,
            senders,
            configuration_set => region.config_set,
            can_manage => user.can(IdentityPolicy::manage, &workspace).await?,
            identity,
        },
    ))
}

pub async fn store(
    Authenticated(user): Authenticated<User>,
    workspace: Workspace,
    Valid(form): Valid<AddDomain>,
) -> laravel::Result<Redirect> {
    let name = form.name.trim_end_matches('.');
    let identity = actions::identities::add(&user, &workspace, IdentityKind::Domain, name, &form.region).await?;

    Ok(redirect!(show, &workspace, &identity))
}

pub async fn destroy(
    Authenticated(user): Authenticated<User>,
    workspace: Workspace,
    identity: Identity,
    ses: Inject<dyn SesGateway>,
) -> laravel::Result<Redirect> {
    user.authorize(IdentityPolicy::manage, &workspace).await?;

    Audit {
        workspace_id: Some(workspace.id),
        target: Some(("identity", identity.id.to_string())),
        summary: serde_json::json!({ "name": identity.name, "region": identity.region }),
        ..Audit::new((ActorType::User, Some(user.id)), "identity.deleted")
    }
    .record()
    .await?;

    inertia::flash("toast", format!("{} was deleted.", identity.name))?;
    let (target, name) = (identity.target(), identity.name.clone());
    identity.delete().await?;
    ses.delete_email_identity(&target, &name).await?;

    Ok(redirect!(index, &workspace))
}
