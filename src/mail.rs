use laravel::mail::Mailable;
use serde::Serialize;

#[derive(Mailable, Serialize)]
#[mail(subject = "{inviter} invited you to {workspace} on Sesame")]
pub struct Invitation {
    pub workspace: String,
    pub inviter: String,
    pub url: String,
}

#[derive(Mailable, Serialize)]
#[mail(subject = "Reset your Sesame password")]
pub struct ResetPassword {
    pub name: String,
    pub url: String,
}

#[derive(Mailable, Serialize)]
#[mail(subject = "Confirm your email for Sesame")]
pub struct VerifyEmail {
    pub name: String,
    pub url: String,
}

#[derive(Mailable, Serialize)]
#[mail(subject = "Confirm your subscription to {list}")]
pub struct ConfirmSubscription {
    pub list: String,
    pub url: String,
}

#[derive(Mailable, Serialize)]
#[mail(subject = "Your Sesame trial ends in 2 days")]
pub struct TrialEnding {
    pub workspace: String,
    pub url: String,
}
