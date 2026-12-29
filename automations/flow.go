// Package automations takes contacts one by one through what a workspace set up: emails, waits and choices.
package automations

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"go.laravel.com/model"
	"uuid"

	"app/actions"
	"app/audience"
	"app/models"
	"app/segments"
)

// find is the step with the ID, and the one that comes after it once it's done with its own branches.
func find(steps []models.Step, id string, after *models.Step) (step, next *models.Step) {
	for i := range steps {
		following := after
		if i+1 < len(steps) {
			following = &steps[i+1]
		}
		if steps[i].ID == id {
			return &steps[i], following
		}
		for _, branch := range [][]models.Step{steps[i].Yes, steps[i].No} {
			if step, next := find(branch, id, following); step != nil {
				return step, next
			}
		}
	}

	return nil, nil
}

// branch is where a choice leads: the first step of its side, or on past it when that side has none.
func branch(steps []models.Step, after *models.Step) *models.Step {
	if len(steps) > 0 {
		return &steps[0]
	}

	return after
}

// until is when a wait that starts now ends.
func until(step *models.Step, now time.Time, zone string) time.Time {
	at := now
	switch step.Unit {
	case models.Days:
		at = now.AddDate(0, 0, step.Amount)
	case models.Hours:
		at = now.Add(time.Duration(step.Amount) * time.Hour)
	default:
		at = now.Add(time.Duration(step.Amount) * time.Minute)
	}
	place, err := time.LoadLocation(zone)
	if err != nil {
		place = time.UTC
	}
	local := at.In(place)
	if clock, err := time.Parse("15:04", step.At); err == nil {
		day := time.Date(local.Year(), local.Month(), local.Day(), clock.Hour(), clock.Minute(), 0, 0, place)
		if day.Before(local) {
			day = day.AddDate(0, 0, 1)
		}
		local = day
	}
	for step.Weekdays && (local.Weekday() == time.Saturday || local.Weekday() == time.Sunday) {
		local = local.AddDate(0, 0, 1)
	}

	return local.UTC()
}

const (
	mostSteps   = 100
	mostChoices = 5
	mostWait    = 365 * 24 * time.Hour
)

// ToDo is something to fix before an automation can start.
type ToDo struct {
	// Where is the ID of the step it's about, or "trigger", "steps" or "from".
	Where string `json:"where"`
	Text  string `json:"text"`
	step  string
}

func (t ToDo) String() string {
	if t.step == "" {
		return t.Text
	}

	return t.step + ": " + t.Text
}

// checker looks for what keeps a flow from working.
type checker struct {
	automation *models.Automation
	workspace  *models.Workspace
	seen       map[string]bool
	sends      int
	todos      []ToDo
}

// Check is the first thing to fix before the automation can start, or "".
func Check(ctx context.Context, workspace *models.Workspace, automation *models.Automation) (string, error) {
	todos, err := Unfinished(ctx, workspace, automation)
	if err != nil || len(todos) == 0 {
		return "", err
	}

	return todos[0].String(), nil
}

// Unfinished is everything to fix before the automation can start, from top to bottom.
func Unfinished(ctx context.Context, workspace *models.Workspace, automation *models.Automation) ([]ToDo, error) {
	flow := automation.Draft.V
	c := &checker{automation: automation, workspace: workspace, seen: map[string]bool{}, todos: []ToDo{}}
	if reason := checkTrigger(automation, flow); reason != "" {
		c.todos = append(c.todos, ToDo{Where: "trigger", Text: reason})
	}
	if len(flow.Steps) == 0 {
		c.todos = append(c.todos, ToDo{Where: "steps", Text: "Add at least one step."})
	}
	if err := c.steps(ctx, flow.Steps, 0); err != nil {
		return nil, err
	}
	if c.sends == 0 {
		return c.todos, nil
	}
	reason, err := checkSender(ctx, workspace, automation)
	if reason != "" {
		c.todos = append(c.todos, ToDo{Where: "from", Text: reason})
	}

	return c.todos, err
}

func checkSender(ctx context.Context, workspace *models.Workspace, automation *models.Automation) (string, error) {
	if automation.FromAddress == "" {
		return "Pick the address it sends from.", nil
	}
	if automation.Kind == models.MarketingAutomation {
		return actions.CanSendMarketing(ctx, workspace, automation.FromAddress)
	}

	return actions.CanSend(ctx, workspace, automation.FromAddress)
}

func checkTrigger(automation *models.Automation, flow models.Flow) string {
	switch {
	case automation.Kind == models.MarketingAutomation && automation.ListID == nil:
		return "Pick the list it writes to."
	case flow.Trigger.Type == models.OnJoined && automation.ListID == nil:
		return "Pick another way to start: this automation has no list to join."
	case flow.Trigger.Type == models.OnEvent && !audience.EventName.MatchString(flow.Trigger.Event):
		return "Name the event that starts it, such as trial_ending."
	case !slices.Contains([]models.TriggerType{models.OnEvent, models.OnJoined, models.OnAPI}, flow.Trigger.Type):
		return "Pick what starts it."
	case flow.LeaveOn != "" && !audience.EventName.MatchString(flow.LeaveOn):
		return "Event names have small letters, numbers and _ only."
	case flow.Entry.Rule == models.EnterAfterDays && flow.Entry.Days < 1:
		return "Say after how many days somebody can start again."
	}

	return ""
}

