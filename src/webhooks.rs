use std::net::{IpAddr, SocketAddr};
use std::sync::Arc;
use std::time::Instant;

use hickory_resolver::TokioResolver;
use hmac::{Hmac, KeyInit, Mac};
use laravel::http::client::{self, reqwest};
use laravel::model::{create, update};
use laravel::prelude::*;
use laravel::str::Uuid;
use laravel::time::SignedDuration;
use serde_json::{Value, json};
use sha2::Sha256;

use crate::jobs::DeliverWebhook;
use crate::models::{DeliveryStatus, PolicyParameter, Webhook, WebhookDelivery, WebhookSecret, Workspace};

pub const SIGNATURE_HEADER: &str = "sesame-signature";
/// After a rotation the old secret keeps signing too, so receivers have a day to switch.
pub const ROTATION_OVERLAP: SignedDuration = SignedDuration::from_hours(24);
const DELIVERIES_KEPT: SignedDuration = SignedDuration::from_hours(7 * 24);

/// Queues a delivery to every enabled endpoint of the workspace that wants this type of event.
pub async fn notify(
    workspace: &Workspace,
    event_type: &str,
    event_id: Option<Uuid>,
    data: Value,
) -> laravel::Result<()> {
    let endpoints = workspace.webhooks().get().await?;

    for endpoint in endpoints.iter().filter(|endpoint| endpoint.wants(event_type)) {
        queue(workspace, endpoint, event_type, event_id, data.clone()).await?;
    }

    Ok(())
}

pub async fn queue(
    workspace: &Workspace,
    endpoint: &Webhook,
    event_type: &str,
    event_id: Option<Uuid>,
    data: Value,
) -> laravel::Result<WebhookDelivery> {
    let id = laravel::str::uuid7();
    let now = laravel::now();
    let delivery = create!(WebhookDelivery {
        id: id,
        workspace_id: workspace.id,
        endpoint_id: endpoint.id,
        event_id: event_id,
        event_type: event_type,
        payload: json!({
            "id": id,
            "type": event_type,
            "created_at": now.timestamp(),
            "workspace": workspace.slug,
            "data": data,
        }),
        status: DeliveryStatus::Pending,
        created_at: now,
    })
    .await?;
    DeliverWebhook {
        delivery_id: delivery.id,
    }
    .dispatch()
    .await?;

    Ok(delivery)
}

/// Posts a delivery once. A 2xx marks it delivered; anything else is an error, so the job retries it.
pub async fn deliver(mut delivery: WebhookDelivery) -> laravel::Result<()> {
    let endpoint = delivery.endpoint().first_or_fail().await?;
    let body = delivery.payload.to_string();
    let signature = signature(
        &secrets(delivery.workspace_id).await?,
        laravel::now().timestamp().as_second(),
        &body,
    );
    let allow_private: bool = PolicyParameter::current("webhooks.allow_private_targets").await?;

    let started = Instant::now();
    let response = client::post(&endpoint.url)
        .header(SIGNATURE_HEADER, &signature)
        .body(body, "application/json")
        .timeout(10.seconds())
        .configure_transport(move |transport| {
            if allow_private {
                transport
            } else {
                transport.dns_resolver(Arc::new(PublicOnly))
            }
        })
        .await;
    let duration_ms = started.elapsed().as_millis() as i32;
    let attempts = delivery.attempts + 1;

    let (response_code, error) = match &response {
        Ok(response) if response.status().is_success() => (Some(response.status().as_u16()), None),
        Ok(response) => (
            Some(response.status().as_u16()),
            Some(format!("HTTP {}", response.status().as_u16())),
        ),
        Err(error) => (None, Some(error.to_string())),
    };
    update!(delivery {
        attempts: attempts,
        response_code: response_code.map(i32::from),
        duration_ms: Some(duration_ms),
        last_error: error.clone(),
        status: if error.is_none() {
            DeliveryStatus::Delivered
        } else {
            DeliveryStatus::Pending
        },
        delivered_at: error.is_none().then(laravel::now),
    })
    .await?;

    match error {
        None => Ok(()),
        Some(error) => Err(laravel::Error::msg(format!(
            "the webhook to {} failed: {error}",
            endpoint.url
        ))),
    }
}

/// `t=<unix>,v1=<hex>`, with one `v1` per valid secret.
pub fn signature(secrets: &[String], timestamp: i64, body: &str) -> String {
    let mut parts = vec![format!("t={timestamp}")];
    for secret in secrets {
        let mut mac = Hmac::<Sha256>::new_from_slice(secret.as_bytes()).expect("HMAC takes keys of any length");
        mac.update(format!("{timestamp}.{body}").as_bytes());
        parts.push(format!("v1={}", hex::encode(mac.finalize().into_bytes())));
    }

    parts.join(",")
}

/// The workspace's signing secrets, creating the first one when it has none yet.
pub async fn secrets(workspace_id: Uuid) -> laravel::Result<Vec<String>> {
    let secret = match WebhookSecret::find(workspace_id).await? {
        Some(secret) => secret,
        None => {
            create!(WebhookSecret {
                workspace_id: workspace_id,
                secret: WebhookSecret::generate(),
            })
            .await?
        }
    };
    let now = laravel::now().timestamp();

    let mut secrets = vec![secret.secret.to_string()];
    if let (Some(previous), Some(expires_at)) = (&secret.previous_secret, secret.previous_expires_at)
        && now < expires_at
    {
        secrets.push(previous.to_string());
    }

    Ok(secrets)
}

/// Webhook URLs come from customers, so they must not reach the server's own network.
struct PublicOnly;

impl reqwest::dns::Resolve for PublicOnly {
    fn resolve(&self, name: reqwest::dns::Name) -> reqwest::dns::Resolving {
        let host = name.as_str().to_owned();

        Box::pin(async move {
            let resolver = TokioResolver::builder_tokio()?.build()?;
            let addresses: Vec<SocketAddr> = resolver
                .lookup_ip(host.as_str())
                .await?
                .iter()
                .filter(|ip| is_public(*ip))
                .map(|ip| SocketAddr::new(ip, 0))
                .collect();

            if addresses.is_empty() {
                return Err(format!("{host} doesn't resolve to a public address").into());
            }

            Ok(Box::new(addresses.into_iter()) as reqwest::dns::Addrs)
        })
    }
}

pub fn is_public(ip: IpAddr) -> bool {
    match ip {
        IpAddr::V4(ip) => {
            let [a, b, ..] = ip.octets();
            !(ip.is_private()
                || ip.is_loopback()
                || ip.is_link_local()
                || ip.is_unspecified()
                || ip.is_broadcast()
                || ip.is_multicast()
                || (a == 100 && (64..128).contains(&b)))
        }
        IpAddr::V6(ip) => match ip.to_ipv4_mapped() {
            Some(ip) => is_public(IpAddr::V4(ip)),
            None => {
                !(ip.is_loopback()
                    || ip.is_unspecified()
                    || ip.is_multicast()
                    || ip.is_unique_local()
                    || ip.is_unicast_link_local())
            }
        },
    }
}

pub async fn prune() -> laravel::Result<()> {
    WebhookDelivery::query()
        .filter(WebhookDelivery::created_at.lt(laravel::now().timestamp() - DELIVERIES_KEPT))
        .delete()
        .await
        .map(drop)
}
