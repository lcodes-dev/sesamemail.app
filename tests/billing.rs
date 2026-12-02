use contracts::{Admit, Billing, LedgerRef, WorkspaceId, WorkspaceMode};
use laravel::str;
use laravel::testing::prelude::*;

#[laravel::test]
async fn sends_are_permitted_without_the_saas_module(app: Application) -> laravel::Result<()> {
    let billing = app.resolve::<dyn Billing>().await;

    let admit = billing
        .admit(
            WorkspaceId(str::uuid7()),
            WorkspaceMode::Tenant,
            LedgerRef(str::uuid7()),
            10,
        )
        .await?;

    assert_eq!(admit, Admit::Permit);

    Ok(())
}
