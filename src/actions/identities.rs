use laravel::model::{create, update};
use laravel::time::Timestamp;
use laravel::validation::invalid;
use laravel::workflow::{self, Started};

use crate::models::{
    ActorType, Audit, AwsConnection, ConnectionRegion, DnsRecord, ExpectedRecord, Identity, IdentityKind,
    IdentityStatus, RecordPurpose, RecordStatus, User, WiringStatus, Workspace,
};
use crate::services::aws::{MailReceiving, SesGateway, Target, step_error};
use crate::services::dns::Dns;
use crate::workflows::{EnableReceiving, VerifyIdentity, check_now, rule_name};

pub async fn add(
    user: &User,
    workspace: &Workspace,
    kind: IdentityKind,
    name: &str,
    region: &str,
    receiving: bool,
    ses: &dyn SesGateway,
) -> laravel::Result<Identity> {
    let connection_region = workspace
        .regions()
        .filter(ConnectionRegion::region.eq(region))
        .first_or_fail()
        .await?;

    if let Some(existing) = Identity::taken(connection_region.aws_connection_id, region, name).await? {
        let message = if existing.workspace_id == workspace.id {
            format!("{name} is already added in {region}.")
        } else {
            format!("{name} is already in use by another workspace in {region}.")
        };
        invalid!(name => message);
    }

    let target = Target {
        connection: connection_region.aws_connection_id,
        region: region.to_owned(),
    };
    let imported = ses.email_identity(&target, name).await?.is_some();

    let identity = create!(Identity {
        workspace_id: workspace.id,
        connection_region_id: connection_region.id,
        aws_connection_id: connection_region.aws_connection_id,
        region: region,
        kind: kind,
        name: name,
        imported: imported,
        receiving: receiving,
        status: IdentityStatus::Pending,
        verify_deadline_at: Identity::verify_deadline().await?,
    })
    .await?;

    Audit {
        workspace_id: Some(workspace.id),
        target: Some(("identity", identity.id.to_string())),
        summary: serde_json::json!({ "name": name, "kind": kind, "region": region }),
        ..Audit::new((ActorType::User, Some(user.id)), "identity.added")
    }
    .record()
    .await?;

    verify(&identity).await?;

    Ok(identity)
}

/// Receives a verified domain's email at its `in.` sub-domain, which verifies like any domain.
pub async fn receive(
    user: &User,
    workspace: &Workspace,
    domain: &Identity,
    ses: &dyn SesGateway,
) -> laravel::Result<Identity> {
    let name = Identity::receiving_for(&domain.name);
    if let Some(existing) = Identity::taken(domain.aws_connection_id, &domain.region, &name).await?
        && existing.workspace_id == workspace.id
        && existing.receiving
    {
        return Ok(existing);
    }

    let identity = add(user, workspace, IdentityKind::Domain, &name, &domain.region, true, ses).await?;
    enable_receiving(&identity).await?;

    Ok(identity)
}

/// Receiving that failed for lack of permissions tries again once the stack grants them.
pub async fn retry_receiving(connection: &AwsConnection) -> laravel::Result<()> {
    if connection.permissions_outdated() {
        return Ok(());
    }
    let failed = connection
        .regions()
        .filter(ConnectionRegion::receiving_status.eq(WiringStatus::Failed))
        .pluck(ConnectionRegion::id)
        .await?;
    let sub_domains = Identity::query()
        .filter(
            (Identity::receiving.eq(true) | Identity::receives_directly.eq(true))
                & Identity::connection_region_id.is_in(failed),
        )
        .get()
        .await?;

    for sub_domain in sub_domains {
        enable_receiving(&sub_domain).await?;
    }

    Ok(())
}

/// Mail servers the domain already hands its email to: someone's mailbox, which receiving directly would cut off.
pub async fn existing_mail(domain: &Identity, dns: &dyn Dns) -> laravel::Result<Vec<String>> {
    let expected = ExpectedRecord::inbound_mx(&domain.name, &domain.region);
    let answers = dns.lookup(expected.record_type, &domain.name).await.unwrap_or_default();

    Ok(answers
        .into_iter()
        .filter(|answer| !expected.satisfied_by(std::slice::from_ref(answer)))
        .collect())
}

/// Every address on the domain reaches Sesame once its own MX points at SES.
pub async fn receive_directly(domain: &mut Identity) -> laravel::Result<()> {
    let expected = ExpectedRecord::inbound_mx(&domain.name, &domain.region);
    update!(domain {
        receives_directly: true
    })
    .await?;
    domain
        .dns_records()
        .filter(DnsRecord::purpose.eq(RecordPurpose::InboundMx))
        .delete()
        .await?;
    create!(DnsRecord {
        identity_id: domain.id,
        purpose: expected.purpose,
        record_type: expected.record_type,
        host: expected.host,
        value: expected.value,
        priority: expected.priority,
        status: RecordStatus::Pending,
    })
    .await?;

    enable_receiving(domain).await
}

/// Back to receiving through the `in.` sub-domain; the domain's MX is the customer's to change back.
pub async fn stop_receiving_directly(domain: &mut Identity, receiving: &dyn MailReceiving) -> laravel::Result<()> {
    let region = domain.connection_region().first_or_fail().await?;
    if let Some(rule_set) = &region.inbound_rule_set {
        receiving
            .delete_receipt_rule(&domain.target(), rule_set, &rule_name(domain))
            .await
            .map_err(step_error)?;
    }
    domain
        .dns_records()
        .filter(DnsRecord::purpose.eq(RecordPurpose::InboundMx))
        .delete()
        .await?;

    update!(domain {
        receives_directly: false
    })
    .await
    .map(drop)
}

pub async fn enable_receiving(sub_domain: &Identity) -> laravel::Result<()> {
    let run = EnableReceiving {
        identity_id: sub_domain.id,
    };
    let key = run.unique_key();

    run.start().unique(key).await.map(drop)
}

pub async fn restart(identity: &mut Identity) -> laravel::Result<()> {
    update!(identity {
        status: IdentityStatus::Pending,
        last_error: None::<String>,
        check_attempts: 0,
        next_check_at: None::<Timestamp>,
        verify_deadline_at: Identity::verify_deadline().await?,
    })
    .await?;

    verify(identity).await
}

/// SES can't resend a verification email, but creating the identity again sends a fresh link. An imported
/// identity isn't Sesame's to delete, so it's only checked again.
pub async fn resend(identity: &mut Identity, ses: &dyn SesGateway) -> laravel::Result<()> {
    if !identity.imported {
        ses.delete_email_identity(&identity.target(), &identity.name).await?;
    }

    let run = VerifyIdentity {
        identity_id: identity.id,
    };
    let key = run.unique_key();
    if let Started::Existing(run_id) = run.start().unique(key).claim(check_now(identity.id)).await? {
        workflow::cancel(run_id)
            .reason("resending the verification email")
            .await?;
    }

    restart(identity).await
}

pub async fn verify(identity: &Identity) -> laravel::Result<()> {
    let run = VerifyIdentity {
        identity_id: identity.id,
    };
    let key = run.unique_key();

    run.start().unique(key).claim(check_now(identity.id)).await.map(drop)
}
