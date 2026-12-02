use laravel::db;
use laravel::mail;
use laravel::model::create;
use laravel::prelude::*;
use laravel::str;

use crate::http::handlers::invitations;
use crate::mail::Invitation;
use crate::models::{Membership, MembershipStatus, Role, User, Workspace, hash_token};

/// Invites `email` into the workspace and emails them a link to accept.
///
/// Someone without an account gets one they finish setting up when they accept.
pub async fn send(workspace: &Workspace, email: &str, role: Role, inviter: &User) -> laravel::Result<Membership> {
    let email = email.to_lowercase();
    let token = str::random(40);

    let (user, membership) = db::transaction(async |_| {
        let user = match User::first_where(User::email.eq(&email)).await? {
            Some(user) => user,
            None => {
                create!(User {
                    name: email.split('@').next().unwrap_or(&email),
                    email: email.as_str(),
                    password: str::random(40),
                })
                .await?
            }
        };

        let membership = create!(Membership {
            workspace_id: workspace.id,
            user_id: user.id,
            role: role,
            status: MembershipStatus::Invited,
            invite_token_hash: hash_token(&token),
            invited_by: inviter.id,
            invited_at: laravel::now(),
        })
        .await?;

        Ok((user, membership))
    })
    .await?;

    mail::to(&user)
        .queue(Invitation {
            workspace: workspace.name.clone(),
            inviter: inviter.name.clone(),
            url: route!(invitations::show, token = token)?,
        })
        .await?;

    Ok(membership)
}
