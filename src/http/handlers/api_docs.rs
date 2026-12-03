use laravel::inertia::{self, Page, props};
use laravel::prelude::*;
use serde_json::Value;

const SPEC: &str = include_str!("../../../resources/api/openapi.json");

pub async fn show() -> laravel::Result<Page> {
    Ok(inertia::render("ApiDocs", props! { spec => spec()? }))
}

pub async fn spec_json() -> laravel::Result<Json<Value>> {
    Ok(Json(spec()?))
}

fn spec() -> laravel::Result<Value> {
    Ok(serde_json::from_str(SPEC)?)
}
