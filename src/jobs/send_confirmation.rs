use laravel::mail;
use laravel::model::joined;
use laravel::queue::{Queueable, job};
use laravel::str::Uuid;

use crate::actions::audience;
use crate::actions::sending::{self, Origin, Outgoing, SendError};
use crate::mail::ConfirmSubscription;
use crate::models::{Contact, ContactList, ListMember, MemberStatus, Payload, Workspace};

/// The double opt-in email, sent through the workspace's own pipeline from the list's sender.
#[derive(Queueable)]
pub struct SendConfirmation {
    pub list_id: Uuid,
    pub contact_id: Uuid,
}

#[job]
impl SendConfirmation {
    async fn handle(self) -> laravel::Result<()> {
        let (Some(list), Some(contact)) = (
            ContactList::find(self.list_id).await?,
            Contact::find(self.contact_id).await?,
        ) else {
            return Ok(());
        };
        let Some(from) = list.from_address.clone() else {
            return Ok(());
        };
        if audience::status_of(&list, &contact).await? != Some(MemberStatus::Pending) {
            return Ok(());
        }

        let email = mail::render(ConfirmSubscription {
            list: list.name.clone(),
            url: audience::confirmation_url(&contact, &list)?,
        })?;
        let outgoing = Outgoing {
            payload: Payload {
                from,
                to: vec![contact.email.clone()],
                subject: email.subject().to_owned(),
                html: email.html().map(str::to_owned),
                text: email.text().map(str::to_owned),
                ..Payload::default()
            },
            region: None,
            client_ref: None,
        };
        let workspace = Workspace::find_or_fail(list.workspace_id).await?;

        match sending::admit(&workspace, Origin::System, outgoing, None).await {
            Ok(_) => {}
            Err(error) => match error.downcast_ref::<SendError>() {
                Some(refused) => {
                    tracing::warn!(list = %list.id, contact = %contact.id, %refused, "confirmation email refused");
                    return Ok(());
                }
                None => return Err(error),
            },
        }

        let sent = joined!(ListMember {
            confirm_sent_at: Some(laravel::now().timestamp()),
        });

        list.contacts().update_join_row(&contact, sent).await.map(drop)
    }
}
