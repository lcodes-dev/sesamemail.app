use laravel::db::Condition;
use laravel::model::{create, model, update};
use laravel::prelude::*;
use laravel::str::Uuid;
use laravel::time::Timestamp;
use serde::{Deserialize, Serialize};

use crate::services::aws::limiter::Throttled;
use crate::services::aws::step_error;

#[model]
pub struct ProvisionStep {
    pub id: Uuid,
    pub subject_type: String,
    pub subject_id: Uuid,
    pub label: String,
    pub status: StepStatus,
    pub detail: Option<String>,
    pub created_at: Timestamp,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum StepStatus {
    Running,
    Ok,
    Failed,
}

#[derive(Clone, Copy, Debug)]
pub struct Subject {
    pub kind: &'static str,
    pub id: Uuid,
}

impl ProvisionStep {
    pub async fn of(subjects: &[Subject]) -> laravel::Result<Vec<ProvisionStep>> {
        let Some(matching) = matching(subjects) else {
            return Ok(Vec::new());
        };

        ProvisionStep::query()
            .filter(matching)
            .order_by(ProvisionStep::created_at.asc())
            .order_by(ProvisionStep::id.asc())
            .get()
            .await
    }

    pub async fn clear(subjects: &[Subject]) -> laravel::Result<()> {
        let Some(matching) = matching(subjects) else {
            return Ok(());
        };

        ProvisionStep::query().filter(matching).delete().await.map(drop)
    }

    /// For workflow steps. A retried step reuses its line, so the log shows each operation once with its latest
    /// outcome, and a throttled try leaves it running rather than failed.
    pub async fn track<T>(
        subject: Subject,
        label: impl Into<String>,
        work: impl Future<Output = laravel::Result<T>>,
        detail: impl FnOnce(&T) -> Option<String>,
    ) -> laravel::Result<T> {
        let label = label.into();
        let mut line = Self::start(subject, &label).await?;

        match work.await {
            Ok(value) => {
                update!(line {
                    status: StepStatus::Ok,
                    detail: detail(&value),
                })
                .await?;
                Ok(value)
            }
            Err(error) if error.is::<Throttled>() => {
                update!(line {
                    detail: Some("waiting for the SES rate limit".to_owned()),
                })
                .await?;
                Err(step_error(error))
            }
            Err(error) => {
                update!(line {
                    status: StepStatus::Failed,
                    detail: Some(error.to_string()),
                })
                .await?;
                Err(step_error(error))
            }
        }
    }

    async fn start(subject: Subject, label: &str) -> laravel::Result<ProvisionStep> {
        let existing = ProvisionStep::first_where(
            ProvisionStep::subject_type.eq(subject.kind)
                & ProvisionStep::subject_id.eq(subject.id)
                & ProvisionStep::label.eq(label),
        )
        .await?;

        match existing {
            Some(mut line) => {
                update!(line {
                    status: StepStatus::Running,
                    detail: None::<String>,
                })
                .await?;
                Ok(line)
            }
            None => {
                create!(ProvisionStep {
                    subject_type: subject.kind,
                    subject_id: subject.id,
                    label: label,
                    status: StepStatus::Running,
                    created_at: laravel::now(),
                })
                .await
            }
        }
    }
}

fn matching(subjects: &[Subject]) -> Option<Condition> {
    subjects
        .iter()
        .map(|subject| ProvisionStep::subject_type.eq(subject.kind) & ProvisionStep::subject_id.eq(subject.id))
        .reduce(|any, next| any | next)
}
