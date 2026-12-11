package audience

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"
	"unicode"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/queue"
	"go.laravel.com/storage"
	"uuid"

	"app/models"
)

const (
	MaxImportRows  = 100_000
	progressEvery  = 500
	maxImportBytes = 64 << 20
)

// ImportContacts reads an uploaded CSV into a list, writing its counts to the import row as it goes so the page can
// poll them.
type ImportContacts struct {
	ImportID uuid.UUID
}

func (ImportContacts) JobName() string { return "import_contacts" }

// JobOptions gives a large file room to finish. A retry is safe because Subscribe upserts each member.
func (ImportContacts) JobOptions() queue.Options {
	return queue.Options{Queue: "imports", Tries: 3, Backoff: []time.Duration{time.Minute}, Timeout: 30 * time.Minute}
}

// Failed marks an import that ran out of tries as failed, so its page stops showing it as running.
func (j ImportContacts) Failed(ctx context.Context, _ error) error {
	imp, findErr := model.Find[models.ContactImport](ctx, j.ImportID)
	if db.IsNotFound(findErr) {
		return nil
	} else if findErr != nil {
		return findErr
	}
	if deleteErr := storage.Delete(ctx, imp.Path()); deleteErr != nil {
		return deleteErr
	}

	return model.Update(ctx, &imp, db.Values{
		"status":      models.ImportFailed,
		"error":       "The import stopped before it finished. Upload the file again to retry.",
		"finished_at": date.Now(ctx),
	})
}

// refusal is a file we won't import, explained on the import row rather than retried.
type refusal string

func (r refusal) Error() string { return string(r) }

func (j ImportContacts) Handle(ctx context.Context) error {
	imp, err := model.Find[models.ContactImport](ctx, j.ImportID)
	if db.IsNotFound(err) || imp.Status == models.ImportDone || imp.Status == models.ImportFailed {
		return nil
	} else if err != nil {
		return err
	}
	if err := model.Update(ctx, &imp, db.Values{"status": models.ImportRunning}); err != nil {
		return err
	}

	err = run(ctx, &imp)
	var refused refusal
	if err != nil && !errors.As(err, &refused) {
		return err
	}
	if err := storage.Delete(ctx, imp.Path()); err != nil {
		return err
	}

	if refused != "" {
		return model.Update(ctx, &imp, db.Values{"status": models.ImportFailed, "error": string(refused), "finished_at": date.Now(ctx)})
	}

	return model.Update(ctx, &imp, db.Values{"status": models.ImportDone, "finished_at": date.Now(ctx)})
}

func run(ctx context.Context, imp *models.ContactImport) error {
	list, err := model.Find[models.ContactList](ctx, imp.ListID)
	if err != nil {
		return err
	}
	content, err := storage.GetWithLimit(ctx, imp.Path(), maxImportBytes)
	if err != nil {
		return err
	}
	header, rows, err := parseImportFile(content)
	if err != nil {
		return err
	}
	suppressed, err := model.Query[models.Suppression]().WhereEq("workspace_id", list.WorkspaceID).Pluck[string](ctx, "email")
	if err != nil {
		return err
	}
	members, err := memberStatuses(ctx, &list)
	if err != nil {
		return err
	}

	emailAt := slices.Index(header, "email")
	tally := importTally{seen: map[string]bool{}, suppressed: setOf(suppressed), members: members}
	consent := Consent{Kind: models.ConsentImportAttested, Attested: imp.Attested}
	for done, row := range rows {
		email := strings.ToLower(cell(row, emailAt))
		if tally.admit(email) {
			if _, _, err := Subscribe(ctx, &list, memberFrom(header, row, email), consent); err != nil {
				return err
			}
		}
		if (done+1)%progressEvery == 0 || done+1 == len(rows) {
			if err := model.Update(ctx, imp, tally.progress(len(rows))); err != nil {
				return err
			}
		}
	}

	return nil
}

