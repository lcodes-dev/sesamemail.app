package actions

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"
	"unicode"

	"github.com/nikolalohinski/gonja/v2"
	"github.com/nikolalohinski/gonja/v2/config"
	"github.com/nikolalohinski/gonja/v2/exec"
	"github.com/nikolalohinski/gonja/v2/loaders"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/storage"
	"go.laravel.com/str"
	"uuid"

	"app/models"
)

// BuiltIn names every contact renders with, whatever attributes the workspace has collected.
var BuiltIn = []string{"email", "name", "first_name", "unsubscribe_url", "preferences_url"}

// clipBytes is where Gmail clips an email, hiding the rest of it (and often the unsubscribe link).
const clipBytes = 102_000

type Draft struct {
	Subject string
	HTML    string
	Text    *string
	Note    *string
}

type Rendered struct {
	Subject string
	HTML    string
	Text    *string
}

// compile loads only this one source, so include, import and extends have nothing to reach.
func compile(source string, escape bool) (*exec.Template, error) {
	loader, err := loaders.NewMemoryLoader(map[string]string{"/part": source})
	if err != nil {
		return nil, err
	}
	cfg := config.New()
	cfg.AutoEscape = escape

	return exec.NewTemplate("/part", cfg, loader, gonja.DefaultEnvironment)
}

// renderPart renders unknown names empty, as Jinja does, so a contact missing a field gets a slightly plainer
// email rather than none.
func renderPart(source string, escape bool, vars map[string]any) (string, error) {
	template, err := compile(source, escape)
	if err != nil {
		return "", err
	}

	return template.ExecuteToString(exec.NewContext(integral(vars).(map[string]any)))
}

// integral turns JSON's whole floats back into integers, so an attribute stored as 3 renders as 3, not 3.0.
func integral(value any) any {
	switch value := value.(type) {
	case float64:
		if value == math.Trunc(value) && math.Abs(value) < 1<<53 {
			return int64(value)
		}
	case map[string]any:
		out := make(map[string]any, len(value))
		for key, item := range value {
			out[key] = integral(item)
		}
		return out
	case []any:
		out := make([]any, len(value))
		for i, item := range value {
			out[i] = integral(item)
		}
		return out
	}

	return value
}

func RenderVersion(version *models.TemplateVersion, vars map[string]any) (Rendered, error) {
	return RenderParts(version.Subject, version.HTML, version.Text, vars)
}

func RenderParts(subject, html string, text *string, vars map[string]any) (Rendered, error) {
	var rendered Rendered
	var err error
	if rendered.Subject, err = renderPart(subject, false, vars); err != nil {
		return rendered, err
	}
	rendered.Subject = strings.TrimSpace(rendered.Subject)
	if rendered.HTML, err = renderPart(html, true, vars); err != nil {
		return rendered, err
	}
	if text != nil {
		body, err := renderPart(*text, false, vars)
		if err != nil {
			return rendered, err
		}
		rendered.Text = &body
	}

	return rendered, nil
}

func compiles(subject, html string, text *string) error {
	if _, err := compile(subject, false); err != nil {
		return err
	}
	if _, err := compile(html, true); err != nil {
		return err
	}
	if text != nil {
		_, err := compile(*text, false)
		return err
	}

	return nil
}

// SampleVars fills a preview with the workspace's newest contact, or a made-up one before there are any.
func SampleVars(ctx context.Context, workspace *models.Workspace) (map[string]any, error) {
	contact, err := model.Related[models.Contact](workspace, "contacts").Latest("created_at").First(ctx)
	if db.IsNotFound(err) {
		return ExampleVars(), nil
	} else if err != nil {
		return nil, err
	}

	return ContactVars(contact.Email, contact.Name, contact.Attributes.V, "#", "#"), nil
}

// ExampleVars is a made-up contact, for previews before there are contacts and for links shared outside Sesame.
func ExampleVars() map[string]any {
	return ContactVars("ana@example.com", new("Ana Lima"), nil, "#", "#")
}

