package jobs

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"maps"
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

	"app/mailbox"
	"app/models"
)

const (
	MaxImportRows  = 100_000
	progressEvery  = 500
	rowsPerJob     = 2500
	maxImportBytes = 64 << 20
)

// ImportContacts reads an uploaded CSV into a list in bounded slices so each job finishes well under managed
// queue timeouts, writing its counts to the import row as it goes so the page can poll them.
type ImportContacts struct {
	ImportID uuid.UUID `json:"import_id"`
	Offset   int       `json:"offset,omitempty"`
}

func (ImportContacts) JobName() string { return "import_contacts" }

// JobOptions keeps each slice under a minute so it works on Laravel Cloud Flex managed queues (90s cap).
// A retry is safe because upsert/importChunk is idempotent.
func (ImportContacts) JobOptions() queue.Options {
	return queue.Options{Queue: "default", Tries: 3, Backoff: []time.Duration{time.Minute}, Timeout: time.Minute}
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

	nextOffset, err := run(ctx, &imp, j.Offset)
	refused, isRefusal := errors.AsType[refusal](err)
	if err != nil && !isRefusal {
		return err
	}
	if refused == "" && nextOffset > 0 {
		_, err := queue.Dispatch(ctx, ImportContacts{ImportID: j.ImportID, Offset: nextOffset})

		return err
	}
	if err := storage.Delete(ctx, imp.Path()); err != nil {
		return err
	}

	if refused != "" {
		return model.Update(ctx, &imp, db.Values{"status": models.ImportFailed, "error": string(refused), "finished_at": date.Now(ctx)})
	}

	if err := mailbox.LearnContacts(ctx); err != nil {
		return err
	}

	return model.Update(ctx, &imp, db.Values{"status": models.ImportDone, "finished_at": date.Now(ctx)})
}

type importMember struct {
	Email      string
	Name       string
	Attributes map[string]any
}

func run(ctx context.Context, imp *models.ContactImport, offset int) (int, error) {
	list, err := model.Find[models.ContactList](ctx, imp.ListID)
	if err != nil {
		return 0, err
	}
	content, err := storage.GetWithLimit(ctx, imp.Path(), maxImportBytes)
	if err != nil {
		return 0, err
	}
	header, rows, err := parseImportFile(content)
	if err != nil {
		return 0, err
	}
	if offset >= len(rows) {
		return 0, nil
	}
	suppressed, err := model.Query[models.Suppression]().WhereEq("workspace_id", list.WorkspaceID).Pluck[string](ctx, "email")
	if err != nil {
		return 0, err
	}
	members, err := memberStatuses(ctx, &list)
	if err != nil {
		return 0, err
	}

	emailAt := slices.Index(header, "email")
	tally := importTally{
		seen:       map[string]bool{},
		suppressed: setOf(suppressed),
		members:    members,
		imported:   int(imp.Imported),
		updated:    int(imp.Updated),
		invalid:    int(imp.Invalid),
		duplicates: int(imp.Duplicates),
		skipped:    int(imp.Suppressed),
		flagged:    imp.Flagged,
	}
	if imp.FlaggedExamples != nil {
		tally.examples = imp.FlaggedExamples.V
	}
	for _, prior := range rows[:offset] {
		if email := strings.ToLower(cell(prior, emailAt)); plausibleEmail(email) {
			tally.seen[email] = true
		}
	}
	confirming := list.DoubleOptIn && !imp.Attested

	end := min(offset+rowsPerJob, len(rows))
	for chunk := range slices.Chunk(rows[offset:end], progressEvery) {
		admitted := make([]importMember, 0, len(chunk))
		checks := map[string]mailbox.AddressCheck{}
		if imp.Checked {
			emails := []string{}
			for _, row := range chunk {
				if email := strings.ToLower(cell(row, emailAt)); plausibleEmail(email) {
					emails = append(emails, email)
				}
			}
			if checks, err = mailbox.CheckAddresses(ctx, emails); err != nil {
				return 0, err
			}
		}
		for _, row := range chunk {
			email := strings.ToLower(cell(row, emailAt))
			if tally.admit(email, checks[email].Problem != "") {
				admitted = append(admitted, memberFrom(header, row, email))
			}
		}
		if err := importChunk(ctx, &list, imp, admitted, tally.members, tally.progress(len(rows)), confirming); err != nil {
			return 0, err
		}
	}
	if end < len(rows) {
		return end, nil
	}

	return 0, nil
}

