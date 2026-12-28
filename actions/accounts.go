package actions

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/storage"
	"uuid"

	"app/models"
)

// AccountDeletion is everything that erasing one user's account removes, worked out before anything is removed so
// it can be shown first.
type AccountDeletion struct {
	User models.User
	// Workspaces are those the user is the only owner of: they go, with all their data, even if others are members.
	Workspaces []DeletedWorkspace
	// LeftWorkspaces have another owner, so they stay and only lose the user.
	LeftWorkspaces []models.Workspace
	// Files are the stored files of the deleted workspaces: template images, contact imports and the files of replies.
	Files []StoredFile
	// Blockers say why the account can't be deleted yet.
	Blockers []string
}

// DeletedWorkspace is a workspace that goes with the account, with what it holds.
type DeletedWorkspace struct {
	models.Workspace
	OtherMembers int
	Contacts     int
	Campaigns    int
	Messages     int
}

// StoredFile is a file on one of the app's disks; an empty Disk is the default one.
type StoredFile struct {
	Disk string
	Path string
}

// PlanAccountDeletion works out what deleting the user's account removes, without removing anything.
func PlanAccountDeletion(ctx context.Context, user models.User) (AccountDeletion, error) {
	plan := AccountDeletion{User: user}
	if user.PlatformRole != nil && *user.PlatformRole == models.PlatformOwner {
		plan.Blockers = append(plan.Blockers, "The user owns the platform. Give another user the platform owner role first.")
	}

	memberships, err := model.Query[models.Membership]().
		WhereEq("user_id", user.ID).
		With("workspace").
		Get(ctx)
	if err != nil {
		return plan, err
	}

	for _, membership := range memberships {
		workspace := *membership.Workspace
		owned, err := isOnlyOwner(ctx, membership)
		if err != nil {
			return plan, err
		}
		if !owned {
			plan.LeftWorkspaces = append(plan.LeftWorkspaces, workspace)
			continue
		}

		deleted, err := describeWorkspace(ctx, workspace, user)
		if err != nil {
			return plan, err
		}
		plan.Workspaces = append(plan.Workspaces, deleted)

		blocker, err := liveSubscription(ctx, workspace)
		if err != nil {
			return plan, err
		}
		if blocker != "" {
			plan.Blockers = append(plan.Blockers, blocker)
		}
	}

	plan.Files, err = storedFiles(ctx, plan.WorkspaceIDs())

	return plan, err
}

// WorkspaceIDs are the IDs of the workspaces that go with the account.
func (d *AccountDeletion) WorkspaceIDs() []uuid.UUID {
	ids := make([]uuid.UUID, len(d.Workspaces))
	for i, workspace := range d.Workspaces {
		ids[i] = workspace.ID
	}

	return ids
}

// Delete deletes the account as planned. The database goes in one transaction; the files go after it commits, so
// a failed deletion never leaves rows pointing at missing files. A file that can't be deleted is logged and returned.
func (d *AccountDeletion) Delete(ctx context.Context) (failed []StoredFile, err error) {
	if len(d.Blockers) > 0 {
		return nil, fmt.Errorf("account can't be deleted: %s", strings.Join(d.Blockers, " "))
	}

	err = db.Transaction(ctx, func(ctx context.Context) error {
		return d.deleteRows(ctx)
	})
	if err != nil {
		return nil, err
	}

	byDisk := map[string][]string{}
	for _, file := range d.Files {
		byDisk[file.Disk] = append(byDisk[file.Disk], file.Path)
	}
	for name, paths := range byDisk {
		disk := storage.From(ctx)
		if name != "" {
			disk = storage.Use(name)
		}
		err := disk.DeleteMany(ctx, paths)
		if err == nil {
			continue
		}
		if partly, ok := errors.AsType[*storage.DeleteError](err); ok {
			for _, failure := range partly.Failures {
				slog.WarnContext(ctx, "couldn't delete a deleted account's file", "disk", name, "path", failure.Path, "error", failure.Err)
				failed = append(failed, StoredFile{Disk: name, Path: failure.Path})
			}
			continue
		}
		for _, path := range paths {
			slog.WarnContext(ctx, "couldn't delete a deleted account's file", "disk", name, "path", path, "error", err)
			failed = append(failed, StoredFile{Disk: name, Path: path})
		}
	}

	return failed, nil
}

