use laravel::inertia;
use laravel::prelude::*;

use crate::actions::audience::{self, Consent, NewMember};
use crate::http::handlers::contact_lists;
use crate::models::{ConsentKind, Contact, ContactList, MarketingPolicy, MemberStatus, User, Workspace};

#[laravel::input]
#[validate(authorize(MarketingPolicy::manage, route("workspace")))]
pub struct AddContact {
    #[transform(lowercase)]
    #[validate(required, email, max_length(254))]
    email: String,
    #[validate(max_length(255))]
    name: Option<String>,
    attested: Option<bool>,
}

pub async fn store(
    workspace: Workspace,
    list: ContactList,
    Valid(form): Valid<AddContact>,
) -> laravel::Result<Redirect> {
    let member = NewMember {
        email: form.email,
        name: form.name,
        attributes: Default::default(),
    };
    let (contact, status) = audience::subscribe(
        &list,
        member,
        Consent::new(ConsentKind::Admin, form.attested == Some(true)),
    )
    .await?;

    let toast = match status {
        MemberStatus::Pending => format!("{} was asked to confirm.", contact.email),
        _ => format!("{} is subscribed.", contact.email),
    };
    inertia::flash("toast", toast)?;

    Ok(redirect!(contact_lists::show, &workspace, &list))
}

pub async fn destroy(
    Authenticated(user): Authenticated<User>,
    workspace: Workspace,
    list: ContactList,
    contact: Contact,
) -> laravel::Result<Redirect> {
    user.authorize(MarketingPolicy::manage, &workspace).await?;

    list.contacts().detach(&contact).await?;
    inertia::flash("toast", format!("{} is off the list.", contact.email))?;

    Ok(redirect!(contact_lists::show, &workspace, &list))
}
