package automations

import "app/models"

// Recipe is what a new automation can start from.
type Recipe struct {
	Key         string                `json:"key"`
	Name        string                `json:"name"`
	Description string                `json:"description"`
	Kind        models.AutomationKind `json:"kind"`
	// Event is what the customer's app reports to start it, for a recipe that needs one.
	Event string      `json:"event"`
	Flow  models.Flow `json:"-"`
}

var Recipes = []Recipe{
	{
		Key: "welcome", Name: "Welcome new subscribers", Kind: models.MarketingAutomation,
		Description: "Send a welcome email when someone joins a list.",
		Flow: models.Flow{Trigger: models.Trigger{Type: models.OnJoined}, Steps: []models.Step{
			{ID: "s1", Type: models.SendStep, Name: "Welcome email"},
			{ID: "s2", Type: models.WaitStep, Amount: 3, Unit: models.Days, At: "09:00"},
			{ID: "s3", Type: models.SendStep, Name: "Getting started"},
		}},
	},
	{
		Key: "trial", Name: "Remind people before their trial ends", Kind: models.AccountAutomation, Event: "trial_ending",
		Description: "Your app tells us when a trial is about to end.",
		Flow: models.Flow{Trigger: models.Trigger{Type: models.OnEvent, Event: "trial_ending"}, LeaveOn: "subscription_started", Steps: []models.Step{
			{ID: "s1", Type: models.SendStep, Name: "Your trial ends soon"},
			{ID: "s2", Type: models.WaitStep, Amount: 2, Unit: models.Days},
			{ID: "s3", Type: models.SendStep, Name: "Last reminder"},
		}},
	},
	{
		Key: "win_back", Name: "Win back people who cancelled", Kind: models.MarketingAutomation, Event: "subscription_cancelled",
		Description: "Check in a few weeks after someone leaves.",
		Flow: models.Flow{Trigger: models.Trigger{Type: models.OnEvent, Event: "subscription_cancelled"}, LeaveOn: "subscription_started", Steps: []models.Step{
			{ID: "s1", Type: models.WaitStep, Amount: 30, Unit: models.Days, At: "09:00", Weekdays: true},
			{ID: "s2", Type: models.SendStep, Name: "What’s new since you left"},
		}},
	},
	{Key: "blank", Name: "Something else", Kind: models.MarketingAutomation, Description: "Start from an empty automation.",
		Flow: models.Flow{Trigger: models.Trigger{Type: models.OnJoined}, Steps: []models.Step{}}},
}
