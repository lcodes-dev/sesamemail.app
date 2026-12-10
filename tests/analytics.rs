use laravel::Application;
use laravel::testing::prelude::*;

const SCRIPT: &str = "rybbit.lcodes.dev/api/script.js";

fn production_app() -> Application {
    app::configure()
        .for_testing(env!("CARGO_MANIFEST_DIR"))
        .with_envs([
            ("APP_ENV", "production"),
            ("AWS_DRIVER", "fake"),
            ("ALLOW_FAKE_AWS", "true"),
            ("SESSION_DRIVER", "memory"),
            ("INERTIA_SSR", "false"),
        ])
        .create()
}

#[laravel::test]
async fn tests_never_load_the_analytics_script(app: Application) {
    app.get("/docs/api").await.assert_ok().assert_dont_see(SCRIPT);
}

#[laravel::test(app = production_app)]
async fn production_pages_load_the_analytics_script(app: Application) {
    app.get("/docs/api").await.assert_ok().assert_see(SCRIPT);
}
