use laravel::auth::Authenticate;
use laravel::prelude::*;

use crate::http::handlers::{admin, dashboard, home, setup};
use crate::http::middleware::{ensure_setup_pending, require_platform_role, resolve_membership};

pub fn routes(route: &mut Router) {
    route.middleware(ensure_setup_pending).group(|route| {
        route.get("/setup", setup::create);
        route.post("/setup", setup::store);
    });

    route.middleware(Authenticate).group(|route| {
        route.get("/", home::show);

        route.middleware(resolve_membership).group(|route| {
            route.get("/w/{workspace}", dashboard::show);
        });

        route.middleware(require_platform_role).group(|route| {
            route.get("/admin", admin::overview::show);
        });
    });

    route.fallback(async || laravel::abort(404));
}
