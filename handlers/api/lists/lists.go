package lists

import (
	"context"
	"net/http"
	"strings"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"
	"uuid"

	"app/actions"
	"app/models"
)

type CreateList struct {
	Name        string  `json:"name"`
	Description *string `json:"description"`
	DoubleOptIn bool    `json:"double_opt_in"`
	FromAddress *string `json:"from_address" transform:"lowercase"`

	workspace *models.Workspace
}

func (f *CreateList) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
		rule.Field(&f.Description, rule.Max(1000)),
		rule.Field(&f.FromAddress,
			rule.When(f.DoubleOptIn, rule.Required.Message("Pick who sends the confirmation email.")),
			rule.Email,
			rule.Max(254),
			models.VerifiedSender(f.workspace),
		),
	)
}

type EditList struct {
	Name        validation.Sometimes[string]  `json:"name"`
	Description validation.Sometimes[*string] `json:"description"`
	DoubleOptIn validation.Sometimes[bool]    `json:"double_opt_in"`
	FromAddress validation.Sometimes[*string] `json:"from_address" transform:"lowercase"`

	workspace *models.Workspace
	list      *models.ContactList
}

func (f *EditList) Rules() validation.Rules {
	doubleOptIn := f.list != nil && f.list.DoubleOptIn
	if value, sent := f.DoubleOptIn.Get(); sent {
		doubleOptIn = value
	}

	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
		rule.Field(&f.Description, rule.Max(1000)),
		rule.Field(&f.FromAddress,
			rule.When(doubleOptIn, rule.Required.Message("Pick who sends the confirmation email.")),
			rule.Email,
			rule.Max(254),
			models.VerifiedSender(f.workspace),
		),
	)
}

// List is a contact list as the API shows it, with how many contacts are in each state on it.
type List struct {
	ID                uuid.UUID `json:"id"`
	Name              string    `json:"name"`
	Description       *string   `json:"description"`
	DoubleOptIn       bool      `json:"double_opt_in"`
	FromAddress       *string   `json:"from_address"`
	SubscribedCount   int64     `json:"subscribed_count"`
	PendingCount      int64     `json:"pending_count"`
	UnsubscribedCount int64     `json:"unsubscribed_count"`
	CreatedAt         time.Time `json:"created_at"`
	UpdatedAt         time.Time `json:"updated_at"`
}

func Index(r *web.Request) *web.Response {
	workspace, err := workspaceOf(r)
	if err != nil {
		return web.Fail(err)
	}

	lists, err := model.Related[models.ContactList](&workspace, "contact_lists").OrderBy("name").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	shown, err := present(r, workspace.ID, lists...)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(map[string]any{"data": shown})
}

func Store(r *web.Request) *web.Response {
	workspace, err := workspaceOf(r)
	if err != nil {
		return web.Fail(err)
	}
	form := CreateList{workspace: &workspace}
	if err := r.ValidateInto(&form); err != nil {
		return web.Fail(err)
	}
	if form.FromAddress != nil {
		form.FromAddress = new(strings.ToLower(*form.FromAddress))
	}

	list := models.ContactList{
		WorkspaceID: workspace.ID,
		Name:        form.Name,
		Description: form.Description,
		DoubleOptIn: form.DoubleOptIn,
		FromAddress: form.FromAddress,
	}
	if err := model.Create(r, &list); err != nil {
		return web.Fail(err)
	}

	return showList(r, workspace.ID, list).WithStatus(http.StatusCreated)
}

func Show(r *web.Request) *web.Response {
	workspace, list, err := find(r)
	if err != nil {
		return web.Fail(err)
	}

	return showList(r, workspace.ID, list)
}

func Update(r *web.Request) *web.Response {
	workspace, list, err := find(r)
	if err != nil {
		return web.Fail(err)
	}
	form := EditList{workspace: &workspace, list: &list}
	if err := r.ValidateInto(&form); err != nil {
		return web.Fail(err)
	}

	doubleOptIn, from := list.DoubleOptIn, list.FromAddress
	if value, sent := form.DoubleOptIn.Get(); sent {
		doubleOptIn = value
	}
	if value, sent := form.FromAddress.Get(); sent {
		if value != nil {
			value = new(strings.ToLower(*value))
			form.FromAddress.Value = value
		}
		from = value
	}
	if doubleOptIn && from == nil {
		return web.Fail(actions.Invalid("from_address", "Pick who sends the confirmation email."))
	}

	err = model.Update(r, &list, db.Values{
		"name":          form.Name,
		"description":   form.Description,
		"double_opt_in": form.DoubleOptIn,
		"from_address":  form.FromAddress,
	})
	if err != nil {
		return web.Fail(err)
	}

	return showList(r, workspace.ID, list)
}

func Destroy(r *web.Request) *web.Response {
	_, list, err := find(r)
	if err != nil {
		return web.Fail(err)
	}

	used, err := model.Query[models.Campaign]().WhereEq("list_id", list.ID).Exists(r)
	if err != nil {
		return web.Fail(err)
	}
	if used {
		return web.Fail(&actions.SendError{
			Status:  http.StatusConflict,
			Code:    "list_in_use",
			Message: "Campaigns were sent to this list, so it stays. Delete them in Sesame first.",
			Details: map[string]any{},
		})
	}

	if err := model.Delete(r, &list); err != nil {
		return web.Fail(err)
	}

	return web.NoContent()
}

// Find is the list the route names, when it belongs to the key's workspace.
func Find(ctx context.Context, workspace *models.Workspace, id string) (models.ContactList, error) {
	parsed, err := uuid.Parse(id)
	if err != nil {
		return models.ContactList{}, &db.NotFoundError{Table: "contact_lists"}
	}

	return model.Related[models.ContactList](workspace, "contact_lists").WhereEq("id", parsed).First(ctx)
}

func find(r *web.Request) (models.Workspace, models.ContactList, error) {
	workspace, err := workspaceOf(r)
	if err != nil {
		return workspace, models.ContactList{}, err
	}
	list, err := Find(r, &workspace, r.PathValue("list"))

	return workspace, list, err
}

func workspaceOf(r *web.Request) (models.Workspace, error) {
	return model.Find[models.Workspace](r, r.User[models.ApiKey]().WorkspaceID)
}

func showList(r *web.Request, workspaceID uuid.UUID, list models.ContactList) *web.Response {
	shown, err := present(r, workspaceID, list)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(shown[0])
}

func present(ctx context.Context, workspaceID uuid.UUID, lists ...models.ContactList) ([]List, error) {
	shown := make([]List, 0, len(lists))
	if len(lists) == 0 {
		return shown, nil
	}
	ids := make([]uuid.UUID, len(lists))
	for i, list := range lists {
		ids[i] = list.ID
	}
	counts, err := models.MemberCountsOf(ctx, workspaceID, ids...)
	if err != nil {
		return nil, err
	}
	byList := make(map[uuid.UUID]models.MemberCounts, len(counts))
	for _, count := range counts {
		byList[count.ListID] = count
	}

	for _, list := range lists {
		count := byList[list.ID]
		shown = append(shown, List{
			ID:                list.ID,
			Name:              list.Name,
			Description:       list.Description,
			DoubleOptIn:       list.DoubleOptIn,
			FromAddress:       list.FromAddress,
			SubscribedCount:   count.Subscribed,
			PendingCount:      count.Pending,
			UnsubscribedCount: count.Unsubscribed,
			CreatedAt:         list.CreatedAt,
			UpdatedAt:         list.UpdatedAt,
		})
	}

	return shown, nil
}
