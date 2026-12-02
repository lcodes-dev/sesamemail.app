use async_trait::async_trait;
use hickory_resolver::TokioResolver;
use hickory_resolver::proto::rr::{RData, RecordType as WireType};

use crate::models::RecordType;

#[async_trait]
pub trait Dns: Send + Sync {
    /// Empty when nothing exists. MX answers read `<priority> <exchange>`; TXT answers join their strings.
    async fn lookup(&self, record_type: RecordType, host: &str) -> laravel::Result<Vec<String>>;
}

pub struct SystemDns {
    resolver: TokioResolver,
}

impl SystemDns {
    pub fn new() -> laravel::Result<Self> {
        let mut builder = TokioResolver::builder_tokio()?;
        // "Check DNS now" right after the customer publishes must not see a cached miss.
        builder.options_mut().cache_size = 0;

        Ok(Self {
            resolver: builder.build()?,
        })
    }
}

#[async_trait]
impl Dns for SystemDns {
    async fn lookup(&self, record_type: RecordType, host: &str) -> laravel::Result<Vec<String>> {
        let wire_type = match record_type {
            RecordType::Cname => WireType::CNAME,
            RecordType::Mx => WireType::MX,
            RecordType::Txt => WireType::TXT,
        };

        let lookup = match self.resolver.lookup(format!("{host}."), wire_type).await {
            Ok(lookup) => lookup,
            Err(error) if error.is_no_records_found() || error.is_nx_domain() => return Ok(Vec::new()),
            Err(error) => return Err(error.into()),
        };

        Ok(lookup
            .answers()
            .iter()
            .filter_map(|record| match &record.data {
                RData::CNAME(name) => Some(name.to_string()),
                RData::MX(mx) => Some(format!("{} {}", mx.preference, mx.exchange)),
                RData::TXT(txt) => Some(txt.txt_data.iter().map(|part| String::from_utf8_lossy(part)).collect()),
                _ => None,
            })
            .collect())
    }
}