// BlankVars is a made-up contact with nothing but an address, to show how the email reads for contacts missing
// fields.
func BlankVars() map[string]any {
	return ContactVars("ana@example.com", nil, nil, "#", "#")
}

type MissingField struct {
	Variable string `json:"variable"`
	Contacts int64  `json:"contacts"`
}

// MissingFields counts the subscribed contacts that have nothing for each variable the version reads.
func MissingFields(ctx context.Context, workspace *models.Workspace, version *models.TemplateVersion) ([]MissingField, error) {
	source := version.Subject + " " + version.HTML
	if version.Text != nil {
		source += " " + *version.Text
	}
	variables := []string{}
	for _, name := range TemplateVariables(source) {
		if name != "email" && name != "unsubscribe_url" && name != "preferences_url" {
			variables = append(variables, name)
		}
	}
	encoded, err := json.Marshal(variables)
	if err != nil {
		return nil, err
	}

	return db.Select[MissingField](ctx,
		`select variable, count(*) as contacts
		 from jsonb_array_elements_text(?::jsonb) as variable
		 join contacts on contacts.workspace_id = ?
		 where coalesce(case when variable in ('name', 'first_name') then trim(contacts.name)
		                     else contacts.attributes ->> variable end, '') = ''
		   and exists (select 1 from list_members
		               where list_members.contact_id = contacts.id and list_members.status = ?)
		 group by variable
		 order by contacts desc, variable`, string(encoded), workspace.ID, models.MemberSubscribed)
}

// ContactVars is a contact's attributes plus the built-in names; the built-ins win over attributes that share a
// name.
func ContactVars(email string, name *string, attributes map[string]any, unsubscribeURL, preferencesURL string) map[string]any {
	vars := maps.Clone(attributes)
	if vars == nil {
		vars = map[string]any{}
	}
	vars["email"] = email
	delete(vars, "name")
	delete(vars, "first_name")
	if name != nil {
		vars["name"] = *name
		if fields := strings.Fields(*name); len(fields) > 0 {
			vars["first_name"] = fields[0]
		}
	}
	vars["unsubscribe_url"] = unsubscribeURL
	vars["preferences_url"] = preferencesURL

	return vars
}

// Author is who saved a version: a person in Sesame, or an AI harness by its token. Zero for seeds and tests.
type Author struct {
	User  *models.User
	Token *models.PersonalAccessToken
}

// SaveVersion saves the draft as the template's next version, unless nothing changed. The template's row is locked
// while the version is numbered, so two saves at once never take the same number.
func SaveVersion(ctx context.Context, template *models.Template, draft Draft, author Author) (version models.TemplateVersion, err error) {
	err = db.Transaction(ctx, func(ctx context.Context) error {
		locked, err := model.Query[models.Template]().WhereEq("id", template.ID).LockForUpdate().First(ctx)
		if err != nil {
			return err
		}
		*template = locked
		version, err = saveVersion(ctx, template, draft, author)

		return err
	})

	return version, err
}

func saveVersion(ctx context.Context, template *models.Template, draft Draft, author Author) (models.TemplateVersion, error) {
	current, err := CurrentDraft(ctx, template)
	if err != nil {
		return current, err
	}
	if template.DraftVersionID != nil && current.Subject == draft.Subject && current.HTML == draft.HTML && equalText(current.Text, draft.Text) {
		return current, nil
	}

	lint, err := Lint(ctx, template, draft.Subject, draft.HTML, draft.Text)
	if err != nil {
		return current, err
	}
	numbers, err := model.Related[models.TemplateVersion](template, "versions").Pluck[int](ctx, "number")
	if err != nil {
		return current, err
	}
	version := models.TemplateVersion{
		TemplateID:  template.ID,
		WorkspaceID: template.WorkspaceID,
		Number:      slices.Max(append(numbers, 0)) + 1,
		Subject:     draft.Subject,
		HTML:        draft.HTML,
		Text:        draft.Text,
		Source:      models.SourceUI,
		Note:        draft.Note,
		Lint:        db.JSON[[]models.LintIssue]{V: lint},
	}
	switch {
	case author.Token != nil:
		version.Source, version.CreatedByUser, version.CreatedByToken = models.SourceMCP, &author.Token.UserID, &author.Token.ID
	case author.User != nil:
		version.CreatedByUser = &author.User.ID
	}
	if err := model.Create(ctx, &version); err != nil {
		return version, err
	}

	return version, model.Update(ctx, template, db.Values{"draft_version_id": version.ID})
}

