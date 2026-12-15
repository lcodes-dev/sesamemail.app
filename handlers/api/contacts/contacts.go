package contacts

import (
	"context"
	"net/http"
	"net/mail"
	"strings"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"
	"uuid"

	"app/actions"
	"app/audience"
	"app/handlers/api/lists"
	"app/models"
)

type SaveContact struct {
	Name       string                         `json:"name"`
	Attributes map[string]any                 `json:"attributes"`
	Lists      map[string]models.MemberStatus `json:"lists"`
	Consent    ConsentProof                   `json:"consent"`
}

// ConsentProof is what the customer's site knows about how the contact agreed. Attested vouches that they did.
type ConsentProof struct {
	Attested  bool    `json:"attested"`
	IP        *string `json:"ip"`
	UserAgent *string `json:"user_agent"`
	Source    *string `json:"source"`
}

func (f *SaveContact) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Max(255)),
		rule.Field(&f.Lists, rule.Max(100)),
		rule.Field(&f.Consent.IP, rule.Max(64)),
		rule.Field(&f.Consent.UserAgent, rule.Max(1000)),
		rule.Field(&f.Consent.Source, rule.Max(255)),
	)
}

type ContactFilters struct {
	ListID string              `json:"list_id"`
	Status models.MemberStatus `json:"status"`
}

func (f *ContactFilters) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.ListID, rule.UUID),
		rule.Field(&f.Status, rule.When(f.ListID == "", rule.Prohibited), rule.In(models.MemberPending, models.MemberSubscribed, models.MemberUnsubscribed)),
	)
}

// Contact is a contact as the API shows it, with every list they are on.
type Contact struct {
	ID         uuid.UUID            `json:"id"`
	Email      string               `json:"email"`
	Name       *string              `json:"name"`
	Attributes map[string]any       `json:"attributes"`
	Status     models.ContactStatus `json:"status"`
	Lists      []Membership         `json:"lists"`
	CreatedAt  time.Time            `json:"created_at"`
	UpdatedAt  time.Time            `json:"updated_at"`
}

type Membership struct {
	ID             uuid.UUID           `json:"id"`
	Name           string              `json:"name"`
	Status         models.MemberStatus `json:"status"`
	SubscribedAt   *time.Time          `json:"subscribed_at"`
	UnsubscribedAt *time.Time          `json:"unsubscribed_at"`
}

func Index(r *web.Request) *web.Response {
	key := r.User[models.ApiKey]()
	filters, err := r.Query[ContactFilters]()
	if err != nil {
		return web.Fail(err)
	}

	query := model.Query[models.Contact]().With("lists").WhereEq("workspace_id", key.WorkspaceID)
	if filters.ListID != "" {
		members := db.Table("list_members").Select("contact_id").WhereEq("list_id", filters.ListID)
		if filters.Status != "" {
			members = members.WhereEq("status", filters.Status)
		}
		query = query.WhereIn("id", members)
	}
	page, err := query.OrderBy("email").CursorPaginate(r, r.Page(100))
	if err != nil {
		return web.Fail(err)
	}

	shown := make([]Contact, len(page.Items()))
	for i, contact := range page.Items() {
		shown[i] = present(contact)
	}

	return web.JSON(map[string]any{"data": shown, "next_cursor": page.NextCursor()})
}

func Show(r *web.Request) *web.Response {
	contact, err := find(r)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(present(contact))
}

// Update creates or updates the contact the path names, and sets their place on each list the request names. Lists
// it leaves out stay as they are, so the same request may be sent again.
func Update(r *web.Request) *web.Response {
	key := r.User[models.ApiKey]()
	email := strings.ToLower(r.PathValue("email"))
	if address, err := mail.ParseAddress(email); err != nil || address.Address != email || len(email) > 254 {
		return web.Fail(actions.Invalid("email", "The email in the path isn't a valid address."))
	}
	form, err := r.Validate[SaveContact]()
	if err != nil {
		return web.Fail(err)
	}
	workspace, err := model.Find[models.Workspace](r, key.WorkspaceID)
	if err != nil {
		return web.Fail(err)
	}
	changes, err := listChanges(r, &workspace, form.Lists)
	if err != nil {
		return web.Fail(err)
	}

	member := audience.NewMember{Email: email, Name: form.Name, Attributes: form.Attributes}
	contact, created, err := audience.Upsert(r, workspace.ID, member)
	if err != nil {
		return web.Fail(err)
	}
	if err := apply(r, &contact, changes, form.Consent); err != nil {
		return web.Fail(err)
	}

	contact, err = model.Query[models.Contact]().With("lists").WhereEq("id", contact.ID).First(r)
	if err != nil {
		return web.Fail(err)
	}
	if created {
		return web.Created(present(contact))
	}

	return web.JSON(present(contact))
}

