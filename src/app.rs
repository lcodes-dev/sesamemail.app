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
            if let Some(admin) = actions::setup::complete_from_env().await? {
                tracing::info!(email = %admin.email, "created the platform owner from ADMIN_EMAIL");
            }

            Ok(())
        })
}

pub fn create() -> Application {
    configure().create()
}
