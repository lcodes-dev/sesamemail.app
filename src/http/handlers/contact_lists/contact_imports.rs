use laravel::http::UploadedFile;
use laravel::inertia;
use laravel::model::create;
use laravel::prelude::*;

use crate::http::handlers::contact_lists;
use crate::jobs::ImportContacts;
use crate::models::{ContactImport, ContactList, ImportStatus, MarketingPolicy, User, Workspace};

#[laravel::input]
#[validate(authorize(MarketingPolicy::manage, route("workspace")))]
pub struct UploadContacts {
    #[validate(required, extensions("csv", "txt"), max_kilobytes(16384))]
    file: UploadedFile,
    attested: bool,
}

pub async fn store(
    Authenticated(user): Authenticated<User>,
    workspace: Workspace,
    list: ContactList,
    Valid(form): Valid<UploadContacts>,
) -> laravel::Result<Redirect> {
    let filename: String = form.file.client_name().chars().take(255).collect();
    let import = create!(ContactImport {
        workspace_id: workspace.id,
        list_id: list.id,
        filename: filename.clone(),
        attested: form.attested,
        status: ImportStatus::Queued,
        created_by: Some(user.id),
    })
    .await?;
    form.file.store_as("imports", format!("{}.csv", import.id)).await?;

    ImportContacts { import_id: import.id }.dispatch().await?;
    inertia::flash("toast", format!("Importing {filename}."))?;

    Ok(redirect!(contact_lists::show, &workspace, &list))
}
