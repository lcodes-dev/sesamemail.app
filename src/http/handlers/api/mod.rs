pub mod domains;
pub mod messages;
pub mod sends;

use crate::actions::sending::SendError;
use crate::models::{ApiKey, Scope};

fn require(key: &ApiKey, scope: Scope) -> Result<(), SendError> {
    if key.can(scope) { Ok(()) } else { Err(SendError::Scope) }
}
