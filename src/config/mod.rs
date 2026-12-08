mod cors;
mod creem;
mod database;
mod filesystems;
pub mod services;
mod sesame;

pub use creem::Creem;
pub use sesame::{AwsDriver, Sesame};

pub fn saas_enabled() -> bool {
    laravel::config().section::<Sesame>().saas_enabled
}
