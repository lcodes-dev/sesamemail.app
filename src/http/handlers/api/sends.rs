use laravel::prelude::*;
use laravel::validation::ValidRequest;
use serde_json::{Map, Value, json};

use crate::actions::sending::{self, Admitted, Origin, Outgoing, SendError};
use crate::actions::templates::{self, Rendered};
use crate::models::{ApiKey, Payload, Template, TemplateVersion, Workspace};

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
    #[validate(required_without(template), max_length(998))]
    subject: Option<String>,
    html: Option<String>,
    text: Option<String>,
    #[validate(max_length(255))]
    template: Option<String>,
    data: Option<Map<String, Value>>,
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

    let workspace = key.workspace().first_or_fail().await?;
    let (subject, html, text) = match &form.template {
        None => (form.subject.unwrap_or_default(), form.html, form.text),
        Some(_) if form.subject.is_some() || form.html.is_some() || form.text.is_some() => {
            return Err(SendError::Validation("Send a template or a subject and body, not both.".into()).into());
        }
        Some(slug) => {
            let rendered = rendered(&workspace, slug, &form.data.unwrap_or_default()).await?;
            (rendered.subject, Some(rendered.html), rendered.text)
        }
    };

    let outgoing = Outgoing {
        payload: Payload {
            from: form.from,
            to: form.to,
            cc: form.cc.unwrap_or_default(),
            bcc: form.bcc.unwrap_or_default(),
            reply_to: form.reply_to.unwrap_or_default(),
            subject,
            html,
            text,
            ..Payload::default()
        },
        region: form.region,
        client_ref: form.client_ref,
    };

    let (status, message) =
        match sending::admit(&workspace, Origin::Api(&key), outgoing, idempotency_key.as_deref()).await? {
            Admitted::Created(message) => (StatusCode::ACCEPTED, message),
            Admitted::Existing(message) => (StatusCode::OK, message),
        };
    let body = Json(json!({ "id": message.id, "state": message.state }));

    Ok((status, body).with_header("location", format!("/v1/messages/{}", message.id)))
}

/// Sends always use the approved version, so an unreviewed draft never reaches anyone.
async fn rendered(workspace: &Workspace, slug: &str, data: &Map<String, Value>) -> laravel::Result<Rendered> {
    let Some(template) = workspace.templates().filter(Template::slug.eq(slug)).first().await? else {
        return Err(SendError::Validation(format!("There's no template called {slug}.")).into());
    };
    let Some(version) = template.approved_version_id else {
        return Err(SendError::Validation(format!("The template {slug} has no approved version.")).into());
    };
    let version = TemplateVersion::find_or_fail(version).await?;

    templates::render(&version, data)
        .map_err(|error| SendError::Validation(format!("The template {slug} didn't render. {error}")).into())
}
