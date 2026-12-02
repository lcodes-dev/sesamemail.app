use std::net::IpAddr;

use laravel::db;
use laravel::mail;
use laravel::model::{create, update};
use laravel::prelude::*;
use laravel::str;
use laravel::validation::invalid;

use crate::http::handlers::invitations;
use crate::mail::Invitation;
use crate::models::{ActorType, Audit, Membership, MembershipStatus, Role, User, Workspace, hash_token};

pub async fn send(workspace: &Workspace, email: &str, role: Role, inviter: &User) -> laravel::Result<Membership> {
    let email = email.to_lowercase();
    let token = str::random(40);

    let (user, membership) = db::transaction(async |_| {
        let user = invitee(&email).await?;

        let existing =
            Membership::first_where(Membership::workspace_id.eq(workspace.id) & Membership::user_id.eq(user.id))
                .await?;

        let membership = match existing {
            Some(membership) if membership.status == MembershipStatus::Active => {
                invalid!(email => "This person is already a member of the workspace.");
            }
            Some(mut membership) => {
                update!(membership {
                    role: role,
                    invite_token_hash: hash_token(&token),
                    invited_by: inviter.id,
                    invited_at: laravel::now(),
                })
                .await?;
                membership
            }
            None => {
                create!(Membership {
                    workspace_id: workspace.id,
                    user_id: user.id,
                    role: role,
                    status: MembershipStatus::Invited,
                    invite_token_hash: hash_token(&token),
                    invited_by: inviter.id,
                    invited_at: laravel::now(),
                })
                .await?
            }
        };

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

pub async fn accept(mut membership: Membership, ip: IpAddr) -> laravel::Result<Membership> {
    update!(membership {
        status: MembershipStatus::Active,
        invite_token_hash: None::<String>,
    })
    .await?;

    Audit {
        workspace_id: Some(membership.workspace_id),
        target: Some(("membership", membership.id.to_string())),
        ip: Some(ip),
        ..Audit::new((ActorType::User, Some(membership.user_id)), "invitation.accepted")
    }
    .record()
    .await?;

    Ok(membership)
}

async fn invitee(email: &str) -> laravel::Result<User> {
    if let Some(user) = User::first_where(User::email.eq(email)).await? {
        return Ok(user);
    }

    let unusable_password = str::random(40);

    create!(User {
        name: email.split('@').next().unwrap_or(email),
        email: email,
        password: unusable_password,
    })
    .await
}
