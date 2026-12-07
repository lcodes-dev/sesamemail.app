use laravel::auth::{Authenticate, RedirectIfAuthenticated};
use laravel::http::middleware::ValidateSignature;
use laravel::prelude::*;
use laravel::routing::resource;

use crate::http::handlers::{
    access_tokens, admin, ai_connections, api_docs, api_keys, aws_connections, billing_portals, campaigns, checkouts,
    confirmations, connection_regions, contact_lists, dashboard, developers, events, home, identities, invitations,
    limit_requests, memberships, oauth, password_resets, preferences, production_access_requests, sending_limits,
    sessions, settings, setup, signed_password_resets, suppressions, template_assets, templates, unsubscribes,
    webhooks,
};
use crate::http::middleware::{ensure_setup_pending, require_platform_role, resolve_membership};

pub fn routes(route: &mut Router) {
    route.middleware(ensure_setup_pending).group(|route| {
        route.get("/setup", setup::create);
        route.post("/setup", setup::store);
    });

    route.middleware(RedirectIfAuthenticated).group(|route| {
        route.get("/login", sessions::create);
        route.post("/login", sessions::store);
        route.get("/forgot-password", password_resets::create);
        route.post("/forgot-password", password_resets::store);
        route.get("/reset-password/{token}", password_resets::edit);
        route.post("/reset-password", password_resets::update);
    });

    route.middleware(ValidateSignature).group(|route| {
        route.get("/password-resets/{user}", signed_password_resets::edit);
        route.post("/password-resets/{user}", signed_password_resets::update);
        route.get("/c/{contact}/{contact_list}", confirmations::show);
        route.post("/c/{contact}/{contact_list}", confirmations::store);
        route.get("/u/{contact}/{contact_list}", unsubscribes::show);
        route.get("/p/{contact}", preferences::show);
        route.put("/p/{contact}", preferences::update);
    });

    route.get("/docs/api", api_docs::show);
    route.get("/invitations/{token}", invitations::show);
    route.post("/invitations/{token}", invitations::store);

    route.middleware(Authenticate).group(|route| {
        route.get("/", home::show);
        route.delete("/logout", sessions::destroy);
        route.get("/oauth/authorize", oauth::authorizations::create);
        route.post("/oauth/authorize", oauth::authorizations::store);

        route.middleware(resolve_membership).group(|route| {
            route.get("/w/{workspace}", dashboard::show);

            route.prefix("/w/{workspace}").scope_bindings().group(|route| {
                resource!(aws_connections::{create, store, show});
                resource!(aws_connections::verifications::{store});
                resource!(identities::{index, show, store, destroy});
                resource!(identities::dns_checks::{store});
                resource!(identities::senders::{store, destroy});
                resource!(identities::test_sends::{store});
                resource!(identities::resends::{store});
                resource!(production_access_requests::{store});
                resource!(sending_limits::{show}).single();
                resource!(limit_requests::{store});
                resource!(developers::{show}).single();
                resource!(api_keys::{index, store, destroy});
                resource!(access_tokens::{index, store});
                route
                    .delete("/access-tokens/{personal_access_token}", access_tokens::destroy)
                    .without_scoped_bindings();
                route
                    .delete("/ai-connections/{oauth_client}", ai_connections::destroy)
                    .without_scoped_bindings();
                resource!(suppressions::{index, store, destroy});
                resource!(events::{index});
                resource!(webhooks::{index, store, update, destroy});
                resource!(webhooks::tests::{store});
                resource!(webhooks::retries::{store});
                resource!(contact_lists::{index, show, store, update, destroy});
                resource!(contact_lists::contacts::{store, destroy});
                resource!(contact_lists::contact_imports::{store});
                resource!(templates::{index, show, store, update, destroy});
                resource!(templates::approvals::{store});
                resource!(templates::test_sends::{store});
                resource!(templates::preview_shares::{store});
                resource!(template_assets::{store, destroy});
                resource!(campaigns::{index, show, store, update, destroy});
                resource!(campaigns::launches::{store});
                resource!(campaigns::pause::{store, destroy}).single();
                resource!(campaigns::cancellations::{store});
                resource!(campaigns::retries::{store});
                resource!(campaigns::discards::{store});
                route.post("/webhook-secret-rotations", webhooks::secret_rotations::store);

                route.get("/settings", settings::show);
                route.get("/settings/aws", settings::aws::show);
                resource!(connection_regions::{store});
                resource!(memberships::{store, update, destroy});
                resource!(checkouts::{store});
                resource!(billing_portals::{store});
                route.redirect("/direct-sending", "/w/{workspace}/developers");
                route.redirect("/ai-connections", "/w/{workspace}/developers");
                route.redirect("/regions", "/w/{workspace}/settings");
            });
        });

        route.middleware(require_platform_role).prefix("/admin").group(|route| {
            use admin::{
                dead_letter_replays, impersonation, limit_requests, operator_acceptances, overview, settings, tenants,
            };

            route.get("/", overview::show);
            resource!(settings::{show}).single();
            route.redirect("/platform-connection", "/admin/settings");
            route.redirect("/ingest", "/admin/settings");
            resource!(operator_acceptances::{store});
            resource!(dead_letter_replays::{store});
            resource!(tenants::{index, store});
            route.prefix("/tenants/{workspace}").group(|route| {
                route.get("/", tenants::show);
                route.post("/pause", tenants::pause::store);
                route.delete("/pause", tenants::pause::destroy);
                route.post("/suspension", tenants::suspension::store);
                route.delete("/suspension", tenants::suspension::destroy);
                route.post("/quotas", tenants::quotas::store);
                route.post("/impersonation", tenants::impersonation::store);
            });
            route.delete("/impersonation", impersonation::destroy);
            resource!(limit_requests::{index});
            resource!(limit_requests::decisions::{store});
        });
    });

    route.fallback(async || laravel::abort(404));
}
