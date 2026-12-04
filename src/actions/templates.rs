use laravel::db;
use laravel::model::{create, update};
use laravel::prelude::*;
use laravel::storage;
use laravel::str::{self, Uuid};
use laravel::view::minijinja::{AutoEscape, Environment};
use serde::Serialize;
use serde_json::{Map, Value};
use sha2::{Digest, Sha256};

use crate::models::{
    Contact, LintIssue, LintLevel, PersonalAccessToken, Template, TemplateApproval, TemplateAsset, TemplateKind,
    TemplateVersion, User, VersionSource, Workspace,
};

/// Names every contact renders with, whatever attributes the workspace has collected.
pub const BUILT_IN: [&str; 5] = ["email", "name", "first_name", "unsubscribe_url", "preferences_url"];

/// Gmail clips anything larger, hiding the rest of the email (and often the unsubscribe link).
const CLIP_BYTES: usize = 102_000;

pub struct Draft {
    pub subject: String,
    pub html: String,
    pub text: Option<String>,
    pub note: Option<String>,
}

#[derive(Debug, PartialEq)]
pub struct Rendered {
    pub subject: String,
    pub html: String,
    pub text: Option<String>,
}

/// No loader, so `include`, `import` and `extends` have nothing to reach. Unknown names render empty, as in
/// Jinja, so a contact missing a field gets a slightly plainer email rather than none.
fn environment() -> Environment<'static> {
    let mut env = Environment::new();
    env.set_auto_escape_callback(|name| match name {
        "body.html" => AutoEscape::Html,
        _ => AutoEscape::None,
    });

    env
}

pub fn render(version: &TemplateVersion, vars: &Map<String, Value>) -> Result<Rendered, String> {
    render_parts(&version.subject, &version.html, version.text.as_deref(), vars)
}

pub fn render_parts(
    subject: &str,
    html: &str,
    text: Option<&str>,
    vars: &Map<String, Value>,
) -> Result<Rendered, String> {
    let env = environment();
    let part = |name, source| {
        env.render_named_str(name, source, vars)
            .map_err(|error| describe(&error))
    };

    Ok(Rendered {
        subject: part("subject.txt", subject)?.trim().to_owned(),
        html: part("body.html", html)?,
        text: text.map(|text| part("body.txt", text)).transpose()?,
    })
}

fn compiles(subject: &str, html: &str, text: Option<&str>) -> Result<(), String> {
    let env = environment();
    [
        ("subject.txt", Some(subject)),
        ("body.html", Some(html)),
        ("body.txt", text),
    ]
    .into_iter()
    .filter_map(|(name, source)| source.map(|source| (name, source)))
    .try_for_each(|(name, source)| env.template_from_named_str(name, source).map(drop))
    .map_err(|error| describe(&error))
}

fn describe(error: &laravel::view::minijinja::Error) -> String {
    let detail = error
        .detail()
        .map(str::to_owned)
        .unwrap_or_else(|| error.kind().to_string());
    match error.line() {
        Some(line) => format!("Line {line}: {detail}"),
        None => detail,
    }
}

/// What a preview fills the template with: the workspace's newest contact, or a made-up one before there are any.
pub async fn sample_vars(workspace: &Workspace) -> laravel::Result<Map<String, Value>> {
    let contact = workspace
        .contacts()
        .order_by(Contact::created_at.desc())
        .first()
        .await?;
    let (email, name, attributes) = match contact {
        Some(contact) => (contact.email, contact.name, contact.attributes.0),
        None => return Ok(example_vars()),
    };

    Ok(contact_vars(email, name, attributes, "#", "#"))
}

/// A made-up contact, for previews before there are contacts and for links shared outside Sesame.
pub fn example_vars() -> Map<String, Value> {
    contact_vars("ana@example.com".into(), Some("Ana Lima".into()), Map::new(), "#", "#")
}

/// A made-up contact with nothing but an address, to show how the email reads for contacts missing fields.
pub fn blank_vars() -> Map<String, Value> {
    contact_vars("ana@example.com".into(), None, Map::new(), "#", "#")
}

#[derive(Serialize, db::FromRow)]
pub struct MissingField {
    pub variable: String,
    pub contacts: i64,
}

/// How many subscribed contacts have nothing for each variable the version reads.
pub async fn missing_fields(workspace: &Workspace, version: &TemplateVersion) -> laravel::Result<Vec<MissingField>> {
    let source = format!(
        "{} {} {}",
        version.subject,
        version.html,
        version.text.as_deref().unwrap_or_default()
    );
    let variables: Vec<String> = variables(&source)
        .into_iter()
        .filter(|name| !matches!(name.as_str(), "email" | "unsubscribe_url" | "preferences_url"))
        .collect();
    let workspace_id = workspace.id;

    db::query!(
        "SELECT variable, count(*) AS contacts
         FROM jsonb_array_elements_text({variables}) AS variable
         JOIN contacts ON contacts.workspace_id = {workspace_id}
         WHERE coalesce(CASE WHEN variable IN ('name', 'first_name') THEN trim(contacts.name)
                             ELSE contacts.attributes ->> variable END, '') = ''
           AND EXISTS (SELECT 1 FROM list_members
                       WHERE list_members.contact_id = contacts.id AND list_members.status = 'subscribed')
         GROUP BY variable
         ORDER BY contacts DESC, variable"
    )
    .select_as::<MissingField>()
    .await
}

