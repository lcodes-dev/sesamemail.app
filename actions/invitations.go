package actions

import (
	"context"
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/mail"
	"go.laravel.com/model"
	"go.laravel.com/str"
	"go.laravel.com/urls"
	"uuid"

	"app/mails"
	"app/models"
)

// Invite emails a link to join the workspace, creating an account for people who don't have one yet. It returns the
// link too, for a self-hosted install to show when its mail isn't set up yet.
func Invite(ctx context.Context, workspace *models.Workspace, email string, role models.Role, inviter *models.User) (models.Membership, string, error) {
	email = strings.ToLower(email)
	token := str.Random(40)

	var user models.User
	membership, err := db.TransactionValue(ctx, func(ctx context.Context) (models.Membership, error) {
		var err error
		if user, err = invitee(ctx, email); err != nil {
			return models.Membership{}, err
		}

		membership, err := model.Query[models.Membership]().
			WhereEq("workspace_id", workspace.ID).
			WhereEq("user_id", user.ID).
			First(ctx)
		found := err == nil
		switch {
		case db.IsNotFound(err):
			membership = models.Membership{WorkspaceID: workspace.ID, UserID: user.ID, Status: models.MembershipInvited}
		case err != nil:
			return membership, err
		case membership.Status == models.MembershipActive:
			return membership, Invalid("email", "This person is already a member of the workspace.")
		}

		membership.Role = role
		membership.InviteTokenHash = new(models.HashToken(token))
		membership.InvitedBy = &inviter.ID
		membership.InvitedAt = new(date.Now(ctx))

		if found {
			return membership, model.Save(ctx, &membership)
		}

		return membership, model.Create(ctx, &membership)
	})
	if err != nil {
		return membership, "", err
	}

	url, err := urls.Route(ctx, "invitations.show", "token", token)
	if err != nil {
		return membership, "", err
	}

	return membership, url, mail.To(user).Queue(ctx, mails.Invitation{Workspace: workspace.Name, Inviter: inviter.Name, URL: url})
}

func AcceptInvitation(ctx context.Context, membership *models.Membership) error {
	err := model.Update(ctx, membership, db.Values{"status": models.MembershipActive, "invite_token_hash": nil})
	if err != nil {
		return err
	}

	_, err = models.Audit{
		ActorType:   models.ActorUser,
		ActorID:     &membership.UserID,
		Action:      "invitation.accepted",
		WorkspaceID: &membership.WorkspaceID,
		TargetType:  "membership",
		TargetID:    membership.ID.String(),
	}.Record(ctx)

	return err
}

func invitee(ctx context.Context, email string) (models.User, error) {
	user, err := model.Query[models.User]().WhereEq("email", email).First(ctx)
	if !db.IsNotFound(err) {
		return user, err
	}

	name, _, _ := strings.Cut(email, "@")
	user = models.User{Name: name, Email: email, Password: str.Random(40)}

	return user, model.Create(ctx, &user)
}

// ChangeMemberRole updates a teammate's role while ensuring the workspace keeps at least one active owner.
func ChangeMemberRole(ctx context.Context, workspace *models.Workspace, membershipID uuid.UUID, role models.Role) error {
	return withLockedMembership(ctx, workspace, membershipID, func(ctx context.Context, current *models.Membership) error {
		if role != models.Owner {
			last, err := isLastActiveOwner(ctx, workspace, current)
			if err != nil {
				return err
			}
			if last {
				return Invalid("role", "The workspace needs at least one owner.")
			}
		}

		return model.Update(ctx, current, db.Values{"role": role})
	})
}

// RemoveMember removes a teammate from the workspace while ensuring the last active owner stays.
func RemoveMember(ctx context.Context, workspace *models.Workspace, membershipID uuid.UUID) error {
	return withLockedMembership(ctx, workspace, membershipID, func(ctx context.Context, current *models.Membership) error {
		last, err := isLastActiveOwner(ctx, workspace, current)
		if err != nil {
			return err
		}
		if last {
			return auth.Deny("The last owner can't be removed.")
		}

		return model.Delete(ctx, current)
	})
}

func withLockedMembership(ctx context.Context, workspace *models.Workspace, membershipID uuid.UUID, fn func(context.Context, *models.Membership) error) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		if _, err := model.Query[models.Workspace]().WhereEq("id", workspace.ID).LockForNoKeyUpdate().First(ctx); err != nil {
			return err
		}
		current, err := model.Find[models.Membership](ctx, membershipID)
		if err != nil {
			return err
		}

		return fn(ctx, &current)
	})
}

func isLastActiveOwner(ctx context.Context, workspace *models.Workspace, membership *models.Membership) (bool, error) {
	if membership.Role != models.Owner || membership.Status != models.MembershipActive {
		return false, nil
	}
	owners, err := model.Query[models.Membership]().
		WhereEq("workspace_id", workspace.ID).
		WhereEq("role", models.Owner).
		WhereEq("status", models.MembershipActive).
		Count(ctx)

	return owners <= 1, err
}
