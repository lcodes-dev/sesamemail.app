use laravel::container::Registrar;
use laravel::mail::{Email, SentMessage, Transport};
use lettre::address::{Address, Envelope};
use lettre::transport::smtp::authentication::Credentials;
use lettre::transport::smtp::client::{Tls, TlsParameters};
use lettre::{AsyncSmtpTransport, AsyncTransport, Tokio1Executor};

use crate::config;

/// Sends Sesame's own mail through any SMTP server, selected with `MAIL_MAILER=smtp`.
pub struct SmtpTransport(AsyncSmtpTransport<Tokio1Executor>);

pub fn register(app: &mut Registrar) {
    app.mail().extend("smtp", async |app, _| {
        SmtpTransport::new(app.config().section::<config::Smtp>())
    });
}

impl SmtpTransport {
    fn new(config: &config::Smtp) -> laravel::Result<Self> {
        let tls = TlsParameters::new(config.host.clone())?;
        let tls = match config.scheme.as_str() {
            "smtps" => Tls::Wrapper(tls),
            _ => Tls::Opportunistic(tls),
        };
        let mut transport = AsyncSmtpTransport::<Tokio1Executor>::builder_dangerous(&config.host)
            .port(config.port)
            .tls(tls);
        if let (Some(username), Some(password)) = (&config.username, &config.password) {
            transport = transport.credentials(Credentials::new(username.clone(), password.clone()));
        }

        Ok(Self(transport.build()))
    }
}

impl Transport for SmtpTransport {
    async fn send(&self, email: &Email) -> laravel::Result<SentMessage> {
        let recipients = email.to().iter().chain(email.cc()).chain(email.bcc());
        let envelope = Envelope::new(
            Some(address(email.from().email())?),
            recipients
                .map(|to| address(to.email()))
                .collect::<laravel::Result<_>>()?,
        )?;

        self.0.send_raw(&envelope, &email.to_mime().await?).await?;

        Ok(SentMessage::new(email.id()))
    }
}

fn address(email: &str) -> laravel::Result<Address> {
    Ok(email.parse()?)
}
