package mcp

import (
	"context"
	"encoding/json"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/urls"

	"app/automations"
	"app/billing"
	"app/models"
)

type newAutomation struct {
	inWorkspace
	Name string         `json:"name" jsonschema:"What people in Sesame call it, such as \"Trial ending\"."`
	Kind string         `json:"kind" jsonschema:"\"marketing\" writes to a list's subscribers, \"account\" is for emails people need, such as about their trial. Account emails have no unsubscribe link."`
	List string         `json:"list,omitempty" jsonschema:"The name of the list a marketing automation writes to."`
	From string         `json:"from,omitempty" jsonschema:"The address it sends from. It must be one the workspace verified."`
	Flow map[string]any `json:"flow" jsonschema:"{trigger: {type: \"joined\" | \"event\" | \"api\", event?, where?: {property: value}}, entry: {rule: \"once\" | \"again\" | \"after_days\", days?}, leave_on?: event, time_zone: \"Europe/Rome\", steps: [...]}. A step is {id, type, name?} plus, for send: template (slug), subject?; wait: amount, unit (minutes|hours|days), at? (09:00), weekdays?; wait_for: event, amount, unit, yes: [steps], no: [steps]; if: last_email (open|click) with amount and unit for how long to wait for it, or filter {match: all|any, conditions: [{field, op, value}]}, yes, no; update: set {field: value}, unset [field], leave; exit, only last on a branch."`
}

type automationResponse struct {
	URL   string `json:"url"`
	ToFix string `json:"to_fix"`
}

// draftAutomation saves an automation for a person to look at. Only they can turn it on.
func draftAutomation(ctx context.Context, token *models.PersonalAccessToken, in newAutomation) (any, error) {
	workspace, err := workspaceFor(ctx, token, in.Workspace)
	if err != nil {
		return nil, err
	}
	gate, err := billing.GateOf(ctx, &workspace)
	if err != nil {
		return nil, err
	}
	if !gate.Has(models.Marketing) {
		return nil, refusal("Automations need the Marketing add-on.")
	}
	automation := models.Automation{
		WorkspaceID: workspace.ID, Name: strings.TrimSpace(in.Name), Kind: models.AutomationKind(in.Kind), FromAddress: strings.ToLower(in.From), CreatedBy: &token.UserID,
	}
	if automation.Name == "" || len(automation.Name) > 120 {
		return nil, refusal("Give it a name of up to 120 characters.")
	}
	if automation.Kind != models.MarketingAutomation && automation.Kind != models.AccountAutomation {
		return nil, refusal(`kind is "marketing" or "account".`)
	}
	if automation.Kind == models.MarketingAutomation && in.List != "" {
		list, err := model.Related[models.ContactList](&workspace, "contact_lists").WhereRaw("lower(name) = lower(?)", in.List).First(ctx)
		if db.IsNotFound(err) {
			return nil, refusal("There's no list called " + in.List + ".")
		} else if err != nil {
			return nil, err
		}
		automation.ListID = &list.ID
	}
	steps, _ := in.Flow["steps"].([]any)
	if err := pinTemplates(ctx, &workspace, steps); err != nil {
		return nil, err
	}
	encoded, err := json.Marshal(in.Flow)
	if err != nil {
		return nil, err
	}
	var flow models.Flow
	if err := json.Unmarshal(encoded, &flow); err != nil {
		return nil, refusal("The flow doesn't fit: " + err.Error())
	}
	if flow.Steps == nil {
		flow.Steps = []models.Step{}
	}
	if flow.TimeZone == "" {
		flow.TimeZone = "UTC"
	}
	if flow.Entry.Rule == "" {
		flow.Entry.Rule = models.EnterOnce
	}
	automation.Draft = db.NewJSON(flow)
	if err := model.Create(ctx, &automation); err != nil {
		return nil, err
	}
	fix, err := automations.Check(ctx, &workspace, &automation)
	if err != nil {
		return nil, err
	}
	url, err := urls.Route(ctx, "automations.show", "workspace", workspace.Slug, "automation", automation.ID.String())
	if err != nil {
		return nil, err
	}

	return automationResponse{URL: url, ToFix: fix}, models.RecordMcpCall(ctx, token, &workspace, "draft_automation", automation.Name)
}

// pinTemplates swaps the slug of each email for its approved version. One that isn't approved yet is left to pick later.
func pinTemplates(ctx context.Context, workspace *models.Workspace, steps []any) error {
	for _, item := range steps {
		step, ok := item.(map[string]any)
		if !ok {
			return refusal("Every step is an object with an id and a type.")
		}
		if slug, _ := step["template"].(string); slug != "" {
			template, err := find(ctx, workspace, slug)
			if err != nil {
				return err
			}
			if template.ApprovedVersionID != nil {
				step["template_version_id"] = template.ApprovedVersionID.String()
			}
		}
		for _, side := range []string{"yes", "no"} {
			inside, _ := step[side].([]any)
			if err := pinTemplates(ctx, workspace, inside); err != nil {
				return err
			}
		}
	}

	return nil
}
