use laravel::config::Section;
use laravel::inertia::{self, Page, props};
use laravel::prelude::*;
use laravel::validation::invalid;

use crate::actions::workspaces;
use crate::config::Sesame;
use crate::http::handlers::aws_connections;
use crate::models::{ActorType, Audit, User};

#[laravel::input]
#[validate(authenticated)]
pub struct NewWorkspace {
    #[validate(required, max_length(80))]
    name: String,
    #[validate(required)]
    home_region: String,
}

pub async fn create(sesame: Section<Sesame>) -> Page {
    inertia::render("workspaces/Create", props! { regions => sesame.offered_regions() })
}

pub async fn store(
    Authenticated(user): Authenticated<User>,
    sesame: Section<Sesame>,
    Valid(form): Valid<NewWorkspace>,
) -> laravel::Result<Redirect> {
    if !sesame.offered_regions().contains(&form.home_region) {
        invalid!(home_region => format!("Sesame doesn't send from {}.", form.home_region));
    }

    let workspace = workspaces::open(&user, &form.name, &form.home_region).await?;

    let mut audit = Audit::new((ActorType::User, Some(user.id)), "workspace.created");
    audit.workspace_id = Some(workspace.id);
    audit.target = Some(("workspace", workspace.id.to_string()));
    audit.record().await?;

    Ok(redirect!(aws_connections::create, &workspace))
}
