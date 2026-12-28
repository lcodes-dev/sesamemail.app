package models

import (
	"time"

	"go.laravel.com/db"
	"uuid"
)

// Automation sends emails to one contact at a time, each on their own schedule, once something happens.
type Automation struct {
	ID          uuid.UUID        `json:"id"`
	WorkspaceID uuid.UUID        `json:"workspace_id"`
	Name        string           `json:"name"`
	Kind        AutomationKind   `json:"kind"`
	Status      AutomationStatus `json:"status" db:",default"`
	// ListID is whose subscribers a marketing automation writes to.
	ListID      *uuid.UUID    `json:"list_id"`
	FromAddress string        `json:"from_address"`
	Draft       db.JSON[Flow] `json:"draft"`
	// VersionID is what new people go through. Those already in it finish the version they started.
	VersionID *uuid.UUID `json:"version_id"`
	// Problem is why its emails wait, such as a sender that can't send now.
	Problem *string `json:"problem"`
	// NextEntryAt spreads people out when very many start at once.
	NextEntryAt *time.Time `json:"-"`
	CreatedBy   *uuid.UUID `json:"created_by"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`

	Workspace *Workspace         `json:"workspace,omitzero" model:"belongs_to"`
	List      *ContactList       `json:"list,omitzero" model:"belongs_to"`
	Version   *AutomationVersion `json:"version,omitzero" model:"belongs_to"`
}

type AutomationKind string

const (
	MarketingAutomation AutomationKind = "marketing"
	// AccountAutomation is for emails people need, such as about their trial or a payment. They have no unsubscribe link.
	AccountAutomation AutomationKind = "account"
)

type AutomationStatus string

const (
	AutomationDraft  AutomationStatus = "draft"
	AutomationActive AutomationStatus = "active"
	AutomationPaused AutomationStatus = "paused"
)

// AutomationVersion is what an automation did from one publication to the next. It never changes.
type AutomationVersion struct {
	ID           uuid.UUID     `json:"id"`
	AutomationID uuid.UUID     `json:"automation_id"`
	Number       int           `json:"number"`
	Flow         db.JSON[Flow] `json:"flow"`
	PublishedBy  *uuid.UUID    `json:"published_by"`
	CreatedAt    time.Time     `json:"created_at"`
}

// Flow is when an automation starts, what it does, and when somebody leaves early.
type Flow struct {
	Trigger Trigger `json:"trigger"`
	Entry   Entry   `json:"entry"`
	// LeaveOn is the event that ends it early, such as a purchase.
	LeaveOn string `json:"leave_on,omitempty"`
	// TimeZone is where "at 9:00" is.
	TimeZone string `json:"time_zone"`
	Steps    []Step `json:"steps"`
}

type Trigger struct {
	Type TriggerType `json:"type"`
	// Event is what an event trigger waits for, and Where the properties it must have.
	Event string            `json:"event,omitempty"`
	Where map[string]string `json:"where,omitempty"`
}

type TriggerType string

const (
	OnEvent  TriggerType = "event"
	OnJoined TriggerType = "joined"
	OnAPI    TriggerType = "api"
)

type Entry struct {
	Rule EntryRule `json:"rule"`
	// Days is how long after they started somebody may start again.
	Days int `json:"days,omitempty"`
}

type EntryRule string

const (
	EnterOnce      EntryRule = "once"
	EnterAgain     EntryRule = "again"
	EnterAfterDays EntryRule = "after_days"
)

// Step is one thing an automation does. The fields after Name depend on its type.
type Step struct {
	ID   string   `json:"id"`
	Type StepType `json:"type"`
	Name string   `json:"name,omitempty"`

	TemplateVersionID *uuid.UUID `json:"template_version_id,omitempty"`
	Subject           string     `json:"subject,omitempty"`

	Amount int      `json:"amount,omitempty"`
	Unit   WaitUnit `json:"unit,omitempty"`
	// At holds a wait until this time of day, such as 09:00, and Weekdays skips Saturday and Sunday.
	At       string `json:"at,omitempty"`
	Weekdays bool   `json:"weekdays,omitempty"`
	// Event is what a wait for an event waits for.
	Event string `json:"event,omitempty"`

	// Filter is what a choice asks about the contact. LastEmail asks instead whether they opened or clicked the email
	// before it, and Amount and Unit are how long they have to do so.
	Filter    *Filter   `json:"filter,omitempty"`
	LastEmail EventType `json:"last_email,omitempty"`

	Set    map[string]string `json:"set,omitempty"`
	Unset  []string          `json:"unset,omitempty"`
	Leave  bool              `json:"leave,omitempty"`
	JoinID *uuid.UUID        `json:"join_id,omitempty"`

	EndpointID *uuid.UUID `json:"endpoint_id,omitempty"`

	// Yes and No are what happens next in each case. Both then go on with the step after this one.
	Yes []Step `json:"yes,omitempty"`
	No  []Step `json:"no,omitempty"`
}

