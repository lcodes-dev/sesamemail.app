package automations

import (
	"context"
	"errors"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/queue"
	"uuid"

	"app/actions"
	"app/audience"
	"app/billing"
	"app/events"
	"app/models"
	"app/segments"
	"app/webhooks"
)

// tryAgainAfter is how long an email waits that can't be sent now but could be later.
const tryAgainAfter = 15 * time.Minute

// Advance takes one person through every step that is due, up to the next wait.
type Advance struct {
	EnrollmentID uuid.UUID `json:"enrollment_id"`
}

func (Advance) JobName() string { return "automations.advance" }

func (Advance) JobOptions() queue.Options {
	return queue.Options{Tries: 5, Backoff: []time.Duration{30 * time.Second, 5 * time.Minute}, Timeout: time.Minute}
}

// Handle does it all in one transaction, so a step that went wrong leaves nothing half done and no email goes out twice.
func (j Advance) Handle(ctx context.Context) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		enrollment, err := model.Query[models.Enrollment]().WhereEq("id", j.EnrollmentID).LockForNoKeyUpdate().First(ctx)
		if db.IsNotFound(err) {
			return nil
		} else if err != nil {
			return err
		}
		if enrollment.Status != models.Enrolled || enrollment.WakeAt == nil || enrollment.WakeAt.After(date.Now(ctx)) {
			return nil
		}
		t, err := travellerOf(ctx, &enrollment)
		if err != nil || t.automation.Status != models.AutomationActive {
			// One that is paused wakes everyone once it goes on.
			return err
		}
		if reason := t.mustLeave(); reason != "" {
			return Leave(ctx, &enrollment, reason)
		}

		return t.goOn(ctx)
	})
}

// traveller is one person on their way through an automation.
type traveller struct {
	enrollment *models.Enrollment
	automation models.Automation
	workspace  models.Workspace
	flow       models.Flow
	contact    models.Contact
	list       *models.ContactList
	membership models.MemberStatus
}

func travellerOf(ctx context.Context, enrollment *models.Enrollment) (*traveller, error) {
	t := &traveller{enrollment: enrollment}
	var err error
	if t.automation, err = model.Find[models.Automation](ctx, enrollment.AutomationID); err != nil {
		return nil, err
	}
	version, err := model.Find[models.AutomationVersion](ctx, enrollment.VersionID)
	if err != nil {
		return nil, err
	}
	t.flow = version.Flow.V
	if t.workspace, err = model.Find[models.Workspace](ctx, enrollment.WorkspaceID); err != nil {
		return nil, err
	}
	if t.contact, err = model.Find[models.Contact](ctx, enrollment.ContactID); err != nil {
		return nil, err
	}
	if t.automation.Kind != models.MarketingAutomation {
		return t, nil
	}
	list, err := model.Find[models.ContactList](ctx, *t.automation.ListID)
	if err != nil {
		return nil, err
	}
	t.list = &list
	t.membership, err = models.MemberStatusOf(ctx, &list, t.contact.ID)

	return t, err
}

func (t *traveller) mustLeave() string {
	switch {
	case t.contact.Status != models.ContactActive:
		return "address stopped working"
	case t.list != nil && t.membership != models.MemberSubscribed:
		return "not subscribed"
	}

	return ""
}

func (t *traveller) goOn(ctx context.Context) error {
	step, after := find(t.flow.Steps, *t.enrollment.StepID, nil)
	for step != nil {
		next, wait, err := t.take(ctx, step, after)
		if err != nil {
			return err
		}
		if t.enrollment.Status != models.Enrolled {
			return nil
		}
		if wait != nil {
			return wakeAt(ctx, t.enrollment, wait.until, db.Values{"step_id": wait.step.ID, "waiting_for": models.OptionalString(wait.event)})
		}
		if next == nil {
			break
		}
		step, after = find(t.flow.Steps, next.ID, nil)
	}

	return finish(ctx, t.enrollment, models.EnrollmentDone, "")
}

// pause is a stop on the way: at which step to go on, and when, or sooner if the event comes.
type pause struct {
	step  *models.Step
	until time.Time
	event string
}

// take does one step, and says which comes next or how long to stop first.
func (t *traveller) take(ctx context.Context, step, after *models.Step) (next *models.Step, wait *pause, err error) {
	now := date.Now(ctx)
	switch step.Type {
	case models.WaitStep:
		if err := t.log(ctx, step, models.StepWaited, "", nil); err != nil || after == nil {
			return after, nil, err
		}
		return after, &pause{step: after, until: until(step, now, t.flow.TimeZone)}, nil
	case models.WaitForStep:
		return t.waitFor(ctx, step, after, now)
	case models.IfStep:
		return t.ask(ctx, step, after, now)
	case models.SendStep:
		again, err := t.send(ctx, step)
		if err != nil || !again {
			return after, nil, err
		}
		return step, &pause{step: step, until: now.Add(tryAgainAfter)}, nil
	case models.UpdateStep:
		if err := t.update(ctx, step); err != nil {
			return nil, nil, err
		}
		return after, nil, t.log(ctx, step, models.StepDone, "", nil)
	case models.WebhookStep:
		return after, nil, t.tell(ctx, step)
	case models.ExitStep:
		return nil, nil, t.log(ctx, step, models.StepDone, "", nil)
	}

	return after, nil, nil
}

