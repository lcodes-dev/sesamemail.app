use laravel::testing::prelude::*;

#[laravel::test]
async fn the_api_is_documented_publicly(app: Application) -> laravel::Result<()> {
    app.get("/v1/openapi.json")
        .await
        .assert_ok()
        .assert_json_path("info.title", "Sesame API");

    app.get("/docs/api")
        .await
        .assert_inertia()
        .component("ApiDocs")
        .equals("spec.openapi", "3.1.0");

    Ok(())
}