// importChunk upserts a batch of contacts, updates list memberships, records consent, queues confirmations, and
// advances the import progress in one transaction.
func importChunk(
	ctx context.Context,
	list *models.ContactList,
	imp *models.ContactImport,
	admitted []importMember,
	existingStatuses map[string]models.MemberStatus,
	progress db.Values,
	confirming bool,
) error {
	if len(admitted) == 0 {
		return model.Update(ctx, imp, progress)
	}

	return db.Transaction(ctx, func(ctx context.Context) error {
		now := date.Now(ctx)
		emails := make([]string, len(admitted))
		for i, member := range admitted {
			emails[i] = member.Email
		}

		existingRows, err := model.Query[models.Contact]().
			WhereEq("workspace_id", list.WorkspaceID).
			WhereIn("email", emails).
			Get(ctx)
		if err != nil {
			return err
		}
		existingByEmail := make(map[string]models.Contact, len(existingRows))
		for _, contact := range existingRows {
			existingByEmail[contact.Email] = contact
		}

		toUpsert := make([]models.Contact, len(admitted))
		newEmails := make([]string, 0, len(admitted)-len(existingByEmail))
		for i, member := range admitted {
			contact, found := existingByEmail[member.Email]
			attributes := maps.Clone(contact.Attributes.V)
			if attributes == nil {
				attributes = map[string]any{}
			}
			maps.Copy(attributes, member.Attributes)

			name := contact.Name
			if strings.TrimSpace(member.Name) != "" {
				n := member.Name
				name = &n
			}
			status := contact.Status
			if !found {
				status = models.ContactActive
				newEmails = append(newEmails, member.Email)
			}
			toUpsert[i] = models.Contact{
				ID:          contact.ID,
				WorkspaceID: list.WorkspaceID,
				Email:       member.Email,
				Name:        name,
				Attributes:  db.NewJSON(attributes),
				Status:      status,
			}
		}

		if _, err := model.Upsert(ctx, toUpsert, []string{"workspace_id", "email"}, "name", "attributes"); err != nil {
			return err
		}

		idByEmail := make(map[string]uuid.UUID, len(admitted))
		for email, contact := range existingByEmail {
			idByEmail[email] = contact.ID
		}
		if len(newEmails) > 0 {
			type contactIDRow struct {
				ID    uuid.UUID
				Email string
			}
			inserted, err := db.Table("contacts").
				Select("id", "email").
				WhereEq("workspace_id", list.WorkspaceID).
				WhereIn("email", newEmails).
				Get[contactIDRow](ctx)
			if err != nil {
				return err
			}
			for _, row := range inserted {
				idByEmail[row.Email] = row.ID
			}
		}

		var memberRows []db.Values
		var consents []models.ConsentRecord
		var confirmations []SendConfirmation

		for _, member := range admitted {
			contactID := idByEmail[member.Email]
			current := existingStatuses[member.Email]
			switch {
			case current == models.MemberSubscribed:
				continue
			case current == models.MemberPending && confirming:
				continue
			case confirming:
				memberRows = append(memberRows, db.Values{
					"list_id":         list.ID,
					"contact_id":      contactID,
					"status":          models.MemberPending,
					"subscribed_at":   nil,
					"unsubscribed_at": nil,
					"created_at":      now,
					"updated_at":      now,
				})
				confirmations = append(confirmations, SendConfirmation{ListID: list.ID, ContactID: contactID})
			default:
				memberRows = append(memberRows, db.Values{
					"list_id":         list.ID,
					"contact_id":      contactID,
					"status":          models.MemberSubscribed,
					"subscribed_at":   now,
					"unsubscribed_at": nil,
					"created_at":      now,
					"updated_at":      now,
				})
				consents = append(consents, models.ConsentRecord{
					WorkspaceID: list.WorkspaceID,
					ContactID:   contactID,
					ListID:      &list.ID,
					Kind:        models.ConsentImportAttested,
					CreatedAt:   now,
				})
			}
		}

		if len(memberRows) > 0 {
			_, err := db.Table("list_members").Upsert(
				ctx,
				memberRows,
				[]string{"list_id", "contact_id"},
				[]string{"status", "subscribed_at", "unsubscribed_at", "updated_at"},
			)
			if err != nil {
				return err
			}
		}
		if len(consents) > 0 {
			if err := model.InsertMany(ctx, consents); err != nil {
				return err
			}
		}
		if len(confirmations) > 0 {
			if _, err := queue.Bulk(ctx, confirmations); err != nil {
				return err
			}
		}

		return model.Update(ctx, imp, progress)
	})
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

	imported, updated, invalid, duplicates, skipped, flagged int
	examples                                                 []string
}

// admit reports whether the address should be subscribed, and counts it either way.
func (t *importTally) admit(email string, flagged bool) bool {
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
	case flagged:
		t.flagged++
		if len(t.examples) < 10 {
			t.examples = append(t.examples, email)
		}

		return false
	default:
		t.imported++
	}

	return true
}

func (t *importTally) progress(total int) db.Values {
	return db.Values{
		"total": total, "imported": t.imported, "updated": t.updated,
		"invalid": t.invalid, "duplicates": t.duplicates, "suppressed": t.skipped,
		"flagged": t.flagged, "flagged_examples": db.NewJSON(t.examples),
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
func memberFrom(header, row []string, email string) importMember {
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

	return importMember{Email: email, Name: name, Attributes: attributes}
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
