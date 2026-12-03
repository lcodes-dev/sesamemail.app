use laravel::foundation::ApplicationBuilder;
use laravel::prelude::*;
use laravel::validation::InvalidInput;
use laravel::{Application, inertia, model};
use serde_json::{Value, json};

use crate::actions::sending::SendError;

use crate::http::middleware::HandleInertiaRequests;
use crate::models::User;
use crate::routes;
use crate::{actions, services};

pub fn configure() -> ApplicationBuilder {
    Application::configure()
        .with_services(services::aws::register)
        .with_migrations(laravel::db::migrations!("database/migrations"))
        .with_schema(laravel::db::schema!("database/schema"))
        .with_auth(|auth, _| {
            auth.session::<model::Users<User>>();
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
        .booted(async |_| {
            // A failure must not stop the boot, or `migrate` could never run to fix the schema...
            match actions::setup::complete_from_env().await {
                Ok(Some(admin)) => tracing::info!(email = %admin.email, "created the platform owner from ADMIN_EMAIL"),
                Ok(None) => {}
                Err(error) => tracing::warn!(%error, "couldn't create the platform owner from ADMIN_EMAIL"),
            }

            Ok(())
        })
}

fn api_error(status: StatusCode, code: &str, error: &dyn std::fmt::Display, details: Value) -> Response {
    let body = json!({ "error": { "code": code, "message": error.to_string(), "details": details } });

    (status, Json(body)).into_response()
}

pub fn create() -> Application {
    configure().create()
}