// parseImportFile reads the CSV's lower-cased header and its non-blank rows, or refuses a file we can't import.
func parseImportFile(content []byte) ([]string, [][]string, error) {
	reader := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(content, []byte("\uFEFF"))))
	reader.FieldsPerRecord = -1
	reader.LazyQuotes = true
	records, err := reader.ReadAll()
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, nil, refusal("The file isn't a readable CSV: " + err.Error())
	}
	if len(records) == 0 {
		return nil, nil, refusal("The file needs an email column.")
	}

	header := make([]string, len(records[0]))
	for i, column := range records[0] {
		header[i] = strings.ToLower(strings.TrimSpace(column))
	}
	if !slices.Contains(header, "email") {
		return nil, nil, refusal("The file needs an email column.")
	}
	rows := slices.DeleteFunc(records[1:], func(row []string) bool {
		return !slices.ContainsFunc(row, func(cell string) bool { return strings.TrimSpace(cell) != "" })
	})
	if len(rows) > MaxImportRows {
		return nil, nil, refusal(fmt.Sprintf("The file has %d rows; an import takes up to %d.", len(rows), MaxImportRows))
	}

	return header, rows, nil
}

// importTally decides which rows of an import to subscribe and counts what happened to the rest.
type importTally struct {
	seen       map[string]bool
	suppressed map[string]bool
	members    map[string]models.MemberStatus

	imported, updated, invalid, duplicates, skipped int
}

// admit reports whether the address should be subscribed, and counts it either way.
func (t *importTally) admit(email string) bool {
	switch {
	case !plausibleEmail(email):
		t.invalid++
		return false
	case t.seen[email]:
		t.duplicates++
		return false
	}
	t.seen[email] = true
	status, member := t.members[email]
	switch {
	case t.suppressed[email] || status == models.MemberUnsubscribed:
		t.skipped++
		return false
	case member:
		t.updated++
	default:
		t.imported++
	}

	return true
}

func (t *importTally) progress(total int) db.Values {
	return db.Values{
		"total": total, "imported": t.imported, "updated": t.updated,
		"invalid": t.invalid, "duplicates": t.duplicates, "suppressed": t.skipped,
	}
}

func setOf(values []string) map[string]bool {
	set := make(map[string]bool, len(values))
	for _, value := range values {
		set[value] = true
	}

	return set
}

func cell(row []string, at int) string {
	if at >= 0 && at < len(row) {
		return strings.TrimSpace(row[at])
	}

	return ""
}

// memberStatuses keeps anyone who left the list off it: an old spreadsheet is no reason to write to them again.
func memberStatuses(ctx context.Context, list *models.ContactList) (map[string]models.MemberStatus, error) {
	type member struct {
		Email  string
		Status models.MemberStatus
	}
	rows, err := db.Select[member](ctx,
		`select contacts.email, list_members.status from list_members
		 join contacts on contacts.id = list_members.contact_id
		 where list_members.list_id = ?`, list.ID)
	if err != nil {
		return nil, err
	}

	statuses := make(map[string]models.MemberStatus, len(rows))
	for _, row := range rows {
		statuses[row.Email] = row.Status
	}

	return statuses, nil
}

// memberFrom lets name win over first_name/last_name; every other column becomes an attribute.
func memberFrom(header, row []string, email string) NewMember {
	value := func(column string) string {
		return cell(row, slices.Index(header, column))
	}
	name := value("name")
	if name == "" {
		name = strings.TrimSpace(value("first_name") + " " + value("last_name"))
	}

	attributes := map[string]any{}
	for i, column := range header {
		switch column {
		case "", "email", "name", "first_name", "last_name":
			continue
		}
		if v := cell(row, i); v != "" {
			attributes[column] = v
		}
	}

	return NewMember{Email: email, Name: name, Attributes: attributes}
}

func plausibleEmail(email string) bool {
	at := strings.LastIndexByte(email, '@')
	if at < 0 {
		return false
	}
	local, domain := email[:at], email[at+1:]

	return len(email) <= 254 &&
		len(local) >= 1 && len(local) <= 64 &&
		!strings.Contains(local, "@") &&
		strings.Contains(domain, ".") &&
		!strings.HasPrefix(domain, ".") &&
		!strings.HasSuffix(domain, ".") &&
		!strings.Contains(domain, "..") &&
		!strings.ContainsFunc(email, func(c rune) bool {
			return unicode.IsSpace(c) || unicode.IsControl(c) || strings.ContainsRune(",;<>()", c)
		})
}
