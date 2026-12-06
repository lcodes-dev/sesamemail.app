pub mod contacts;

use laravel::prelude::*;
use serde_json::{Value, json};

use crate::models::{ApiKey, ContactList, MemberStatus};

pub async fn index(Authenticated(key): Authenticated<ApiKey>) -> laravel::Result<Json<Value>> {
    let lists = ContactList::query()
        .filter(ContactList::workspace_id.eq(key.workspace_id))
        .order_by(ContactList::name.asc())
        .with_count(
            ContactList::contacts
                .query(|contacts| contacts.filter(crate::models::ListMember::status.eq(MemberStatus::Subscribed))),
        )
        .get()
        .await?;

    Ok(Json(json!({ "data": lists })))
}