func equalText(a, b *string) bool {
	return (a == nil && b == nil) || (a != nil && b != nil && *a == *b)
}

func CurrentDraft(ctx context.Context, template *models.Template) (models.TemplateVersion, error) {
	if template.DraftVersionID == nil {
		return models.TemplateVersion{}, nil
	}

	return model.Find[models.TemplateVersion](ctx, *template.DraftVersionID)
}

func Approve(ctx context.Context, template *models.Template, version *models.TemplateVersion, user *models.User) error {
	approval := models.TemplateApproval{TemplateID: template.ID, TemplateVersionID: version.ID, ApprovedBy: &user.ID}
	if err := model.Create(ctx, &approval); err != nil {
		return err
	}

	return model.Update(ctx, template, db.Values{"approved_version_id": version.ID})
}

// StoreAsset keeps an image for templates, once per workspace however often it's uploaded.
func StoreAsset(ctx context.Context, workspace *models.Workspace, filename, contentType string, content []byte, uploader uuid.UUID) (models.TemplateAsset, error) {
	sum := sha256.Sum256(content)
	digest := hex.EncodeToString(sum[:])
	asset, err := model.Related[models.TemplateAsset](workspace, "template_assets").WhereEq("sha256", digest).First(ctx)
	if !db.IsNotFound(err) {
		return asset, err
	}

	extension, _ := strings.CutPrefix(contentType, "image/")
	path := fmt.Sprintf("template-assets/%s/%s.%s", workspace.ID, digest, extension)
	if err := storage.Use(models.TemplateAssetDisk).Put(ctx, path, content); err != nil {
		return asset, err
	}
	name := []rune(filename)
	asset = models.TemplateAsset{
		WorkspaceID: workspace.ID,
		Path:        path,
		Filename:    string(name[:min(len(name), 255)]),
		ContentType: contentType,
		Bytes:       int64(len(content)),
		SHA256:      digest,
		CreatedBy:   &uploader,
	}

	return asset, model.Create(ctx, &asset)
}

// UniqueTemplateSlug is the name /v1/send uses for the template: its name, numbered when another template has it.
func UniqueTemplateSlug(ctx context.Context, workspace *models.Workspace, name string) (string, error) {
	base := str.Slug(name)
	if base == "" {
		base = "template"
	}
	slug := base
	for n := 2; ; n++ {
		taken, err := model.Related[models.Template](workspace, "templates").WhereEq("slug", slug).Exists(ctx)
		if err != nil || !taken {
			return slug, err
		}
		slug = fmt.Sprintf("%s-%d", base, n)
	}
}

func Lint(ctx context.Context, template *models.Template, subject, html string, text *string) ([]models.LintIssue, error) {
	issues := []models.LintIssue{}
	flag := func(level models.LintLevel, message string) {
		issues = append(issues, models.LintIssue{Level: level, Message: message})
	}

	if err := compiles(subject, html, text); err != nil {
		flag(models.LintError, "The template doesn't compile. "+err.Error())
	}

	if template.Kind == models.TemplateMarketing {
		if !strings.Contains(html, "unsubscribe_url") {
			flag(models.LintError, "Add a {{ unsubscribe_url }} link so people can leave the list.")
		}

		known, err := AttributeKeys(ctx, template.WorkspaceID)
		if err != nil {
			return nil, err
		}
		sources := subject + html
		if text != nil {
			sources += *text
		}
		for _, name := range TemplateVariables(sources) {
			if !slices.Contains(BuiltIn, name) && !slices.Contains(known, name) {
				flag(models.LintWarning, fmt.Sprintf("No contact has %s, so {{ %s }} renders empty.", name, name))
			}
		}
	}

	for _, source := range ImageSources(html) {
		if !publicHTTPS(source) {
			flag(models.LintWarning, "Email clients can't load "+source+"; images need a public https address.")
		}
	}
	if strings.Contains(strings.ToLower(html), "<style") {
		flag(models.LintWarning, "Some email clients drop <style> blocks; put the styles that matter inline.")
	}
	if len(html) > clipBytes {
		flag(models.LintWarning, "Gmail clips emails over 102 KB, hiding the end of this one.")
	}

	return issues, nil
}

