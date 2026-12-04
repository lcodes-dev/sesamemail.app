use laravel::http::UploadedFile;
use laravel::inertia;
use laravel::model::create;
use laravel::prelude::*;
use laravel::storage;
use sha2::{Digest, Sha256};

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
    let bytes = form.image.bytes().await?;
    let sha256 = hex::encode(Sha256::digest(&bytes));

    if !workspace
        .template_assets()
        .filter(TemplateAsset::sha256.eq(&sha256))
        .exists()
        .await?
    {
        let extension = form.image.extension().unwrap_or("png");
        let path = form
            .image
            .store_as(
                format!("template-assets/{}", workspace.id),
                format!("{sha256}.{extension}"),
            )
            .disk(TemplateAsset::DISK)
            .await?;
        create!(TemplateAsset {
            workspace_id: workspace.id,
            path,
            filename: form.image.client_name().chars().take(255).collect::<String>(),
            content_type: form.image.content_type().unwrap_or("application/octet-stream"),
            bytes: bytes.len() as i64,
            sha256,
            created_by: Some(user.id),
        })
        .await?;
    }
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
