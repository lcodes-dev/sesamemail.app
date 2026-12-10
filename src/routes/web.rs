use laravel::auth::{Authenticate, RedirectIfAuthenticated, RequireVerifiedEmail};
use laravel::http::middleware::{Throttle, ValidateSignature};
use laravel::prelude::*;
use laravel::routing::resource;

use crate::http::handlers::{
    access_tokens, admin, ai_connections, api_docs, api_keys, aws_connections, billing_portals, campaigns, checkouts,
    confirmations, connection_regions, contact_lists, conversations, dashboard, developers, email_verifications,
    events, home, identities, inboxes, invitations, memberships, oauth, password_resets, preferences,
    production_access_requests, registrations, saved_replies, sending_pause, sessions, settings, setup,
    signed_password_resets, subscription, suppressions, template_assets, templates, unsubscribes, webhooks, workspaces,
};
use crate::http::middleware::{
    ensure_setup_pending, require_mailboxes, require_marketing, require_platform_role, require_saas, resolve_membership,
};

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

        route.middleware(require_saas).group(|route| {
            route.get("/register", registrations::create);
            route
                .post("/register", registrations::store)
                .middleware(Throttle::per_hour(10).bucket("registrations"));
        });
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

        route.get("/verify-email", email_verifications::create);
        route
            .post("/verify-email", email_verifications::store)
            .middleware(Throttle::per_minute(6).bucket("verification-resend"));
        route
            .get("/verify-email/{id}/{hash}", email_verifications::show)
            .middleware(Throttle::per_minute(6).bucket("verification-verify"));

        route
            .middleware(require_saas)
            .middleware(RequireVerifiedEmail)
            .group(|route| {
                route.get("/workspaces/create", workspaces::create);
                route.post("/workspaces", workspaces::store);
            });

        route.middleware(resolve_membership).group(|route| {
            route.get("/w/{workspace}", dashboard::show);

            route.prefix("/w/{workspace}").scope_bindings().group(|route| {
                resource!(aws_connections::{create, store, show});
                route.post("/aws-connections/stacks", aws_connections::stacks::store);
                route.delete("/aws-connections/stacks", aws_connections::stacks::destroy);
                resource!(aws_connections::verifications::{store});
                route.get("/identity-imports", identities::imports::index);
                resource!(identities::{index, show, store, destroy});
                resource!(identities::dns_checks::{store});
                resource!(identities::receiving::{store}).single();
                resource!(identities::senders::{store, destroy});
                resource!(identities::test_sends::{store});
                resource!(identities::resends::{store});
                resource!(production_access_requests::{store});
                resource!(sending_pause::{destroy}).single();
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
                resource!(templates::{index, show, store, update, destroy});
                resource!(templates::approvals::{store});
                resource!(templates::test_sends::{store});
                resource!(templates::preview_shares::{store});
                resource!(template_assets::{store, destroy});
                route.middleware(require_marketing).group(|route| {
                    resource!(contact_lists::{index, show, store, update, destroy});
                    resource!(contact_lists::contacts::{store, destroy});
                    resource!(contact_lists::contact_imports::{store});
                    resource!(campaigns::{index, show, store, update, destroy});
                    resource!(campaigns::launches::{store});
                    resource!(campaigns::pause::{store, destroy}).single();
                    resource!(campaigns::cancellations::{store});
                    resource!(campaigns::retries::{store});
                    resource!(campaigns::discards::{store});
                });
                route.middleware(require_mailboxes).group(|route| {
                    resource!(inboxes::{index, store, show, edit, update, destroy});
                    resource!(inboxes::forward::{store, destroy}).single();
                    resource!(inboxes::forward_confirmation::{store}).single();
                    resource!(inboxes::receiving::{store}).single();
                    resource!(inboxes::delivery::{update}).single();
                    resource!(conversations::{show, update});
                    resource!(conversations::replies::{store});
                    resource!(conversations::notes::{store});
                    resource!(saved_replies::{index, store, update, destroy});
                    route.get(
                        "/conversations/{conversation}/attachment",
                        conversations::attachments::show,
                    );
                });
                route.post("/webhook-secret-rotations", webhooks::secret_rotations::store);

                route.get("/settings", settings::show);
                route.get("/settings/aws", settings::aws::show);
                resource!(connection_regions::{store});
                resource!(memberships::{store, update, destroy});
                resource!(checkouts::{store});
                resource!(billing_portals::{store});
                resource!(subscription::{update}).single();
                route.redirect("/direct-sending", "/w/{workspace}/developers");
                route.redirect("/ai-connections", "/w/{workspace}/developers");
                route.redirect("/regions", "/w/{workspace}/settings");
            });
        });

        route.middleware(require_platform_role).prefix("/admin").group(|route| {
            use admin::{dead_letter_replays, ingest, overview};

            route.get("/", overview::show);
            resource!(ingest::{show}).single();
            route.redirect("/settings", "/admin/ingest");
            resource!(dead_letter_replays::{store});
        });
    });

    route.fallback(async || laravel::abort(404));
}
