use laravel::Application;
use laravel::testing::prelude::*;

const ANALYTICS: &str = "rybbit.lcodes.dev/api/script.js";
const DSN: &str = "https://public@bugsink.invalid/1";

fn production_app() -> Application {
    app::configure()
        .for_testing(env!("CARGO_MANIFEST_DIR"))
        .with_envs([
            ("APP_ENV", "production"),
            ("SENTRY_DSN", DSN),
            ("AWS_DRIVER", "fake"),
            ("ALLOW_FAKE_AWS", "true"),
            ("SESSION_DRIVER", "memory"),
            ("INERTIA_SSR", "false"),
        ])
        .create()
}

fn testing_app_with_dsn() -> Application {
    app::testing::configure().with_envs([("SENTRY_DSN", DSN)]).create()
}

#[laravel::test(app = testing_app_with_dsn)]
async fn tests_never_load_analytics_or_error_tracking(app: Application) {
    app.get("/docs/api")
        .await
        .assert_ok()
        .assert_dont_see(ANALYTICS)
        .assert_dont_see(DSN);
}

#[laravel::test(app = production_app)]
async fn production_pages_load_analytics_and_error_tracking(app: Application) {
    app.get("/docs/api")
        .await
        .assert_ok()
        .assert_see(ANALYTICS)
        .assert_see_html(&format!(r#"<meta name="sentry-dsn" content="{DSN}">"#));
}
