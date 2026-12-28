package automations

import "app/models"

// Recipe is what a new automation can start from.
type Recipe struct {
	Key         string                `json:"key"`
	Name        string                `json:"name"`
	Description string                `json:"description"`
	Kind        models.AutomationKind `json:"kind"`
	Flow        models.Flow           `json:"-"`
}

var Recipes = []Recipe{
	{
		Key: "welcome", Name: "Welcome", Kind: models.MarketingAutomation,
		Description: "Greets people who join a list, then follows up.",
		Flow: models.Flow{Trigger: models.Trigger{Type: models.OnJoined}, Steps: []models.Step{
			{ID: "s1", Type: models.SendStep, Name: "Welcome email"},
			{ID: "s2", Type: models.WaitStep, Amount: 3, Unit: models.Days, At: "09:00"},
			{ID: "s3", Type: models.SendStep, Name: "Getting started"},
		}},
	},
	{
		Key: "trial", Name: "Trial ending", Kind: models.AccountAutomation,
		Description: "Reminds people before their trial ends, until they buy.",
		Flow: models.Flow{Trigger: models.Trigger{Type: models.OnEvent, Event: "trial_ending"}, LeaveOn: "subscription_started", Steps: []models.Step{
			{ID: "s1", Type: models.SendStep, Name: "Your trial ends soon"},
			{ID: "s2", Type: models.WaitStep, Amount: 2, Unit: models.Days},
			{ID: "s3", Type: models.SendStep, Name: "Last reminder"},
		}},
	},
	{
		Key: "win_back", Name: "Win back", Kind: models.MarketingAutomation,
		Description: "Writes to people a while after they cancel.",
		Flow: models.Flow{Trigger: models.Trigger{Type: models.OnEvent, Event: "subscription_cancelled"}, LeaveOn: "subscription_started", Steps: []models.Step{
			{ID: "s1", Type: models.WaitStep, Amount: 30, Unit: models.Days, At: "09:00", Weekdays: true},
			{ID: "s2", Type: models.SendStep, Name: "What’s new since you left"},
		}},
	},
	{Key: "blank", Name: "Blank", Kind: models.MarketingAutomation, Description: "Start with nothing.",
		Flow: models.Flow{Trigger: models.Trigger{Type: models.OnJoined}, Steps: []models.Step{}}},
}
