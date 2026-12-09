use laravel::prelude::*;

use crate::actions::conversations;
use crate::models::{Conversation, InboxPolicy, User};

#[laravel::input]
#[validate(authorize(InboxPolicy::work, route("workspace")))]
pub struct Note {
    #[validate(required, max_length(20_000))]
    body: String,
}

pub async fn store(
    Authenticated(user): Authenticated<User>,
    conversation: Conversation,
    Valid(form): Valid<Note>,
) -> laravel::Result<Redirect> {
    conversations::note(&conversation, &user, &form.body).await?;

    Ok(Redirect::back())
}
