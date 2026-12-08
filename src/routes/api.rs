use laravel::auth::Authenticate;
use laravel::http::middleware::Throttle;
use laravel::prelude::*;

use crate::http::guards::ApiKeys;
use crate::http::handlers::api::{domains, events, lists, messages, sends, suppressions};
use crate::http::handlers::api_docs;
use crate::http::middleware::require_marketing_api;

pub fn routes(route: &mut Router) {
    route.get("/openapi.json", api_docs::spec_json);

    route
        .middleware(Authenticate::via::<ApiKeys>())
        .middleware(Throttle::per_minute(600))
        .group(|route| {
            route.post("/send", sends::store);
            route.get("/messages", messages::index);
            route.get("/messages/{message}", messages::show);
            route.get("/domains", domains::index);
            route.get("/events", events::index);
            route.get("/suppressions", suppressions::index);
            route.post("/suppressions", suppressions::store);
            route.delete("/suppressions/{email}", suppressions::destroy);
            route.middleware(require_marketing_api).group(|route| {
                route.get("/lists", lists::index);
                route.post("/lists/{contact_list}/contacts", lists::contacts::store);
                route.delete("/lists/{contact_list}/contacts/{email}", lists::contacts::destroy);
            });
        });
}
