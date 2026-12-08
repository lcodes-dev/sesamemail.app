mod cors;
mod creem;
mod database;
mod filesystems;
pub mod services;
mod sesame;
mod smtp;

pub use creem::Creem;
pub use sesame::{AwsDriver, Sesame};
pub use smtp::Smtp;

pub fn saas_enabled() -> bool {
    laravel::config().section::<Sesame>().saas_enabled
}
