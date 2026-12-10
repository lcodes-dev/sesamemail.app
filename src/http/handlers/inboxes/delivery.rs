use laravel::container::Inject;
use laravel::model::update;
use laravel::prelude::*;
use laravel::time::Timestamp;
use laravel::validation::invalid;
use serde::{Deserialize, Serialize};

use crate::actions;
use crate::http::handlers::inboxes;
use crate::models::{Inbox, InboxPolicy, User, Workspace};
use crate::services::aws::{MailReceiving, SesGateway};
use crate::services::dns::Dns;

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum Delivery {
    /// The domain's own MX points at SES.
    Direct,
    /// The customer's current email forwards the address to the `in.` sub-domain.
    Forward,
    /// People write to the `in.` address itself.
    Subdomain,
}

#[laravel::input]
#[validate(authorize(InboxPolicy::manage, route("workspace")))]
pub struct ChangeDelivery {
    mode: Delivery,
}

/// Switch how email reaches an inbox. Receiving directly covers the whole domain, so it changes every inbox there.
pub async fn update(
    Authenticated(user): Authenticated<User>,
    workspace: Workspace,
    mut inbox: Inbox,
    ses: Inject<dyn SesGateway>,
    receiving: Inject<dyn MailReceiving>,
    dns: Inject<dyn Dns>,
    Valid(form): Valid<ChangeDelivery>,
) -> laravel::Result<Redirect> {
    let mut domain = inbox.identity().first_or_fail().await?;

    match form.mode {
        Delivery::Direct if !domain.receives_directly => {
            let existing = actions::identities::existing_mail(&domain, &*dns).await?;
            if !existing.is_empty() {
                invalid!(mode => inboxes::already_gets_email(&domain, &existing));
            }
            actions::identities::receive_directly(&mut domain).await?;
        }
        Delivery::Direct => {}
        Delivery::Forward | Delivery::Subdomain => {
            if domain.receives_directly {
                actions::identities::stop_receiving_directly(&mut domain, &*receiving).await?;
            }
            actions::identities::receive(&user, &workspace, &domain, &*ses).await?;
        }
    }

    let forwarded = form.mode == Delivery::Forward;
    if inbox.forwarded != forwarded {
        update!(inbox {
            forwarded: forwarded,
            forward_set_up_at: None::<Timestamp>,
            forward_confirmed_at: None::<Timestamp>,
            forward_code: None::<String>,
            forward_link: None::<String>,
        })
        .await?;
    }

    Ok(redirect!(inboxes::show, &workspace, &inbox))
}
