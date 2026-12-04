use laravel::http::UploadedFile;
use laravel::inertia;
use laravel::prelude::*;
use laravel::storage;

use crate::actions::templates;
use crate::models::{MarketingPolicy, TemplateAsset, User, Workspace};

#[laravel::input]
#[validate(authorize(MarketingPolicy::edit, route("workspace")))]
pub struct UploadImage {
    #[validate(required, image, max_kilobytes(5120))]
    image: UploadedFile,
}

pub async fn store(
    Authenticated(user): Authenticated<User>,
    workspace: Workspace,
    Valid(form): Valid<UploadImage>,
) -> laravel::Result<Redirect> {
    let content_type = form.image.content_type().unwrap_or("image/png").to_owned();
    templates::store_asset(
        &workspace,
        form.image.client_name(),
        &content_type,
        form.image.bytes().await?.to_vec(),
        user.id,
    )
    .await?;
    inertia::flash("toast", "Image uploaded. Copy its address into the HTML.")?;

    Ok(Redirect::back())
}

pub async fn destroy(
    Authenticated(user): Authenticated<User>,
    workspace: Workspace,
    asset: TemplateAsset,
) -> laravel::Result<Redirect> {
    user.authorize(MarketingPolicy::edit, &workspace).await?;

    storage::disk(TemplateAsset::DISK)?.delete(&asset.path).await?;
    asset.delete().await?;
    inertia::flash(
        "toast",
        "Image deleted. Emails already sent with it show a broken image.",
    )?;

    Ok(Redirect::back())
}