func (d *AccountDeletion) deleteRows(ctx context.Context) error {
	workspaceIDs := d.WorkspaceIDs()

	if len(workspaceIDs) > 0 {
		for _, subjects := range []string{"aws_connections", "connection_regions", "identities"} {
			ids := db.Table(subjects).Select("id").WhereIn("workspace_id", workspaceIDs)
			if _, err := db.Table("provision_steps").WhereIn("subject_id", ids).Delete(ctx); err != nil {
				return err
			}
		}
		if _, err := db.Table("audit_logs").WhereIn("workspace_id", workspaceIDs).Delete(ctx); err != nil {
			return err
		}
		if _, err := db.Table("workspaces").WhereIn("id", workspaceIDs).Delete(ctx); err != nil {
			return err
		}
	}

	if _, err := db.Table("audit_logs").WhereEq("actor_id", d.User.ID).WhereNull("workspace_id").Delete(ctx); err != nil {
		return err
	}
	if _, err := db.Table("audit_logs").WhereEq("actor_id", d.User.ID).Update(ctx, db.Values{"actor_id": nil}); err != nil {
		return err
	}
	if _, err := db.Table("sessions").WhereEq("user_id", d.User.ID).Delete(ctx); err != nil {
		return err
	}
	if err := forgetNewsletterContact(ctx, d.User.Email); err != nil {
		return err
	}

	_, err := db.Table("users").WhereEq("id", d.User.ID).Delete(ctx)

	return err
}

func isOnlyOwner(ctx context.Context, membership models.Membership) (bool, error) {
	if membership.Role != models.Owner || membership.Status != models.MembershipActive {
		return false, nil
	}

	others, err := model.Query[models.Membership]().
		WhereEq("workspace_id", membership.WorkspaceID).
		WhereNe("user_id", membership.UserID).
		WhereEq("role", models.Owner).
		WhereEq("status", models.MembershipActive).
		Count(ctx)

	return others == 0, err
}

func describeWorkspace(ctx context.Context, workspace models.Workspace, user models.User) (DeletedWorkspace, error) {
	deleted := DeletedWorkspace{Workspace: workspace}
	counts := []struct {
		into  *int
		query *db.Query
	}{
		{&deleted.OtherMembers, db.Table("memberships").WhereEq("workspace_id", workspace.ID).WhereNe("user_id", user.ID)},
		{&deleted.Contacts, db.Table("contacts").WhereEq("workspace_id", workspace.ID)},
		{&deleted.Campaigns, db.Table("campaigns").WhereEq("workspace_id", workspace.ID)},
		{&deleted.Messages, db.Table("messages").WhereEq("workspace_id", workspace.ID)},
	}
	for _, count := range counts {
		n, err := count.query.Count(ctx)
		if err != nil {
			return deleted, err
		}
		*count.into = n
	}

	return deleted, nil
}

func liveSubscription(ctx context.Context, workspace models.Workspace) (string, error) {
	subscription, err := models.SubscriptionOf(ctx, workspace.ID)
	if err != nil || subscription == nil || subscription.CreemSubscriptionID == nil {
		return "", err
	}

	switch subscription.Status {
	case models.SubscriptionCanceled, models.SubscriptionExpired:
		return "", nil
	}

	return fmt.Sprintf("Workspace %q has a %s Creem subscription (%s). Cancel it in Creem first, or the customer keeps being charged.",
		workspace.Name, subscription.Status, *subscription.CreemSubscriptionID), nil
}

func storedFiles(ctx context.Context, workspaceIDs []uuid.UUID) ([]StoredFile, error) {
	if len(workspaceIDs) == 0 {
		return nil, nil
	}

	var files []StoredFile
	assets, err := db.Table("template_assets").WhereIn("workspace_id", workspaceIDs).Pluck[string](ctx, "path")
	if err != nil {
		return nil, err
	}
	for _, path := range assets {
		files = append(files, StoredFile{Disk: models.TemplateAssetDisk, Path: path})
	}

	imports, err := model.Query[models.ContactImport]().WhereIn("workspace_id", workspaceIDs).Get(ctx)
	if err != nil {
		return nil, err
	}
	for _, imp := range imports {
		files = append(files, StoredFile{Path: imp.Path()})
	}

	for _, id := range workspaceIDs {
		for path, err := range storage.AllFiles(ctx, attachmentsFolder(id)) {
			if err != nil {
				return nil, err
			}
			files = append(files, StoredFile{Path: path})
		}
	}

	return files, nil
}

// forgetNewsletterContact removes the user from the platform's own audience, where their product-news consent put
// them. A suppression stays, so an address that bounced or complained is still never mailed.
func forgetNewsletterContact(ctx context.Context, email string) error {
	platform, err := models.PlatformWorkspace(ctx)
	if err != nil || platform == nil {
		return err
	}

	_, err = db.Table("contacts").
		WhereEq("workspace_id", platform.ID).
		WhereEq("email", strings.ToLower(email)).
		Delete(ctx)

	return err
}
