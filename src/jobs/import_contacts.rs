use std::collections::{HashMap, HashSet};

use laravel::db;
use laravel::model::update;
use laravel::queue::{Queueable, job};
use laravel::storage;
use laravel::str::Uuid;
use serde_json::{Map, Value};

use crate::actions::audience::{self, Consent, NewMember};
use crate::models::{ConsentKind, ContactImport, ContactList, ImportStatus, MemberStatus, Suppression, Workspace};

pub const MAX_ROWS: usize = 100_000;
const PROGRESS_EVERY: usize = 500;

/// Reads an uploaded CSV into a list, writing its counts to the import row as it goes so the page can poll them.
#[derive(Queueable)]
pub struct ImportContacts {
    pub import_id: Uuid,
}

#[job]
impl ImportContacts {
    async fn handle(self) -> laravel::Result<()> {
        let Some(mut import) = ContactImport::find(self.import_id).await? else {
            return Ok(());
        };
        if matches!(import.status, ImportStatus::Done | ImportStatus::Failed) {
            return Ok(());
        }
        update!(import {
            status: ImportStatus::Running
        })
        .await?;

        let outcome = run(&mut import).await?;
        storage::delete(&import.path()).await?;

        let now = Some(laravel::now().timestamp());
        match outcome {
            Ok(()) => {
                update!(import {
                    status: ImportStatus::Done,
                    finished_at: now
                })
                .await
            }
            Err(error) => {
                update!(import {
                    status: ImportStatus::Failed,
                    error: Some(error),
                    finished_at: now,
                })
                .await
            }
        }
        .map(drop)
    }
}

/// The outer error is a fault worth retrying; the inner one is a file we refuse and explain.
async fn run(import: &mut ContactImport) -> laravel::Result<Result<(), String>> {
    let list = ContactList::find_or_fail(import.list_id).await?;
    let bytes = storage::get_with_limit(&import.path(), 64 * 1024 * 1024).await?;
    let mut rows = parse_csv(String::from_utf8_lossy(&bytes).trim_start_matches('\u{feff}')).into_iter();

    let header: Vec<String> = rows
        .next()
        .unwrap_or_default()
        .iter()
        .map(|column| column.trim().to_lowercase())
        .collect();
    let Some(email_at) = header.iter().position(|column| column == "email") else {
        return Ok(Err("The file needs an email column.".into()));
    };
    let rows: Vec<Vec<String>> = rows
        .filter(|row| row.iter().any(|cell| !cell.trim().is_empty()))
        .collect();
    if rows.len() > MAX_ROWS {
        return Ok(Err(format!(
            "The file has {} rows; an import takes up to {MAX_ROWS}.",
            rows.len()
        )));
    }

    let workspace = Workspace::find_or_fail(list.workspace_id).await?;
    let suppressions: HashSet<String> = workspace
        .suppressions()
        .pluck(Suppression::email)
        .await?
        .into_iter()
        .collect();
    let members = member_statuses(&list).await?;
    let mut seen = HashSet::new();
    let (mut imported, mut updated, mut invalid, mut duplicates, mut suppressed) = (0, 0, 0, 0, 0);
    let total = rows.len() as i32;

    for (done, row) in rows.into_iter().enumerate() {
        let cell = |at: usize| row.get(at).map(|value| value.trim()).unwrap_or_default();
        let email = cell(email_at).to_lowercase();

        if !plausible_email(&email) {
            invalid += 1;
        } else if !seen.insert(email.clone()) {
            duplicates += 1;
        } else if suppressions.contains(&email) || members.get(&email) == Some(&MemberStatus::Unsubscribed) {
            suppressed += 1;
        } else {
            if members.contains_key(&email) {
                updated += 1;
            } else {
                imported += 1;
            }
            let member = member_from(&header, &row, email);
            audience::subscribe(
                &list,
                member,
                Consent::new(ConsentKind::ImportAttested, import.attested),
            )
            .await?;
        }

        if (done + 1) % PROGRESS_EVERY == 0 || done + 1 == total as usize {
            update!(import {
                total,
                imported,
                updated,
                invalid,
                duplicates,
                suppressed,
            })
            .await?;
        }
    }

    Ok(Ok(()))
}

#[derive(db::FromRow)]
struct Member {
    email: String,
    status: MemberStatus,
}

/// Someone who left the list stays off it: an old spreadsheet is no reason to write to them again.
async fn member_statuses(list: &ContactList) -> laravel::Result<HashMap<String, MemberStatus>> {
    let list_id = list.id;
    let members = db::query!(
        "SELECT contacts.email, list_members.status FROM list_members
         JOIN contacts ON contacts.id = list_members.contact_id
         WHERE list_members.list_id = {list_id}"
    )
    .select_as::<Member>()
    .await?;

    Ok(members
        .into_iter()
        .map(|member| (member.email, member.status))
        .collect())
}

/// `name` wins over `first_name`/`last_name`; every other column becomes an attribute.
fn member_from(header: &[String], row: &[String], email: String) -> NewMember {
    let value = |column: &str| {
        header
            .iter()
            .position(|name| name == column)
            .and_then(|at| row.get(at))
            .map(|value| value.trim())
            .filter(|value| !value.is_empty())
    };
    let full = [value("first_name"), value("last_name")]
        .into_iter()
        .flatten()
        .collect::<Vec<_>>()
        .join(" ");
    let name = value("name").map(str::to_owned).or((!full.is_empty()).then_some(full));

    let attributes: Map<String, Value> = header
        .iter()
        .zip(row)
        .filter(|(column, value)| {
            !matches!(column.as_str(), "" | "email" | "name" | "first_name" | "last_name") && !value.trim().is_empty()
        })
        .map(|(column, value)| (column.clone(), Value::String(value.trim().to_owned())))
        .collect();

    NewMember {
        email,
        name,
        attributes,
    }
}

fn plausible_email(email: &str) -> bool {
    let Some((local, domain)) = email.rsplit_once('@') else {
        return false;
    };

    email.len() <= 254
        && (1..=64).contains(&local.len())
        && !local.contains('@')
        && domain.contains('.')
        && !domain.starts_with('.')
        && !domain.ends_with('.')
        && !domain.contains("..")
        && !email
            .contains(|c: char| c.is_whitespace() || c.is_control() || matches!(c, ',' | ';' | '<' | '>' | '(' | ')'))
}

/// RFC 4180: quoted fields may hold commas, newlines and doubled quotes.
pub fn parse_csv(text: &str) -> Vec<Vec<String>> {
    let (mut rows, mut row, mut field) = (Vec::new(), Vec::new(), String::new());
    let (mut quoted, mut chars) = (false, text.chars().peekable());

    while let Some(c) = chars.next() {
        match (quoted, c) {
            (true, '"') if chars.peek() == Some(&'"') => {
                chars.next();
                field.push('"');
            }
            (true, '"') => quoted = false,
            (true, c) => field.push(c),
            (false, '"') if field.is_empty() => quoted = true,
            (false, ',') => row.push(std::mem::take(&mut field)),
            (false, '\r') if chars.peek() == Some(&'\n') => {}
            (false, '\n' | '\r') => {
                row.push(std::mem::take(&mut field));
                rows.push(std::mem::take(&mut row));
            }
            (false, c) => field.push(c),
        }
    }
    if !field.is_empty() || !row.is_empty() {
        row.push(field);
        rows.push(row);
    }

    rows
}
