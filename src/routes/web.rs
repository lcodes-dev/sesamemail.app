use laravel::auth::Authenticate;
use laravel::prelude::*;

use crate::http::handlers::{dashboard, home};
use crate::http::middleware::resolve_membership;

pub fn routes(route: &mut Router) {
    route.middleware(Authenticate).group(|route| {
        route.get("/", home::show);

        route.middleware(resolve_membership).group(|route| {
            route.get("/w/{workspace}", dashboard::show);
        });
    });

    route.fallback(async || laravel::abort(404));
}
