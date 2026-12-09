use laravel::prelude::*;
use laravel::validation::invalid;

use crate::actions::conversations::{self, Author};
use crate::actions::sending::SendError;
use crate::models::{Conversation, InboxPolicy, User};

#[laravel::input]
#[validate(authorize(InboxPolicy::work, route("workspace")))]
pub struct Reply {
    #[validate(required, max_length(100_000))]
    body: String,
}

pub async fn store(
    Authenticated(user): Authenticated<User>,
    mut conversation: Conversation,
    Valid(form): Valid<Reply>,
) -> laravel::Result<Redirect> {
    if let Err(error) = conversations::reply(&mut conversation, Author::Member(&user), &form.body).await {
        match error.downcast_ref::<SendError>() {
            Some(refused) => invalid!(body => format!("Not sent: {refused}")),
            None => return Err(error),
        }
    }

    Ok(Redirect::back())
}
