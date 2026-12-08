use laravel::model::create;

use crate::models::{Membership, MembershipStatus, Role, SendingStatus, User, Workspace};

/// Opens a workspace with the user as its owner.
pub async fn open(owner: &User, name: &str, home_region: &str) -> laravel::Result<Workspace> {
    let workspace = create!(Workspace {
        slug: Workspace::unique_slug(name).await?,
        name: name,
        sending_status: SendingStatus::Active,
        home_region: home_region,
        trial_ends_at: Some(Workspace::trial_end()),
    })
    .await?;

    create!(Membership {
        workspace_id: workspace.id,
        user_id: owner.id,
        role: Role::Owner,
        status: MembershipStatus::Active,
    })
    .await?;

    Ok(workspace)
}
