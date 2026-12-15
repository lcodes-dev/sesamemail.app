package audience

import (
	"context"
	"strings"
	"time"

	"go.laravel.com/cache"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"uuid"

	"app/models"
	"app/services"
)

// PlatformWorkspace is the workspace Sesame runs its own audience from: the oldest one a platform owner belongs to. It
// is nil when no platform owner is in a workspace.
func PlatformWorkspace(ctx context.Context) (*models.Workspace, error) {
	workspace, err := model.Query[models.Workspace]().
		WhereRaw(`exists (select 1 from memberships join users on users.id = memberships.user_id
			where memberships.workspace_id = workspaces.id and memberships.status = ? and users.platform_role = ?)`,
			models.MembershipActive, models.PlatformOwner).
		OrderBy("created_at").
		OrderBy("id").
		First(ctx)
	if db.IsNotFound(err) {
		return nil, nil
	}

	return &workspace, err
}

// Newsletter is the platform's own list that the public site's form and users' product-news consent feed, named by
// SESAME_NEWSLETTER_LIST. It is made, with double opt-in, the first time it's needed, and is nil when there is no
// platform workspace to hold it.
func Newsletter(ctx context.Context) (*models.ContactList, error) {
	workspace, err := PlatformWorkspace(ctx)
	if err != nil || workspace == nil {
		return nil, err
	}
	sesame := services.From(ctx).Sesame
	list, err := findNewsletterList(ctx, workspace.ID, sesame.NewsletterList)
	if err == nil {
		if list.FromAddress == nil {
			if err := model.Update(ctx, &list, db.Values{"from_address": sesame.NewsletterFrom}); err != nil {
				return nil, err
			}
		}
		return &list, nil
	}
	if !db.IsNotFound(err) {
		return nil, err
	}

	var resolved models.ContactList
	err = cache.Lock("newsletter-list:"+workspace.ID.String(), 10*time.Second).
		BlockRun(ctx, 5*time.Second, func(ctx context.Context) error {
			list, err := findNewsletterList(ctx, workspace.ID, sesame.NewsletterList)
			if err == nil {
				if list.FromAddress == nil {
					if err := model.Update(ctx, &list, db.Values{"from_address": sesame.NewsletterFrom}); err != nil {
						return err
					}
				}
				resolved = list
				return nil
			}
			if !db.IsNotFound(err) {
				return err
			}
			resolved = models.ContactList{
				WorkspaceID: workspace.ID,
				Name:        sesame.NewsletterList,
				DoubleOptIn: true,
				FromAddress: &sesame.NewsletterFrom,
			}
			return model.Create(ctx, &resolved)
		})
	if err != nil {
		return nil, err
	}

	return &resolved, nil
}

func findNewsletterList(ctx context.Context, workspaceID uuid.UUID, name string) (models.ContactList, error) {
	return model.Query[models.ContactList]().
		WhereEq("workspace_id", workspaceID).
		WhereEq("name", name).
		OrderBy("created_at").
		OrderBy("id").
		First(ctx)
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
