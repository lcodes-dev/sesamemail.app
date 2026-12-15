package actions

import (
	"context"

	"go.laravel.com/model"

	"app/models"
)

// CheckListSender makes sure a double opt-in list names who sends its confirmation, and that any sender it names is
// verified in the workspace.
func CheckListSender(ctx context.Context, workspace *models.Workspace, doubleOptIn bool, from *string) error {
	if from == nil {
		if doubleOptIn {
			return Invalid("from_address", "Pick who sends the confirmation email.")
		}
		return nil
	}

	verified, err := model.Related[models.Identity](workspace, "identities").Scope(models.SendsAs(*from)).Exists(ctx)
	if err != nil {
		return err
	}
	if !verified {
		return Invalid("from_address", *from+" isn't a verified sender of this workspace.")
	}

	return nil
}
