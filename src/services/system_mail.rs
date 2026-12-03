use laravel::container::Registrar;
use laravel::mail::{Email, SentMessage, Transport};

use crate::config::saas_enabled;
use crate::models::{AwsConnection, Identity, IdentityKind, IdentityStatus};
use crate::services::aws::{OutgoingEmail, SendOutcome, SesGateway};

/// Sends invitations and password resets through SES, from `SYSTEM_MAIL_FROM`.
pub struct SesameTransport;

pub fn register(app: &mut Registrar) {
    app.mail().extend("sesame", async |_, _| Ok(SesameTransport));
}

impl Transport for SesameTransport {
    async fn send(&self, email: &Email) -> laravel::Result<SentMessage> {
        let from = email.from().email().to_lowercase();
        let Some(identity) = sender(&from).await? else {
            return Err(laravel::Error::msg(format!(
                "{from} isn't verified on the AWS connection that sends system mail"
            )));
        };

        let outgoing = OutgoingEmail {
            from: email.from().to_string(),
            to: email.to().iter().map(ToString::to_string).collect(),
            cc: email.cc().iter().map(ToString::to_string).collect(),
            bcc: email.bcc().iter().map(ToString::to_string).collect(),
            reply_to: email.reply_to().iter().map(ToString::to_string).collect(),
            subject: email.subject().to_owned(),
            html: email.html().map(str::to_owned),
            text: email.text().map(str::to_owned),
            ..OutgoingEmail::default()
        };
        let ses = laravel::resolve::<dyn SesGateway>().await?;

        match ses.send_email(&identity.target(), &outgoing).await {
            SendOutcome::Accepted { message_id } => Ok(SentMessage::new(message_id)),
            outcome => Err(laravel::Error::msg(format!(
                "SES didn't accept system mail: {outcome:?}"
            ))),
        }
    }
}

/// System mail goes through the platform's own AWS connection. Without SaaS the first connection is the admin's.
async fn sender(from: &str) -> laravel::Result<Option<Identity>> {
    let connection = if saas_enabled() {
        AwsConnection::first_where(AwsConnection::workspace_id.is_null()).await?
    } else {
        AwsConnection::query()
            .order_by(AwsConnection::created_at.asc())
            .first()
            .await?
    };
    let Some(connection) = connection else {
        return Ok(None);
    };
    let domain = from.rsplit_once('@').map(|(_, domain)| domain).unwrap_or_default();

    Identity::query()
        .filter(
            Identity::aws_connection_id.eq(connection.id)
                & Identity::status.eq(IdentityStatus::Verified)
                & ((Identity::kind.eq(IdentityKind::Email) & Identity::name.eq(from))
                    | (Identity::kind.eq(IdentityKind::Domain) & Identity::name.eq(domain))),
        )
        .first()
        .await
}
