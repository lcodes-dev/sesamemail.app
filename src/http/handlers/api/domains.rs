use laravel::prelude::*;
use serde_json::{Value, json};

use crate::models::{ApiKey, DnsRecord, Identity};

pub async fn index(Authenticated(key): Authenticated<ApiKey>) -> laravel::Result<Json<Value>> {
    let identities = Identity::query()
        .filter(Identity::workspace_id.eq(key.workspace_id) & Identity::receiving.eq(false))
        .with(Identity::dns_records)
        .order_by(Identity::name.asc())
        .get()
        .await?;
    let data: Vec<Value> = identities
        .into_iter()
        .map(|identity| {
            let records: &[DnsRecord] = identity.dns_records.try_loaded().unwrap_or(&[]);
            json!({
                "id": identity.id,
                "name": identity.name,
                "kind": identity.kind,
                "region": identity.region,
                "status": identity.status,
                "dns_records": records,
            })
        })
        .collect();

    Ok(Json(json!({ "data": data })))
}
