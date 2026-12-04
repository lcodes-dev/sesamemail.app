use laravel::prelude::*;
use serde_json::{Map, Value, json};

use crate::actions::audience::{self, Consent, NewMember};
use crate::http::handlers::api::require;
use crate::models::{ApiKey, ConsentKind, Contact, ContactList, Scope};

#[laravel::input]
#[validate(anyone)]
pub struct UpsertContact {
    #[transform(lowercase)]
    #[validate(required, email, max_length(254))]
    email: String,
    #[validate(max_length(255))]
    name: Option<String>,
    attributes: Option<Map<String, Value>>,
    consent: Option<Map<String, Value>>,
}

pub async fn store(
    Authenticated(key): Authenticated<ApiKey>,
    list: ContactList,
    Valid(form): Valid<UpsertContact>,
) -> laravel::Result<Json<Value>> {
    require(&key, Scope::Full)?;
    owned(&key, &list)?;

    let consent = match form.consent {
        Some(given) => Consent {
            ip: text(&given, "ip"),
            user_agent: text(&given, "user_agent"),
            ..Consent::new(ConsentKind::Api, given.get("attested") == Some(&Value::Bool(true)))
        }
        .with_detail(Value::Object(given)),
        None => Consent::new(ConsentKind::Api, false),
    };
    let member = NewMember {
        email: form.email,
        name: form.name,
        attributes: form.attributes.unwrap_or_default(),
    };
    let (contact, status) = audience::subscribe(&list, member, consent).await?;

    Ok(Json(json!({ "contact": contact, "status": status })))
}

pub async fn destroy(
    Authenticated(key): Authenticated<ApiKey>,
    list: ContactList,
    Params((_, email)): Params<(String, String)>,
) -> laravel::Result<StatusCode> {
    require(&key, Scope::Full)?;
    owned(&key, &list)?;

    if let Some(contact) =
        Contact::first_where(Contact::workspace_id.eq(key.workspace_id) & Contact::email.eq(email.to_lowercase()))
            .await?
    {
        list.contacts().detach(&contact).await?;
    }

    Ok(StatusCode::NO_CONTENT)
}

fn text(consent: &Map<String, Value>, key: &str) -> Option<String> {
    consent.get(key).and_then(Value::as_str).map(str::to_owned)
}

fn owned(key: &ApiKey, list: &ContactList) -> laravel::Result<()> {
    if list.workspace_id == key.workspace_id {
        Ok(())
    } else {
        Err(laravel::abort(404))
    }
}