// ImageSources lists the src of every <img>, except ones a variable fills in.
func ImageSources(html string) []string {
	lower := strings.ToLower(html)
	var sources []string
	for offset := 0; ; {
		at := strings.Index(lower[offset:], "<img")
		if at < 0 {
			return sources
		}
		start := offset + at
		end := strings.IndexByte(lower[start:], '>')
		if end < 0 {
			end = len(lower) - start
		}
		offset = start + end
		tag := html[start:offset]

		src := strings.Index(strings.ToLower(tag), "src=")
		if src < 0 {
			continue
		}
		value := tag[src+4:]
		var source string
		if value != "" && (value[0] == '"' || value[0] == '\'') {
			source, _, _ = strings.Cut(value[1:], value[:1])
		} else if fields := strings.Fields(value); len(fields) > 0 {
			source = fields[0]
		}
		if source != "" && !strings.Contains(source, "{{") && !slices.Contains(sources, source) {
			sources = append(sources, source)
		}
	}
}

func publicHTTPS(url string) bool {
	rest, ok := strings.CutPrefix(url, "https://")
	if !ok {
		return false
	}
	host := rest
	if end := strings.IndexAny(rest, "/?#"); end >= 0 {
		host = rest[:end]
	}
	if at := strings.LastIndexByte(host, ':'); at > 0 && strings.Trim(host[at+1:], "0123456789") == "" {
		host = host[:at]
	}
	host = strings.ToLower(host)

	return !(host == "" || host == "localhost" || strings.HasPrefix(host, "127.") || host == "[::1]" ||
		strings.HasSuffix(host, ".localhost") || strings.HasSuffix(host, ".test") ||
		strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".internal"))
}

func AttributeKeys(ctx context.Context, workspaceID uuid.UUID) ([]string, error) {
	type key struct{ Key string }
	rows, err := db.Select[key](ctx, `select distinct jsonb_object_keys(attributes) as key from contacts where workspace_id = ?`, workspaceID)
	if err != nil {
		return nil, err
	}
	keys := make([]string, len(rows))
	for i, row := range rows {
		keys[i] = row.Key
	}

	return keys, nil
}

// TemplateVariables lists the names a template reads in {{ … }}, minus the ones it binds itself with for or set.
func TemplateVariables(source string) []string {
	after := func(marker string) []string {
		var names []string
		for rest := source; ; {
			at := strings.Index(rest, marker)
			if at < 0 {
				return names
			}
			rest = rest[at+len(marker):]
			if name := identifier(strings.TrimLeftFunc(rest, unicode.IsSpace)); name != "" {
				names = append(names, name)
			}
		}
	}
	bound := append(append(append(after("{% for "), after("{% set ")...), after("{%- for ")...), after("{%- set ")...)

	var names []string
	for _, name := range append(after("{{"), after("{{-")...) {
		if !slices.Contains(bound, name) && !slices.Contains(names, name) && !slices.Contains([]string{"loop", "true", "false", "none"}, name) {
			names = append(names, name)
		}
	}

	return names
}

func identifier(text string) string {
	end := strings.IndexFunc(text, func(c rune) bool {
		return !(c < 128 && (unicode.IsLetter(c) || unicode.IsDigit(c) || c == '_'))
	})
	if end < 0 {
		end = len(text)
	}
	name := text[:end]
	if name == "" || unicode.IsDigit(rune(name[0])) {
		return ""
	}

	return name
}
