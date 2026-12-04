use std::collections::HashMap;

use laravel::inertia::{self, Page, props};
use laravel::prelude::*;
use laravel::str::Uuid;
use laravel::validation::ValidRequest;
use serde::Serialize;

use crate::actions::audience;
use crate::http::handlers::confirmations::consent_from;
use crate::models::{ConsentKind, Contact, MemberStatus};

#[laravel::input]
#[validate(anyone)]
pub struct Choices {
    lists: HashMap<Uuid, bool>,
}

#[derive(Serialize)]
struct Choice {
    id: Uuid,
    name: String,
    description: Option<String>,
    subscribed: bool,
}

/// Every list the contact has been on, so they can leave or come back to each one.
pub async fn show(contact: Contact) -> laravel::Result<Page> {
    let lists = contact.lists().joined().get().await?;
    let choices: Vec<Choice> = lists
        .into_iter()
        .map(|list| Choice {
            subscribed: list.join.status == MemberStatus::Subscribed,
            id: list.id,
            name: list.name.clone(),
            description: list.description.clone(),
        })
        .collect();

    Ok(inertia::render(
        "public/Preferences",
        props! { email => contact.email, lists => choices },
    ))
}

pub async fn update(contact: Contact, input: ValidRequest<Choices>) -> laravel::Result<Redirect> {
    let (form, request) = input.into_parts();
    for list in contact.lists().joined().get().await? {
        let Some(&wanted) = form.lists.get(&list.id) else {
            continue;
        };
        let subscribed = list.join.status == MemberStatus::Subscribed;

        if wanted && !subscribed {
            audience::resubscribe(&list, &contact, consent_from(&request, ConsentKind::Form)).await?;
        } else if !wanted && subscribed {
            audience::unsubscribe(&list, &contact, consent_from(&request, ConsentKind::Unsubscribed)).await?;
        }
    }

    Ok(Redirect::back())
}