// Destroy erases the contact, their place on every list and their consent records. Suppressions stay, so an erased
// address that bounced or complained is still never mailed. Erasing someone who isn't there succeeds too.
func Destroy(r *web.Request) *web.Response {
	contact, err := find(r)
	if db.IsNotFound(err) {
		return web.NoContent()
	} else if err != nil {
		return web.Fail(err)
	}

	if err := model.Delete(r, &contact); err != nil {
		return web.Fail(err)
	}

	return web.NoContent()
}

type listChange struct {
	list   models.ContactList
	status models.MemberStatus
}

func listChanges(ctx context.Context, workspace *models.Workspace, wanted map[string]models.MemberStatus) ([]listChange, error) {
	changes := make([]listChange, 0, len(wanted))
	for id, status := range wanted {
		field := "lists." + id
		if status != models.MemberSubscribed && status != models.MemberUnsubscribed {
			return nil, actions.Invalid(field, "Set each list to subscribed or unsubscribed.")
		}
		list, err := lists.Find(ctx, workspace, id)
		if db.IsNotFound(err) {
			return nil, actions.Invalid(field, "There's no list "+id+" in this workspace.")
		} else if err != nil {
			return nil, err
		}
		changes = append(changes, listChange{list: list, status: status})
	}

	return changes, nil
}

// apply checks every change before making any, so a refused request changes nothing on the lists.
func apply(ctx context.Context, contact *models.Contact, changes []listChange, proof ConsentProof) error {
	for _, change := range changes {
		current, err := audience.MemberStatusOf(ctx, &change.list, contact.ID)
		if err != nil {
			return err
		}
		if change.status == models.MemberSubscribed && current == models.MemberUnsubscribed && !proof.Attested {
			return &actions.SendError{
				Status:  http.StatusConflict,
				Code:    "unsubscribed",
				Message: contact.Email + " unsubscribed from " + change.list.Name + ". Send consent.attested: true once they have opted in again.",
				Details: map[string]any{"list_id": change.list.ID},
			}
		}
	}

	for _, change := range changes {
		var err error
		if change.status == models.MemberSubscribed {
			_, err = audience.Join(ctx, &change.list, contact, consentOf(models.ConsentAPI, proof))
		} else {
			err = audience.Unsubscribe(ctx, &change.list, contact, consentOf(models.ConsentUnsubscribed, proof))
		}
		if err != nil {
			return err
		}
	}

	return nil
}

func consentOf(kind models.ConsentKind, proof ConsentProof) audience.Consent {
	detail := map[string]any{"via": "api"}
	if proof.Source != nil {
		detail["source"] = *proof.Source
	}

	return audience.Consent{Kind: kind, Attested: proof.Attested, IP: proof.IP, UserAgent: proof.UserAgent, Detail: detail}
}

func find(r *web.Request) (models.Contact, error) {
	return model.Query[models.Contact]().
		With("lists").
		WhereEq("workspace_id", r.User[models.ApiKey]().WorkspaceID).
		WhereEq("email", strings.ToLower(r.PathValue("email"))).
		First(r)
}

func present(contact models.Contact) Contact {
	memberships := make([]Membership, len(contact.Lists))
	for i, list := range contact.Lists {
		memberships[i] = Membership{
			ID:             list.ID,
			Name:           list.Name,
			Status:         list.Join.Status,
			SubscribedAt:   list.Join.SubscribedAt,
			UnsubscribedAt: list.Join.UnsubscribedAt,
		}
	}
	attributes := contact.Attributes.V
	if attributes == nil {
		attributes = map[string]any{}
	}

	return Contact{
		ID:         contact.ID,
		Email:      contact.Email,
		Name:       contact.Name,
		Attributes: attributes,
		Status:     contact.Status,
		Lists:      memberships,
		CreatedAt:  contact.CreatedAt,
		UpdatedAt:  contact.UpdatedAt,
	}
}
