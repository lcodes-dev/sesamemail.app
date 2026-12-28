package segments

import (
	"context"

	"go.laravel.com/db"
	"uuid"

	"app/models"
)

// Options are what the filter editor offers to compare with.
type Options struct {
	Attributes []string          `json:"attributes"`
	Events     []string          `json:"events"`
	Campaigns  []Named           `json:"campaigns"`
	Lists      []Named           `json:"lists"`
	Providers  []models.Provider `json:"providers"`
}

type Named struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}

const recentCampaigns = 50

func OptionsOf(ctx context.Context, workspaceID uuid.UUID) (Options, error) {
	options := Options{Providers: models.Providers}
	keys, err := db.Select[struct{ Key string }](ctx,
		"select distinct jsonb_object_keys(attributes) as key from contacts where workspace_id = ? order by key", workspaceID)
	if err != nil {
		return options, err
	}
	options.Attributes = make([]string, len(keys))
	for i, row := range keys {
		options.Attributes[i] = row.Key
	}
	options.Events, err = db.Select[string](ctx,
		"select distinct name from contact_events where workspace_id = ? order by name limit 100", workspaceID)
	if err != nil {
		return options, err
	}
	options.Campaigns, err = db.Table("campaigns").Select("id", "name").WhereEq("workspace_id", workspaceID).
		WhereNotNull("started_at").OrderByDesc("started_at").Limit(recentCampaigns).Get[Named](ctx)
	if err != nil {
		return options, err
	}
	options.Lists, err = db.Table("contact_lists").Select("id", "name").WhereEq("workspace_id", workspaceID).OrderBy("name").Get[Named](ctx)

	return options, err
}