func (c *checker) steps(ctx context.Context, steps []models.Step, depth int) error {
	for i := range steps {
		step := &steps[i]
		reason, err := c.step(ctx, step, i == len(steps)-1 && depth > 0)
		if err != nil {
			return err
		}
		switch {
		case step.ID == "" || c.seen[step.ID]:
			reason = "two steps have the same ID."
		case len(c.seen) == mostSteps:
			reason = fmt.Sprintf("use up to %d steps.", mostSteps)
		case depth > mostChoices:
			reason = "put fewer choices inside each other."
		}
		c.seen[step.ID] = true
		if reason != "" {
			c.todos = append(c.todos, ToDo{Where: step.ID, Text: reason, step: nameOf(step)})
		}
		if depth > mostChoices || len(c.seen) > mostSteps {
			return nil
		}
		for _, side := range [][]models.Step{step.Yes, step.No} {
			if err := c.steps(ctx, side, depth+1); err != nil {
				return err
			}
		}
	}

	return nil
}

func (c *checker) step(ctx context.Context, step *models.Step, last bool) (string, error) {
	if (len(step.Yes) > 0 || len(step.No) > 0) && step.Type != models.IfStep && step.Type != models.WaitForStep {
		return "only choices have branches.", nil
	}
	switch step.Type {
	case models.SendStep:
		c.sends++
		return c.email(ctx, step)
	case models.WaitStep:
		return checkWait(step, step.At != ""), nil
	case models.WaitForStep:
		if !audience.EventName.MatchString(step.Event) {
			return "name the event to wait for.", nil
		}
		return checkWait(step, false), nil
	case models.IfStep:
		if step.LastEmail == models.OpenEvent || step.LastEmail == models.ClickEvent {
			if c.sends == 0 {
				return "add an email before asking about it.", nil
			}
			if step.Amount != 0 {
				return checkWait(step, false), nil
			}
			return "", nil
		}
		if step.Filter == nil || len(step.Filter.Conditions) == 0 {
			return "add a condition.", nil
		}
		_, _, err := segments.Compile(ctx, listOf(c.automation), *step.Filter)
		if invalid, ok := errors.AsType[segments.Invalid](err); ok {
			return string(invalid), nil
		}
		return "", err
	case models.UpdateStep:
		return c.update(ctx, step)
	case models.WebhookStep:
		return exists(ctx, model.Query[models.WebhookEndpoint]().WhereEq("workspace_id", c.workspace.ID), step.EndpointID, "pick a webhook endpoint.")
	case models.ExitStep:
		if !last {
			return "only the end of a branch can end the automation.", nil
		}
		return "", nil
	}

	return "this kind of step doesn't exist.", nil
}

func (c *checker) email(ctx context.Context, step *models.Step) (string, error) {
	if step.TemplateVersionID == nil {
		return "not written yet.", nil
	}
	kind := models.TemplateMarketing
	if c.automation.Kind == models.AccountAutomation {
		kind = models.TemplateTransactional
	}
	approved, err := model.Query[models.TemplateVersion]().
		Join("templates", "templates.id", "=", "template_versions.template_id").
		Join("template_approvals", "template_approvals.template_version_id", "=", "template_versions.id").
		WhereEq("template_versions.id", *step.TemplateVersionID).
		WhereEq("templates.workspace_id", c.workspace.ID).
		WhereEq("templates.kind", kind).
		Exists(ctx)
	if err != nil || approved {
		return "", err
	}

	return "pick an approved email.", nil
}

func checkWait(step *models.Step, zeroAllowed bool) string {
	length := map[models.WaitUnit]time.Duration{models.Minutes: time.Minute, models.Hours: time.Hour, models.Days: 24 * time.Hour}[step.Unit]
	switch {
	case length == 0 || step.Amount < 0 || step.Amount == 0 && !zeroAllowed:
		return "say how long to wait."
	case step.Amount > int(mostWait/length):
		return "wait a year at most."
	}
	if step.At != "" {
		if _, err := time.Parse("15:04", step.At); err != nil {
			return "pick a time such as 09:00."
		}
	}

	return ""
}

func (c *checker) update(ctx context.Context, step *models.Step) (string, error) {
	if len(step.Set) == 0 && len(step.Unset) == 0 && !step.Leave && step.JoinID == nil {
		return "pick what to change.", nil
	}
	for name := range step.Set {
		if strings.TrimSpace(name) == "" {
			return "name the field to change.", nil
		}
	}
	if step.Leave && c.automation.ListID == nil {
		return "this automation has no list to take people off.", nil
	}
	if step.JoinID == nil {
		return "", nil
	}

	return exists(ctx, model.Query[models.ContactList]().WhereEq("workspace_id", c.workspace.ID), step.JoinID, "pick a list.")
}

func exists[T any](ctx context.Context, ours *model.Builder[T], id *uuid.UUID, otherwise string) (string, error) {
	if id == nil {
		return otherwise, nil
	}
	found, err := ours.WhereEq("id", *id).Exists(ctx)
	if err != nil || found {
		return "", err
	}

	return otherwise, nil
}

func listOf(automation *models.Automation) uuid.UUID {
	if automation.ListID == nil {
		return uuid.UUID{}
	}

	return *automation.ListID
}

var stepNames = map[models.StepType]string{
	models.SendStep: "Send email", models.WaitStep: "Wait", models.WaitForStep: "Wait for an event", models.IfStep: "Yes or no",
	models.UpdateStep: "Update contact", models.WebhookStep: "Tell your app", models.ExitStep: "End here",
}

func nameOf(step *models.Step) string {
	if step.Name != "" {
		return step.Name
	}

	return stepNames[step.Type]
}

// EmailsIn are the versions of emails the steps send.
func EmailsIn(steps []models.Step) []uuid.UUID {
	var ids []uuid.UUID
	for i := range steps {
		if steps[i].TemplateVersionID != nil {
			ids = append(ids, *steps[i].TemplateVersionID)
		}
		ids = append(ids, EmailsIn(steps[i].Yes)...)
		ids = append(ids, EmailsIn(steps[i].No)...)
	}

	return ids
}
