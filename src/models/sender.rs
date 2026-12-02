use laravel::model::{BelongsTo, model};
use laravel::str::Uuid;
use laravel::time::Timestamp;

use crate::models::{Identity, Workspace};

#[model]
pub struct Sender {
    pub id: Uuid,
    pub workspace_id: Uuid,
    pub identity_id: Uuid,
    pub local_part: String,
    pub reply_to: Option<String>,
    pub created_at: Timestamp,
    pub updated_at: Timestamp,

    #[belongs_to]
    pub workspace: BelongsTo<Workspace>,
    #[belongs_to]
    pub identity: BelongsTo<Identity>,
}