/// A contact's attributes plus the built-in names; the built-ins win over attributes that share a name.
pub fn contact_vars(
    email: String,
    name: Option<String>,
    attributes: Map<String, Value>,
    unsubscribe_url: &str,
    preferences_url: &str,
) -> Map<String, Value> {
    let first_name = name
        .as_deref()
        .and_then(|name| name.split_whitespace().next())
        .map(str::to_owned);
    let mut vars = attributes;
    vars.insert("email".into(), email.into());
    for (key, value) in [("name", name), ("first_name", first_name)] {
        match value {
            Some(value) => vars.insert(key.into(), value.into()),
            None => vars.remove(key),
        };
    }
    vars.insert("unsubscribe_url".into(), unsubscribe_url.into());
    vars.insert("preferences_url".into(), preferences_url.into());

    vars
}

/// Who saved a version: someone in Sesame, or an AI harness acting for its token's owner.
#[derive(Clone, Copy)]
pub enum Author<'a> {
    Person(&'a User),
    Harness(&'a PersonalAccessToken),
}

/// Saves the draft as the template's next version, unless nothing changed.
pub async fn save(
    template: &mut Template,
    draft: Draft,
    author: Option<Author<'_>>,
) -> laravel::Result<TemplateVersion> {
    if let Some(current) = current_draft(template).await?
        && (current.subject.as_str(), current.html.as_str(), current.text.as_deref())
            == (draft.subject.as_str(), draft.html.as_str(), draft.text.as_deref())
    {
        return Ok(current);
    }

    let lint = lint(template, &draft.subject, &draft.html, draft.text.as_deref()).await?;
    let number = template.versions().max(TemplateVersion::number).await?.unwrap_or(0) + 1;
    let version = create!(TemplateVersion {
        template_id: template.id,
        workspace_id: template.workspace_id,
        number,
        subject: draft.subject,
        html: draft.html,
        text: draft.text,
        created_by_user: match author {
            Some(Author::Person(user)) => Some(user.id),
            Some(Author::Harness(token)) => Some(token.user_id),
            None => None,
        },
        created_by_token: match author {
            Some(Author::Harness(token)) => Some(token.id),
            _ => None,
        },
        source: match author {
            Some(Author::Harness(_)) => VersionSource::Mcp,
            _ => VersionSource::Ui,
        },
        note: draft.note,
        lint: db::Json(lint),
    })
    .await?;
    update!(template {
        draft_version_id: Some(version.id)
    })
    .await?;

    Ok(version)
}

pub async fn current_draft(template: &Template) -> laravel::Result<Option<TemplateVersion>> {
    match template.draft_version_id {
        Some(id) => TemplateVersion::find(id).await,
        None => Ok(None),
    }
}

pub async fn approve(template: &mut Template, version: &TemplateVersion, user: &User) -> laravel::Result<()> {
    create!(TemplateApproval {
        template_id: template.id,
        template_version_id: version.id,
        approved_by: Some(user.id),
    })
    .await?;

    update!(template {
        approved_version_id: Some(version.id)
    })
    .await
    .map(drop)
}

/// Stores an image for templates once per workspace, however many times it's uploaded.
pub async fn store_asset(
    workspace: &Workspace,
    filename: &str,
    content_type: &str,
    bytes: Vec<u8>,
    uploader: Uuid,
) -> laravel::Result<TemplateAsset> {
    let sha256 = hex::encode(Sha256::digest(&bytes));
    if let Some(asset) = workspace
        .template_assets()
        .filter(TemplateAsset::sha256.eq(&sha256))
        .first()
        .await?
    {
        return Ok(asset);
    }

    let extension = content_type.strip_prefix("image/").unwrap_or("bin");
    let path = format!("template-assets/{}/{sha256}.{extension}", workspace.id);
    let size = bytes.len() as i64;
    storage::disk(TemplateAsset::DISK)?.put(&path, bytes).await?;

    create!(TemplateAsset {
        workspace_id: workspace.id,
        path,
        filename: filename.chars().take(255).collect::<String>(),
        content_type,
        bytes: size,
        sha256,
        created_by: Some(uploader),
    })
    .await
}

/// The slug `/v1/send` names the template by: its name, numbered when another template has it.
pub async fn unique_slug(workspace: &Workspace, name: &str) -> laravel::Result<String> {
    let base = Some(str::slug(name))
        .filter(|slug| !slug.is_empty())
        .unwrap_or_else(|| "template".into());
    let mut slug = base.clone();
    let mut n = 1;
    while workspace.templates().filter(Template::slug.eq(&slug)).exists().await? {
        n += 1;
        slug = format!("{base}-{n}");
    }

    Ok(slug)
}

pub async fn lint(
    template: &Template,
    subject: &str,
    html: &str,
    text: Option<&str>,
) -> laravel::Result<Vec<LintIssue>> {
    let mut issues = Vec::new();
    let mut flag = |level, message: String| issues.push(LintIssue { level, message });

    if let Err(error) = compiles(subject, html, text) {
        flag(LintLevel::Error, format!("The template doesn't compile. {error}"));
    }

    if template.kind == TemplateKind::Marketing {
        if !html.contains("unsubscribe_url") {
            flag(
                LintLevel::Error,
                "Add a {{ unsubscribe_url }} link so people can leave the list.".into(),
            );
        }

        let known = attribute_keys(template.workspace_id).await?;
        let sources = [subject, html, text.unwrap_or_default()].concat();
        for name in variables(&sources) {
            if !BUILT_IN.contains(&name.as_str()) && !known.contains(&name) {
                flag(
                    LintLevel::Warning,
                    format!("No contact has {name}, so {{{{ {name} }}}} renders empty."),
                );
            }
        }
    }

    for source in image_sources(html) {
        if !public_https(&source) {
            flag(
                LintLevel::Warning,
                format!("Email clients can't load {source}; images need a public https address."),
            );
        }
    }
    if html.to_lowercase().contains("<style") {
        flag(
            LintLevel::Warning,
            "Some email clients drop <style> blocks; put the styles that matter inline.".into(),
        );
    }
    if html.len() > CLIP_BYTES {
        flag(
            LintLevel::Warning,
            "Gmail clips emails over 102 KB, hiding the end of this one.".into(),
        );
    }

    Ok(issues)
}

/// The `src` of every `<img>`, except ones a variable fills in.
pub fn image_sources(html: &str) -> Vec<String> {
    let lower = html.to_lowercase();
    let mut sources: Vec<String> = Vec::new();
    for (at, _) in lower.match_indices("<img") {
        let tag = &html[at..at + lower[at..].find('>').unwrap_or(lower.len() - at)];
        let Some(src) = tag.to_lowercase().find("src=").map(|src| &tag[src + 4..]) else {
            continue;
        };
        let source = match src.chars().next() {
            Some(quote @ ('"' | '\'')) => src[1..].split(quote).next(),
            _ => src.split_whitespace().next(),
        }
        .unwrap_or_default();
        if !source.is_empty() && !source.contains("{{") && !sources.iter().any(|seen| seen == source) {
            sources.push(source.to_owned());
        }
    }

    sources
}

fn public_https(url: &str) -> bool {
    let Some(rest) = url.strip_prefix("https://") else {
        return false;
    };
    let host = rest.split(['/', '?', '#']).next().unwrap_or_default();
    let host = match host.rsplit_once(':') {
        Some((name, port)) if !name.is_empty() && port.chars().all(|c| c.is_ascii_digit()) => name,
        _ => host,
    }
    .to_lowercase();

    !(host.is_empty()
        || host == "localhost"
        || host.starts_with("127.")
        || host == "[::1]"
        || [".localhost", ".test", ".local", ".internal"]
            .iter()
            .any(|suffix| host.ends_with(suffix)))
}

pub async fn attribute_keys(workspace_id: Uuid) -> laravel::Result<Vec<String>> {
    db::query!("SELECT DISTINCT jsonb_object_keys(attributes) FROM contacts WHERE workspace_id = {workspace_id}")
        .select_as::<String>()
        .await
}

/// The names a template reads in `{{ … }}`, minus the ones it binds itself with `for` or `set`.
pub fn variables(source: &str) -> Vec<String> {
    let after = |marker: &str| -> Vec<String> {
        source
            .match_indices(marker)
            .filter_map(|(at, _)| identifier(source[at + marker.len()..].trim_start()))
            .collect()
    };
    let bound: Vec<String> = [after("{% for "), after("{% set "), after("{%- for "), after("{%- set ")].concat();

    let mut names = Vec::new();
    for name in [after("{{"), after("{{-")].concat() {
        if !bound.contains(&name)
            && !names.contains(&name)
            && !matches!(name.as_str(), "loop" | "true" | "false" | "none")
        {
            names.push(name);
        }
    }

    names
}

fn identifier(text: &str) -> Option<String> {
    let name: String = text
        .chars()
        .take_while(|c| c.is_ascii_alphanumeric() || *c == '_')
        .collect();

    name.chars()
        .next()
        .filter(|c| c.is_ascii_alphabetic() || *c == '_')
        .map(|_| name)
}
