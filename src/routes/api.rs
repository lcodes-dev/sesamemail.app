use laravel::auth::Authenticate;
use laravel::http::middleware::Throttle;
use laravel::prelude::*;

use crate::http::guards::ApiKeys;
use crate::http::handlers::api::{domains, messages, sends};

pub fn routes(route: &mut Router) {
    route
        .middleware(Authenticate::via::<ApiKeys>())
        .middleware(Throttle::per_minute(600))
        .group(|route| {
            route.post("/send", sends::store);
            route.get("/messages", messages::index);
            route.get("/messages/{message}", messages::show);
            route.get("/domains", domains::index);
        });
}
