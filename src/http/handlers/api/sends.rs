use laravel::prelude::*;
use laravel::validation::ValidRequest;
use serde_json::json;

use crate::actions::sending::{self, Admitted, Origin, Outgoing, SendError};
use crate::models::{ApiKey, Payload};

#[laravel::input]
#[validate(anyone)]
pub struct SendEmail {
    #[validate(required, max_length(320))]
    from: String,
    #[validate(required, each(email, max_length(254)))]
    #[transform(lowercase)]
    to: Vec<String>,
    #[validate(each(email, max_length(254)))]
    #[transform(lowercase)]
    cc: Option<Vec<String>>,
    #[validate(each(email, max_length(254)))]
    #[transform(lowercase)]
    bcc: Option<Vec<String>>,
    #[validate(each(email, max_length(254)))]
    reply_to: Option<Vec<String>>,
    #[validate(required, max_length(998))]
    subject: String,
    html: Option<String>,
    text: Option<String>,
    #[validate(max_length(255))]
    client_ref: Option<String>,
    #[validate(max_length(32))]
    region: Option<String>,
}

pub async fn store(
    Authenticated(key): Authenticated<ApiKey>,
    input: ValidRequest<SendEmail>,
) -> laravel::Result<Response> {
    let (form, request) = input.into_parts();
    let idempotency_key = request.header("idempotency-key").map(str::to_owned);
    if idempotency_key.as_ref().is_some_and(|key| key.len() > 255) {
        return Err(SendError::Validation("The Idempotency-Key header can be at most 255 characters.".into()).into());
    }

    let outgoing = Outgoing {
        payload: Payload {
            from: form.from,
            to: form.to,
            cc: form.cc.unwrap_or_default(),
            bcc: form.bcc.unwrap_or_default(),
            reply_to: form.reply_to.unwrap_or_default(),
            subject: form.subject,
            html: form.html,
            text: form.text,
            headers: Vec::new(),
        },
        region: form.region,
        client_ref: form.client_ref,
    };

    let workspace = key.workspace().first_or_fail().await?;
    let (status, message) =
        match sending::admit(&workspace, Origin::Api(&key), outgoing, idempotency_key.as_deref()).await? {
            Admitted::Created(message) => (StatusCode::ACCEPTED, message),
            Admitted::Existing(message) => (StatusCode::OK, message),
        };
    let body = Json(json!({ "id": message.id, "state": message.state }));

    Ok((status, body).with_header("location", format!("/v1/messages/{}", message.id)))
}
