use laravel::auth::Authenticate;
use laravel::http::middleware::Throttle;
use laravel::prelude::*;

use crate::http::guards::ApiKeys;
use crate::http::handlers::api::sends;

pub fn routes(route: &mut Router) {
    route
        .middleware(Authenticate::via::<ApiKeys>())
        .middleware(Throttle::per_minute(600))
        .group(|route| {
            route.post("/send", sends::store);
        });
}
