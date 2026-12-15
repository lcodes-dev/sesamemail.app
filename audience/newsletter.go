package audience

import (
	"context"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"uuid"

	"app/models"
	"app/services"
)

// Newsletter is the platform's own list that the public site's form and users' product-news consent feed. It is nil
// when SESAME_NEWSLETTER_LIST names no list.
func Newsletter(ctx context.Context) (*models.ContactList, error) {
	id, err := uuid.Parse(services.From(ctx).Sesame.NewsletterList)
	if err != nil {
		return nil, nil
	}
	list, err := model.Find[models.ContactList](ctx, id)
	if db.IsNotFound(err) {
		return nil, nil
	}

	return &list, err
}

// FollowConsent keeps the user on the newsletter list in step with their product-news consent. A user who agreed
// joins once their email is confirmed, since the confirmation proves the address is theirs.
func FollowConsent(ctx context.Context, user *models.User, consent Consent) error {
	list, err := Newsletter(ctx)
	if err != nil || list == nil {
		return err
	}

	if user.MarketingConsentAt != nil {
		if user.EmailVerifiedAt == nil {
			return nil
		}
		consent.Attested = true
		_, _, err := Subscribe(ctx, list, NewMember{Email: user.Email, Name: user.Name}, consent)

		return err
	}

	contact, err := model.Query[models.Contact]().
		WhereEq("workspace_id", list.WorkspaceID).
		WhereEq("email", strings.ToLower(user.Email)).
		First(ctx)
	if db.IsNotFound(err) {
		return nil
	} else if err != nil {
		return err
	}

	return Unsubscribe(ctx, list, &contact, consent)
}
