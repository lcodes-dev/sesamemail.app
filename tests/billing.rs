use app::models::Workspace;
use app::services::billing::{Admit, Billing};
use laravel::str;
use laravel::testing::prelude::*;

#[laravel::test]
async fn sends_are_permitted_without_saas_billing(app: Application) -> laravel::Result<()> {
    let billing = app.resolve::<dyn Billing>().await;
    let workspace = Workspace::factory().tenant().create().await?;

    assert_eq!(billing.admit(&workspace, str::uuid7(), 10).await?, Admit::Permit);

    Ok(())
}
