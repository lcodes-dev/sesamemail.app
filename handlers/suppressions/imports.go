package suppressions

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"net/mail"
	"slices"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/queue"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"
	"uuid"

	"app/access"
	"app/actions"
	"app/models"
)

const (
	mostImported = 100_000
	perInsert    = 1000
)

type Imports struct{}

type UploadSuppressions struct {
	File *web.Upload `json:"file"`
}

func (f *UploadSuppressions) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.File, rule.Message(rule.Required, "Choose a file."), rule.Extensions("csv", "txt"), rule.Max(16384)),
	)
}

// Store takes over the addresses another email service had stopped sending to.
func (Imports) Store(r *web.Request) *web.Response {
	workspace := access.Workspace(r)
	form, err := r.Validate[UploadSuppressions]()
	if err != nil {
		return web.Fail(err)
	}
	file, err := form.File.Open()
	if err != nil {
		return web.Fail(err)
	}
	addresses, err := addressesIn(file)
	if err := errors.Join(err, file.Close()); err != nil {
		return web.Fail(err)
	}
	if len(addresses) == 0 {
		return web.Invalid("file", "This file has no email addresses.")
	}

	added, now, user := int64(0), date.Now(r), models.CurrentUser(r)
	for chunk := range slices.Chunk(addresses, perInsert) {
		rows := make([]db.Values, len(chunk))
		for i, address := range chunk {
			rows[i] = db.Values{
				"id": uuid.NewV7(), "workspace_id": workspace.ID, "email": address, "reason": models.Manual, "source": "import",
				"created_by": user.ID, "note": "From " + form.File.Name, "created_at": now,
			}
		}
		inserted, err := db.Table("suppressions").InsertOrIgnore(r, rows...)
		if err != nil {
			return web.Fail(err)
		}
		added += inserted
	}
	if added > 0 {
		if _, err := queue.Dispatch(r, actions.SyncSuppressions{WorkspaceID: workspace.ID}); err != nil {
			return web.Fail(err)
		}
	}
	inertia.Flash(r, "toast", imported(int(added), len(addresses)))

	return web.RedirectRoute("suppressions.index", "workspace", &workspace)
}

func imported(added, found int) string {
	noun := "addresses"
	if added == 1 {
		noun = "address"
	}
	if known := found - added; known > 0 {
		return fmt.Sprintf("Added %d %s. %d were there already.", added, noun, known)
	}

	return fmt.Sprintf("Added %d %s.", added, noun)
}

// addressesIn takes the first address of each row, whatever its column is called, so any service's export works.
func addressesIn(file io.Reader) ([]string, error) {
	rows := csv.NewReader(file)
	rows.FieldsPerRecord = -1
	rows.LazyQuotes = true
	seen := map[string]bool{}
	addresses := []string{}
	for {
		row, err := rows.Read()
		if err == io.EOF {
			return addresses, nil
		} else if err != nil {
			return nil, actions.Invalid("file", "Sesame couldn't read this file as CSV.")
		}
		for _, value := range row {
			address := strings.ToLower(strings.TrimSpace(strings.TrimPrefix(value, "\uFEFF")))
			parsed, err := mail.ParseAddress(address)
			if err != nil || parsed.Address != address || len(address) > 254 {
				continue
			}
			if !seen[address] {
				seen[address] = true
				addresses = append(addresses, address)
			}
			break
		}
		if len(addresses) > mostImported {
			return nil, actions.Invalid("file", fmt.Sprintf("Import up to %d addresses at a time.", mostImported))
		}
	}
}
