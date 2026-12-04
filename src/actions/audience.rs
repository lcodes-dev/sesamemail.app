use laravel::db;
use laravel::model::{create, joined, update};
use laravel::prelude::*;
use laravel::url;
use serde_json::{Map, Value};

use crate::http::handlers::{confirmations, preferences, unsubscribes};
use crate::jobs::SendConfirmation;
use crate::models::{ConsentKind, ConsentRecord, Contact, ContactList, ListMember, MemberStatus};

pub struct NewMember {
    pub email: String,
    pub name: Option<String>,
    pub attributes: Map<String, Value>,
}

/// How someone came to be on a list. `attested` means the workspace vouches they already agreed.
pub struct Consent {
    pub kind: ConsentKind,
    pub attested: bool,
    pub ip: Option<String>,
    pub user_agent: Option<String>,
    pub detail: Option<Value>,
}

impl Consent {
    pub fn new(kind: ConsentKind, attested: bool) -> Self {
        Self {
            kind,
            attested,
            ip: None,
            user_agent: None,
            detail: None,
        }
    }

    pub fn with_detail(self, detail: Value) -> Self {
        Self {
            detail: Some(detail),
            ..self
        }
    }
}

/// Adds the contact to the list, or leaves them where they are if already subscribed. A double opt-in list
/// holds them as pending until they confirm, unless the workspace attests they already agreed.
pub async fn subscribe(
    list: &ContactList,
    member: NewMember,
    consent: Consent,
) -> laravel::Result<(Contact, MemberStatus)> {
    let contact = upsert_contact(list.workspace_id, member).await?;
    let current = list
        .contacts()
        .joined()
        .find(contact.id)
        .await?
        .map(|joined| joined.join.status);

    let status = match current {
        Some(MemberStatus::Subscribed) => MemberStatus::Subscribed,
        Some(MemberStatus::Pending) if list.double_opt_in && !consent.attested => MemberStatus::Pending,
        _ if list.double_opt_in && !consent.attested => {
            set_status(list, &contact, current.is_some(), MemberStatus::Pending).await?;
            SendConfirmation {
                list_id: list.id,
                contact_id: contact.id,
            }
            .dispatch()
            .await?;
            MemberStatus::Pending
        }
        _ => {
            set_status(list, &contact, current.is_some(), MemberStatus::Subscribed).await?;
            record(&contact, Some(list), consent).await?;
            MemberStatus::Subscribed
        }
    };

    Ok((contact, status))
}

/// Confirms a pending member. Anyone already subscribed or unsubscribed stays as they are.
pub async fn confirm(list: &ContactList, contact: &Contact, consent: Consent) -> laravel::Result<bool> {
    if status_of(list, contact).await? != Some(MemberStatus::Pending) {
        return Ok(false);
    }

    set_status(list, contact, true, MemberStatus::Subscribed).await?;
    record(contact, Some(list), consent).await?;

    Ok(true)
}

/// Puts a contact who left back on the list, at their own request from the preference page.
pub async fn resubscribe(list: &ContactList, contact: &Contact, consent: Consent) -> laravel::Result<()> {
    set_status(list, contact, true, MemberStatus::Subscribed).await?;

    record(contact, Some(list), consent).await
}

/// Takes the contact off the list for good, keeping the row so nothing re-adds them by accident. Repeats are no-ops.
pub async fn unsubscribe(list: &ContactList, contact: &Contact, consent: Consent) -> laravel::Result<()> {
    if matches!(status_of(list, contact).await?, None | Some(MemberStatus::Unsubscribed)) {
        return Ok(());
    }

    list.contacts()
        .update_join_row(
            contact,
            joined!(ListMember {
                status: MemberStatus::Unsubscribed,
                unsubscribed_at: Some(laravel::now().timestamp()),
            }),
        )
        .await?;

    record(contact, Some(list), consent).await
}

pub async fn status_of(list: &ContactList, contact: &Contact) -> laravel::Result<Option<MemberStatus>> {
    Ok(list
        .contacts()
        .joined()
        .find(contact.id)
        .await?
        .map(|joined| joined.join.status))
}

/// The link that takes a contact off one list. It never expires: old emails must keep working.
pub fn unsubscribe_url(contact: &Contact, list: &ContactList) -> laravel::Result<String> {
    url::signed_route(unsubscribes::show, (contact, list))
}

pub fn preferences_url(contact: &Contact) -> laravel::Result<String> {
    url::signed_route(preferences::show, contact)
}

pub fn confirmation_url(contact: &Contact, list: &ContactList) -> laravel::Result<String> {
    url::temporary_signed_route(confirmations::show, 7.days(), (contact, list))
}

pub async fn record(contact: &Contact, list: Option<&ContactList>, consent: Consent) -> laravel::Result<()> {
    create!(ConsentRecord {
        workspace_id: contact.workspace_id,
        contact_id: contact.id,
        list_id: list.map(|list| list.id),
        kind: consent.kind,
        ip: consent.ip,
        user_agent: consent.user_agent,
        detail: consent.detail,
    })
    .await
    .map(drop)
}

async fn upsert_contact(workspace_id: laravel::str::Uuid, member: NewMember) -> laravel::Result<Contact> {
    let email = member.email.trim().to_lowercase();
    let mut contact = Contact::first_or_create(
        Contact::workspace_id.eq(workspace_id) & Contact::email.eq(&email),
        create!(Contact {
            workspace_id: workspace_id,
            email: &email,
        }),
    )
    .await?;

    let mut attributes = contact.attributes.0.clone();
    attributes.extend(member.attributes);
    let name = member
        .name
        .filter(|name| !name.trim().is_empty())
        .or(contact.name.clone());
    if attributes != contact.attributes.0 || name != contact.name {
        update!(contact {
            name: name,
            attributes: db::Json(attributes),
        })
        .await?;
    }

    Ok(contact)
}

async fn set_status(list: &ContactList, contact: &Contact, exists: bool, status: MemberStatus) -> laravel::Result<()> {
    let now = laravel::now().timestamp();
    let subscribed_at = (status == MemberStatus::Subscribed).then_some(now);
    let row = joined!(ListMember {
        status: status,
        subscribed_at: subscribed_at,
        unsubscribed_at: None,
    });

    if exists {
        list.contacts().update_join_row(contact, row).await.map(drop)
    } else {
        list.contacts().attach((contact, row)).await.map(drop)
    }
}
