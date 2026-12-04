use laravel::inertia::{self, Page, props};
use laravel::prelude::*;

use crate::actions::audience;
use crate::http::handlers::confirmations::{consent_from, member_status};
use crate::models::{ConsentKind, Contact, ContactList};

pub async fn show(contact: Contact, list: ContactList) -> laravel::Result<Page> {
    let status = member_status(&contact, &list).await?;

    Ok(inertia::render(
        "public/Unsubscribe",
        props! {
            list => list.name.clone(),
            email => contact.email.clone(),
            status,
            preferences_url => audience::preferences_url(&contact)?,
        },
    ))
}

/// RFC 8058 one-click: mailbox providers post here without a session, so it answers 200 however often it's called.
pub async fn store(contact: Contact, list: ContactList, request: Request) -> laravel::Result<StatusCode> {
    member_status(&contact, &list).await?;

    audience::unsubscribe(&list, &contact, consent_from(&request, ConsentKind::Unsubscribed)).await?;

    Ok(StatusCode::OK)
}