// waitFor stops until the event. A person who is on the step already either had it happen, which cleared what they wait
// for, or ran out of time.
func (t *traveller) waitFor(ctx context.Context, step, after *models.Step, now time.Time) (*models.Step, *pause, error) {
	stopped, err := model.Query[models.EnrollmentStep]().WhereEq("enrollment_id", t.enrollment.ID).WhereEq("step_id", step.ID).
		WhereEq("outcome", models.StepWaited).Exists(ctx)
	if err != nil {
		return nil, nil, err
	}
	if stopped {
		return t.choose(ctx, step, after, t.enrollment.WaitingFor == nil)
	}
	early, err := model.Query[models.ContactEvent]().WhereEq("contact_id", t.contact.ID).WhereEq("name", step.Event).
		Where("created_at", ">", t.enrollment.StartedAt).Exists(ctx)
	if err != nil {
		return nil, nil, err
	}
	if early {
		return t.choose(ctx, step, after, true)
	}
	if err := t.log(ctx, step, models.StepWaited, "", nil); err != nil {
		return nil, nil, err
	}

	return nil, &pause{step: step, until: until(step, now, t.flow.TimeZone), event: step.Event}, nil
}

// ask answers a choice. One about the last email can give people a while to read it first.
func (t *traveller) ask(ctx context.Context, step, after *models.Step, now time.Time) (*models.Step, *pause, error) {
	yes, err := t.meets(ctx, step)
	if err != nil {
		return nil, nil, err
	}
	if yes || step.LastEmail == "" || step.Amount == 0 {
		return t.choose(ctx, step, after, yes)
	}
	started, err := model.Query[models.EnrollmentStep]().WhereEq("enrollment_id", t.enrollment.ID).WhereEq("step_id", step.ID).
		WhereEq("outcome", models.StepWaited).First(ctx)
	switch {
	case db.IsNotFound(err):
		started.CreatedAt = now
		err = t.log(ctx, step, models.StepWaited, "", nil)
	case err == nil && !until(step, started.CreatedAt, t.flow.TimeZone).After(now):
		return t.choose(ctx, step, after, false)
	}
	if err != nil {
		return nil, nil, err
	}

	return nil, &pause{step: step, until: until(step, started.CreatedAt, t.flow.TimeZone), event: aReader}, nil
}

func (t *traveller) choose(ctx context.Context, step, after *models.Step, yes bool) (*models.Step, *pause, error) {
	outcome, side := models.StepNo, step.No
	if yes {
		outcome, side = models.StepYes, step.Yes
	}

	return branch(side, after), nil, t.log(ctx, step, outcome, "", nil)
}

func (t *traveller) meets(ctx context.Context, step *models.Step) (bool, error) {
	if step.LastEmail != "" {
		return t.engaged(ctx, step.LastEmail)
	}
	condition, args, err := segments.Compile(ctx, t.workspace.ID, listOf(&t.automation), *step.Filter)
	if err != nil {
		return false, err
	}

	return model.Query[models.Contact]().WhereEq("id", t.contact.ID).WhereRaw("("+condition+")", args...).Exists(ctx)
}

// engaged says whether they did something with the last email they got from this automation.
func (t *traveller) engaged(ctx context.Context, did models.EventType) (bool, error) {
	last, err := model.Query[models.EnrollmentStep]().WhereEq("enrollment_id", t.enrollment.ID).WhereEq("outcome", models.StepSent).
		WhereNotNull("message_id").OrderByDesc("id").First(ctx)
	if db.IsNotFound(err) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	happened := []models.EventType{did}
	if did == models.OpenEvent {
		// Somebody who clicked read it, even where their mail app hides opens.
		happened = append(happened, models.ClickEvent)
	}

	return model.Query[models.EmailEvent]().WhereEq("message_id", *last.MessageID).WhereIn("event_type", happened).
		WhereEq("machine", false).Exists(ctx)
}

func (t *traveller) update(ctx context.Context, step *models.Step) error {
	attributes := map[string]any{}
	for name, value := range step.Set {
		attributes[name] = value
	}
	for _, name := range step.Unset {
		attributes[name] = nil
	}
	contact, _, err := audience.Upsert(ctx, t.workspace.ID, audience.NewMember{Email: t.contact.Email, Attributes: attributes})
	if err != nil {
		return err
	}
	t.contact = contact
	if step.JoinID != nil {
		list, err := model.Find[models.ContactList](ctx, *step.JoinID)
		if err != nil && !db.IsNotFound(err) {
			return err
		} else if err == nil {
			// Nobody agreed to this list yet, so it asks them.
			list.DoubleOptIn = true
			if _, err := audience.Join(ctx, &list, &t.contact, audience.Consent{Kind: models.ConsentAPI}); err != nil {
				return err
			}
		}
	}
	if step.Leave && t.list != nil {
		if err := audience.Unsubscribe(ctx, t.list, &t.contact, audience.Consent{Kind: models.ConsentUnsubscribed, Attested: true, Detail: map[string]any{"automation_id": t.automation.ID}}); err != nil {
			return err
		}
		// Leaving the list ended this automation for them.
		return model.Refresh(ctx, t.enrollment)
	}

	return nil
}

