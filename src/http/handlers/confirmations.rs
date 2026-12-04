use laravel::inertia::{self, Page, props};
use laravel::prelude::*;

use crate::actions::audience::{self, Consent};
use crate::models::{ConsentKind, Contact, ContactList, MemberStatus};

/// A confirmation link only shows a button: mail scanners open links, and that mustn't count as consent.
pub async fn show(contact: Contact, list: ContactList) -> laravel::Result<Page> {
    let status = member_status(&contact, &list).await?;

    Ok(inertia::render(
        "public/Confirmation",
        props! { list => list.name, email => contact.email, status },
    ))
}

pub async fn store(contact: Contact, list: ContactList, request: Request) -> laravel::Result<Redirect> {
    member_status(&contact, &list).await?;

    audience::confirm(&list, &contact, consent_from(&request, ConsentKind::Confirmed)).await?;

    Ok(Redirect::back())
}

/// The contact's status on a list of their own workspace; anything else is a link that doesn't exist.
pub async fn member_status(contact: &Contact, list: &ContactList) -> laravel::Result<MemberStatus> {
    if contact.workspace_id != list.workspace_id {
        return Err(laravel::abort(404));
    }

    audience::status_of(list, contact)
        .await?
        .ok_or_else(|| laravel::abort(404))
}

pub fn consent_from(request: &Request, kind: ConsentKind) -> Consent {
    Consent {
        ip: Some(request.ip().to_string()),
        user_agent: request.header("user-agent").map(str::to_owned),
        ..Consent::new(kind, true)
    }
}
