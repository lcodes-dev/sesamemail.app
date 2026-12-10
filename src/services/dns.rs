use async_trait::async_trait;
use hickory_resolver::config::{NameServerConfig, ResolverConfig};
use hickory_resolver::net::runtime::TokioRuntimeProvider;
use hickory_resolver::proto::rr::{RData, RecordType as WireType};
use hickory_resolver::{ResolverBuilder, TokioResolver};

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
        Ok(Self {
            resolver: uncached(TokioResolver::builder_tokio()?).build()?,
        })
    }

    /// The zone's own name servers. Asking them sees a record the moment it's published; a recursive resolver
    /// keeps answering "doesn't exist" until the miss it cached from an earlier check expires.
    async fn authoritative(&self, host: &str) -> Option<TokioResolver> {
        let mut zone = host.trim_end_matches('.');
        while zone.contains('.') {
            let servers = self.name_servers(zone).await;
            if !servers.is_empty() {
                let config = ResolverConfig::from_name_servers(servers);
                let builder = TokioResolver::builder_with_config(config, TokioRuntimeProvider::default());
                return uncached(builder).build().ok();
            }
            zone = zone.split_once('.')?.1;
        }

        None
    }

    async fn name_servers(&self, zone: &str) -> Vec<NameServerConfig> {
        let Ok(lookup) = self.resolver.lookup(format!("{zone}."), WireType::NS).await else {
            return Vec::new();
        };
        let mut servers = Vec::new();
        for record in lookup.answers() {
            // A CNAME at this name answers with the target's zone, which isn't the one to ask.
            if record.name.to_string().trim_end_matches('.') != zone {
                continue;
            }
            let RData::NS(name) = &record.data else { continue };
            if let Ok(ips) = self.resolver.lookup_ip(name.to_string()).await {
                servers.extend(ips.iter().map(NameServerConfig::udp_and_tcp));
            }
        }

        servers
    }
}

fn uncached(mut builder: ResolverBuilder<TokioRuntimeProvider>) -> ResolverBuilder<TokioRuntimeProvider> {
    builder.options_mut().cache_size = 0;
    builder
}

#[async_trait]
impl Dns for SystemDns {
    async fn lookup(&self, record_type: RecordType, host: &str) -> laravel::Result<Vec<String>> {
        let wire_type = match record_type {
            RecordType::Cname => WireType::CNAME,
            RecordType::Mx => WireType::MX,
            RecordType::Txt => WireType::TXT,
        };

        let resolver = self.authoritative(host).await;
        let resolver = resolver.as_ref().unwrap_or(&self.resolver);
        let lookup = match resolver.lookup(format!("{host}."), wire_type).await {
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