func (t *traveller) tell(ctx context.Context, step *models.Step) error {
	known, err := model.Query[models.WebhookEndpoint]().WhereEq("id", *step.EndpointID).Exists(ctx)
	if err != nil {
		return err
	}
	if !known {
		return t.log(ctx, step, models.StepNotSent, "the webhook endpoint was deleted", nil)
	}
	_, err = webhooks.Send(ctx, events.Activity{
		WorkspaceID: t.workspace.ID, Type: events.AutomationStep, OccurredAt: date.Now(ctx), ContactID: &t.contact.ID,
		Data: map[string]any{
			"automation_id": t.automation.ID, "automation": t.automation.Name, "step": nameOf(step), "contact_id": t.contact.ID,
			"email": t.contact.Email, "properties": t.enrollment.Properties.V,
		},
	}, *step.EndpointID)
	if err != nil {
		return err
	}

	return t.log(ctx, step, models.StepDone, "", nil)
}

// send emails them, and says whether to try again later. A problem with the sender keeps everyone where they are, while
// one with this person's address only skips the email.
func (t *traveller) send(ctx context.Context, step *models.Step) (again bool, err error) {
	version, err := model.Find[models.TemplateVersion](ctx, *step.TemplateVersionID)
	if db.IsNotFound(err) {
		return false, t.log(ctx, step, models.StepNotSent, "the email was deleted", nil)
	} else if err != nil {
		return false, err
	}
	subject := version.Subject
	if step.Subject != "" {
		subject = step.Subject
	}
	compiled, err := actions.CompileTemplate(subject, version.HTML, version.Text)
	if err != nil {
		return false, t.log(ctx, step, models.StepNotSent, err.Error(), nil)
	}
	payload, err := audience.Write(ctx, compiled, &t.contact, t.list, map[string]any{"event": t.enrollment.Properties.V})
	if err != nil {
		return false, t.log(ctx, step, models.StepNotSent, err.Error(), nil)
	}
	payload.From, payload.To = t.automation.FromAddress, []string{t.contact.Email}
	payload.Tags = [][2]string{{"ses:feedback-id-a", models.FeedbackID(t.automation.ID)}}

	message, refused, err := t.admit(ctx, payload)
	switch {
	case err != nil:
		return false, err
	case refused == nil:
		if err := t.setProblem(ctx, ""); err != nil {
			return false, err
		}
		return false, t.log(ctx, step, models.StepSent, "", &message.ID)
	case refused.Code == "suppression":
		return false, t.log(ctx, step, models.StepNotSent, "the address is suppressed", nil)
	case refused.Code == "sandbox" || refused.Code == "validation":
		return false, t.log(ctx, step, models.StepNotSent, refused.Message, nil)
	}

	return true, t.setProblem(ctx, refused.Message)
}

func (t *traveller) admit(ctx context.Context, payload models.Payload) (message models.Message, refused *actions.SendError, err error) {
	err = db.Transaction(ctx, func(ctx context.Context) error {
		if t.workspace.SendingStatus == models.Paused {
			return &actions.SendError{Code: "paused", Message: "The workspace can't send right now."}
		}
		gate, err := billing.GateOf(ctx, &t.workspace)
		if err != nil {
			return err
		}
		if !gate.Has(models.Marketing) {
			return &actions.SendError{Code: "plan_required", Message: "Automations need the Marketing add-on."}
		}
		admission, err := actions.OpenAdmission(ctx, &t.workspace, t.automation.FromAddress, "")
		if err != nil {
			return err
		}
		message, err = admission.Send(ctx, actions.Message{
			Origin: actions.AutomationSend, Payload: payload, ContactID: &t.contact.ID,
			RequestDigest: models.HashToken("automation:" + uuid.NewV7().String()),
		})

		return err
	})
	if refusal, ok := errors.AsType[*actions.SendError](err); ok {
		return message, refusal, nil
	}

	return message, nil, err
}

func (t *traveller) setProblem(ctx context.Context, problem string) error {
	if t.automation.Problem == nil && problem == "" || t.automation.Problem != nil && *t.automation.Problem == problem {
		return nil
	}

	return model.Update(ctx, &t.automation, db.Values{"problem": models.OptionalString(problem)})
}

func (t *traveller) log(ctx context.Context, step *models.Step, outcome models.StepOutcome, detail string, messageID *uuid.UUID) error {
	return model.Create(ctx, &models.EnrollmentStep{
		EnrollmentID: t.enrollment.ID, AutomationID: t.automation.ID, StepID: step.ID, Outcome: outcome,
		Detail: models.OptionalString(detail), MessageID: messageID, CreatedAt: date.Now(ctx),
	})
}
