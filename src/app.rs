use laravel::foundation::ApplicationBuilder;
use laravel::{Application, inertia, model};

use crate::http::middleware::HandleInertiaRequests;
use crate::models::User;
use crate::routes;
use crate::{actions, aws};

pub fn configure() -> ApplicationBuilder {
    Application::configure()
        .with_providers(|providers| {
            providers.add(contracts::Defaults);
            #[cfg(feature = "saas")]
            providers.add(saas::Provider);
        })
        .with_services(aws::register)
        .with_migrations(laravel::db::migrations!("database/migrations"))
        .with_schema(laravel::db::schema!("database/schema"))
        .with_auth(|auth, _| {
            auth.session::<model::Users<User>>();
        })
        .with_routing(|routing, _| {
            routing
                .web(routes::web::routes)
                .api(routes::api::routes)
                .channels(routes::channels::routes)
                .health("/up");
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

pub fn create() -> Application {
    configure().create()
}
