use laravel::config::mail::MailerConfig;
use laravel::foundation::ApplicationBuilder;
use laravel::mail::Address;
use laravel::prelude::*;
use laravel::validation::InvalidInput;
use laravel::validation::PasswordRule;
use laravel::{Application, inertia, model};
use serde_json::{Value, json};
use tracing_subscriber::Layer;
use tracing_subscriber::filter::LevelFilter;

use crate::actions::sending::SendError;
use crate::config::services::Sentry;

use crate::http::middleware::HandleInertiaRequests;
use crate::models::User;
use crate::routes;
use crate::{actions, ingest, mcp, onboarding, services};

laravel::db::migrations!(fn migrations = "database/migrations");

pub fn configure() -> ApplicationBuilder {
    Application::configure()
        .with_config(|config, env| {
            if let Some(from) = env.get::<String>("SYSTEM_MAIL_FROM").filter(|from| !from.is_empty()) {
                config.mail.add_mailer("sesame", MailerConfig::custom("sesame"));
                config.mail.default = "sesame".into();
                config.mail.from = Address::new(from).with_name(config.app.name.clone());
            }
        })
        .with_logging(|logging, _| {
            logging.layer(sentry::integrations::tracing::ErrorLayer::new().with_filter(LevelFilter::ERROR));
        })
        .with_services(|app| {
            app.singleton(async |app| Ok(sentry::init(error_tracking(app.config()))));
            services::aws::register(app);
            services::system_mail::register(app);
            app.instance(PasswordRule::min(12));
            app.singleton(async |app| Ok(mcp::Mcp::new(&app.config().app.url)));
        })
        .with_migrations(migrations())
        .with_schema(laravel::db::schema!("database/schema"))
        .with_auth(|auth, _| {
            auth.session::<model::Users<User>>();
        })
        .with_ticks(|ticks, _| {
            ticks
                .every(1.seconds(), ingest::poll)
                .name("ses.ingest")
                .when(|host| host.is_worker());
            ticks
                .every(1.seconds(), onboarding::poll)
                .name("onboarding.ingest")
                .when(|host| host.is_worker());
        })
        .with_routing(|routing, _| {
            routing
                .web(routes::web::routes)
                .api(routes::api::routes)
                .api_prefix("/v1")
                .routes(routes::public::routes)
                .channels(routes::channels::routes)
                .health("/up");
        })
        .with_views(|views, config| {
            // Rybbit records any origin, localhost included, so only production may load it.
            views.share("analytics", config.app.env.is_production());
            views.share("sentry_dsn", Sentry::reporting_dsn(config));
        })
        .with_errors(|errors, _| {
            errors.render(|error: &SendError, _, status| Some(api_error(status, error.code(), error, error.details())));
            errors.render(|error: &InvalidInput, request, status| {
                let details = serde_json::to_value(error).ok()?;
                request
                    .path()
                    .starts_with("/v1/")
                    .then(|| api_error(status, "validation", error, details))
            });
        })
        .with_middleware(|middleware, _| {
            middleware.web(|web| {
                web.append(inertia::middleware(HandleInertiaRequests));
            });
        })
        .booted(async |app| {
            app.resolve::<sentry::ClientInitGuard>().await?;

            // A failure must not stop the boot, or `migrate` could never run to fix the schema...
            match actions::setup::complete_from_env().await {
                Ok(Some(admin)) => tracing::info!(email = %admin.email, "created the platform owner from ADMIN_EMAIL"),
                Ok(None) => {}
                Err(error) => tracing::warn!(%error, "couldn't create the platform owner from ADMIN_EMAIL"),
            }

            Ok(())
        })
}

fn error_tracking(config: &laravel::config::Config) -> sentry::ClientOptions {
    let dsn = Sentry::reporting_dsn(config);
    let mut options = sentry::ClientOptions::new().environment(config.app.env.as_str().to_owned());
    options.dsn = dsn.and_then(|dsn| dsn.parse().ok());
    options
}

fn api_error(status: StatusCode, code: &str, error: &dyn std::fmt::Display, details: Value) -> Response {
    let body = json!({ "error": { "code": code, "message": error.to_string(), "details": details } });

    (status, Json(body)).into_response()
}

pub fn create() -> Application {
    configure().create()
}
