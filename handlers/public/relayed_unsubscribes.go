package public

import (
	"net/http"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"
	"uuid"

	"app/models"
)

// RelayedUnsubscribes is for bulk email another app sends without an unsubscribe page of its own.
type RelayedUnsubscribes struct{}

type relayedLink struct {
	Domain    string     `json:"domain"`
	Email     string     `json:"email"`
	Recipient *uuid.UUID `json:"recipient"`
}

func (RelayedUnsubscribes) Show(r *web.Request) *web.Response {
	workspace, link, err := fromRelayedLink(r)
	if err != nil {
		return web.Fail(err)
	}
	left, err := model.Query[models.RelayOptOut]().WhereEq("workspace_id", workspace).WhereEq("email", link.Email).Exists(r)
	if err != nil {
		return web.Fail(err)
	}
	status := models.MemberSubscribed
	if left {
		status = models.MemberUnsubscribed
	}

	return inertia.Render("public/Unsubscribe", inertia.Props{
		"list": link.Domain + " emails", "email": link.Email, "status": status, "preferences_url": nil,
	})
}

func (RelayedUnsubscribes) Store(r *web.Request) *web.Response {
	workspace, link, err := fromRelayedLink(r)
	if err != nil {
		return web.Fail(err)
	}
	if link.Recipient != nil {
		known, err := model.Query[models.CampaignRecipient]().WhereEq("id", *link.Recipient).Exists(r)
		if err != nil {
			return web.Fail(err)
		}
		if !known {
			link.Recipient = nil
		}
	}
	_, err = db.Table("relay_opt_outs").InsertOrIgnore(r, db.Values{
		"id": uuid.NewV7(), "workspace_id": workspace, "email": link.Email, "campaign_recipient_id": link.Recipient, "created_at": date.Now(r),
	})
	if err != nil {
		return web.Fail(err)
	}

	return web.Text("")
}

func fromRelayedLink(r *web.Request) (uuid.UUID, relayedLink, error) {
	link, err := r.Query[relayedLink]()
	if err != nil {
		return uuid.UUID{}, link, err
	}
	workspace, err := uuid.Parse(r.PathValue("workspace"))
	if err != nil {
		return workspace, link, &web.Error{Status: http.StatusNotFound}
	}

	return workspace, link, nil
}