type StepType string

const (
	SendStep    StepType = "send"
	WaitStep    StepType = "wait"
	WaitForStep StepType = "wait_for"
	IfStep      StepType = "if"
	UpdateStep  StepType = "update"
	WebhookStep StepType = "webhook"
	ExitStep    StepType = "exit"
)

type WaitUnit string

const (
	Minutes WaitUnit = "minutes"
	Hours   WaitUnit = "hours"
	Days    WaitUnit = "days"
)

// Enrollment is one contact's way through an automation.
type Enrollment struct {
	ID           uuid.UUID        `json:"id"`
	WorkspaceID  uuid.UUID        `json:"workspace_id"`
	AutomationID uuid.UUID        `json:"automation_id"`
	VersionID    uuid.UUID        `json:"version_id"`
	ContactID    uuid.UUID        `json:"contact_id"`
	Status       EnrollmentStatus `json:"status" db:",default"`
	// Reason is why they left before the end.
	Reason *string `json:"reason"`
	// Properties came with the event that started it. Emails can use them as event.name.
	Properties db.JSON[map[string]any] `json:"properties"`
	// StepID is what comes next, at WakeAt. WaitingFor is an event that would bring it forward.
	StepID     *string    `json:"step_id"`
	WaitingFor *string    `json:"waiting_for"`
	WakeAt     *time.Time `json:"wake_at"`
	StartedAt  time.Time  `json:"started_at"`
	FinishedAt *time.Time `json:"finished_at"`
	CreatedAt  time.Time  `json:"created_at"`
	UpdatedAt  time.Time  `json:"updated_at"`

	Automation *Automation        `json:"automation,omitzero" model:"belongs_to"`
	Version    *AutomationVersion `json:"version,omitzero" model:"belongs_to"`
	Contact    *Contact           `json:"contact,omitzero" model:"belongs_to"`
	Steps      []EnrollmentStep   `json:"steps,omitzero" model:"has_many"`
}

type EnrollmentStatus string

const (
	Enrolled         EnrollmentStatus = "running"
	EnrollmentDone   EnrollmentStatus = "done"
	EnrollmentLeft   EnrollmentStatus = "left"
	EnrollmentFailed EnrollmentStatus = "failed"
)

// EnrollmentStep is one thing that was done for one contact.
type EnrollmentStep struct {
	ID           uuid.UUID   `json:"id"`
	EnrollmentID uuid.UUID   `json:"enrollment_id"`
	AutomationID uuid.UUID   `json:"automation_id"`
	StepID       string      `json:"step_id"`
	Outcome      StepOutcome `json:"outcome"`
	Detail       *string     `json:"detail"`
	MessageID    *uuid.UUID  `json:"message_id"`
	CreatedAt    time.Time   `json:"created_at"`
}

type StepOutcome string

const (
	StepSent    StepOutcome = "sent"
	StepWaited  StepOutcome = "waited"
	StepYes     StepOutcome = "yes"
	StepNo      StepOutcome = "no"
	StepDone    StepOutcome = "done"
	StepNotSent StepOutcome = "not_sent"
)

// ContactEvent is something a contact did in the customer's own product.
type ContactEvent struct {
	ID          uuid.UUID               `json:"id"`
	WorkspaceID uuid.UUID               `json:"workspace_id"`
	ContactID   uuid.UUID               `json:"contact_id"`
	Name        string                  `json:"name"`
	Properties  db.JSON[map[string]any] `json:"properties"`
	OccurredAt  time.Time               `json:"occurred_at"`
	CreatedAt   time.Time               `json:"created_at"`
}
