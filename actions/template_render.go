package actions

import (
	"context"
	"encoding/json"
	"fmt"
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
	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
	"uuid"

	"app/models"
)

// BuiltIn names every contact renders with, whatever attributes the workspace has collected.
var BuiltIn = []string{"email", "name", "first_name", "unsubscribe_url", "preferences_url"}

// clipBytes is where Gmail clips an email, hiding the rest of it (and often the unsubscribe link).
const clipBytes = 102_000

type Rendered struct {
	Subject string
	HTML    string
	Text    *string
}

// CompiledTemplate is a parsed template ready to render many recipients without recompiling each time.
type CompiledTemplate struct {
	subject *exec.Template
	html    *exec.Template
	text    *exec.Template
}

// CompileTemplate parses subject, html, and optional text once for repeated rendering.
func CompileTemplate(subject, html string, text *string) (*CompiledTemplate, error) {
	compiled := &CompiledTemplate{}
	var err error
	if compiled.subject, err = compile(subject, false); err != nil {
		return nil, err
	}
	if compiled.html, err = compile(html, true); err != nil {
		return nil, err
	}
	if text != nil {
		if compiled.text, err = compile(*text, false); err != nil {
			return nil, err
		}
	}

	return compiled, nil
}

// WithSubject is the same email under another subject line.
func (c *CompiledTemplate) WithSubject(subject string) (*CompiledTemplate, error) {
	compiled, err := compile(subject, false)
	if err != nil {
		return nil, err
	}

	return &CompiledTemplate{subject: compiled, html: c.html, text: c.text}, nil
}

// Render evaluates the compiled template with data, rendering unknown names empty as Jinja does.
func (c *CompiledTemplate) Render(data map[string]any) (Rendered, error) {
	vars := integral(data).(map[string]any)
	var rendered Rendered
	var err error
	if rendered.Subject, err = c.subject.ExecuteToString(exec.NewContext(vars)); err != nil {
		return rendered, err
	}
	rendered.Subject = strings.TrimSpace(rendered.Subject)
	if rendered.HTML, err = c.html.ExecuteToString(exec.NewContext(vars)); err != nil {
		return rendered, err
	}
	if c.text != nil {
		body, err := c.text.ExecuteToString(exec.NewContext(vars))
		if err != nil {
			return rendered, err
		}
		rendered.Text = &body
	}

	return rendered, nil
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
	compiled, err := CompileTemplate(subject, html, text)
	if err != nil {
		return Rendered{}, err
	}

	return compiled.Render(vars)
}

// RenderApprovedTemplate renders a template's approved version with data, returning a SendError if the template
// doesn't exist, isn't approved, or fails to render.
func RenderApprovedTemplate(ctx context.Context, workspace *models.Workspace, slug string, data map[string]any) (Rendered, error) {
	template, err := model.Related[models.Template](workspace, "templates").WhereEq("slug", slug).First(ctx)
	if db.IsNotFound(err) {
		return Rendered{}, invalidSend("There's no template called " + slug + ".")
	} else if err != nil {
		return Rendered{}, err
	}
	if template.ApprovedVersionID == nil {
		return Rendered{}, invalidSend("The template " + slug + " has no approved version.")
	}
	version, err := model.Find[models.TemplateVersion](ctx, *template.ApprovedVersionID)
	if err != nil {
		return Rendered{}, err
	}
	if data == nil {
		data = map[string]any{}
	}

	rendered, err := RenderVersion(&version, data)
	if err != nil {
		return rendered, invalidSend("The template " + slug + " didn't render. " + err.Error())
	}

	return rendered, nil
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
	for _, name := range templateVariables(source) {
		if name != "email" && name != "unsubscribe_url" && name != "preferences_url" {
			variables = append(variables, name)
		}
	}
	if len(variables) == 0 {
		return []MissingField{}, nil
	}
	keys, err := attributeKeys(ctx, workspace.ID)
	if err != nil {
		return nil, err
	}
	columns := map[string][]string{}
	for _, name := range variables {
		columns[name] = []string{name}
	}
	for _, key := range keys {
		if name := variableName(key); name != key && columns[name] != nil {
			columns[name] = append(columns[name], key)
		}
	}
	encoded, err := json.Marshal(columns)
	if err != nil {
		return nil, err
	}

	return db.Select[MissingField](ctx,
		`select variable, count(*) as contacts
		 from jsonb_each(?::jsonb) as read(variable, keys)
		 join contacts on contacts.workspace_id = ?
		 where coalesce(case when variable in ('name', 'first_name') then trim(contacts.name)
		                     else (select max(contacts.attributes ->> key) from jsonb_array_elements_text(keys) as key) end, '') = ''
		   and exists (select 1 from list_members
		               where list_members.contact_id = contacts.id and list_members.status = ?)
		 group by variable
		 order by contacts desc, variable`, string(encoded), workspace.ID, models.MemberSubscribed)
}

// ContactVars is a contact's attributes plus the built-in names; the built-ins win over attributes that share a
// name.
func ContactVars(email string, name *string, attributes map[string]any, unsubscribeURL, preferencesURL string) map[string]any {
	vars := map[string]any{}
	for key, value := range attributes {
		if value != nil && value != "" {
			vars[variableName(key)] = value
		}
	}
	vars["email"] = email
	delete(vars, "name")
	delete(vars, "first_name")
	if name != nil {
		if fields := strings.Fields(*name); len(fields) > 0 {
			vars["name"], vars["first_name"] = *name, fields[0]
		}
	}
	vars["unsubscribe_url"] = unsubscribeURL
	vars["preferences_url"] = preferencesURL

	return vars
}

func Lint(ctx context.Context, template *models.Template, subject, html string, text *string) ([]models.LintIssue, error) {
	issues := []models.LintIssue{}
	flag := func(level models.LintLevel, message string) {
		issues = append(issues, models.LintIssue{Level: level, Message: message})
	}

	if _, err := CompileTemplate(subject, html, text); err != nil {
		flag(models.LintError, "The template doesn't compile. "+err.Error())
	}

	if template.Kind == models.TemplateMarketing {
		if !strings.Contains(html, "unsubscribe_url") {
			flag(models.LintError, "Add a {{ unsubscribe_url }} link so people can leave the list.")
		}

		known, err := AttributeNames(ctx, template.WorkspaceID)
		if err != nil {
			return nil, err
		}
		sources := subject + " " + html
		if text != nil {
			sources += " " + *text
		}
		for _, name := range templateVariables(sources) {
			if !slices.Contains(BuiltIn, name) && !slices.Contains(known, name) {
				flag(models.LintWarning, fmt.Sprintf("No contact has %s, so {{ %s }} renders empty.", name, name))
			}
		}
	}

	for _, source := range ImageSources(html) {
		if !IsPublicHTTPS(source) {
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
func ImageSources(source string) []string {
	var sources []string
	tokens := html.NewTokenizer(strings.NewReader(source))
	for {
		switch tokens.Next() {
		case html.ErrorToken:
			return sources
		case html.StartTagToken, html.SelfClosingTagToken:
			name, hasAttr := tokens.TagName()
			if atom.Lookup(name) != atom.Img || !hasAttr {
				continue
			}
			for {
				key, value, more := tokens.TagAttr()
				if string(key) == "src" {
					src := strings.TrimSpace(string(value))
					if src != "" && !strings.Contains(src, "{{") && !slices.Contains(sources, src) {
						sources = append(sources, src)
					}
				}
				if !more {
					break
				}
			}
		}
	}
}

// AttributeNames are the workspace's contact attributes as templates call them.
func AttributeNames(ctx context.Context, workspaceID uuid.UUID) ([]string, error) {
	keys, err := attributeKeys(ctx, workspaceID)
	names := make([]string, len(keys))
	for i, key := range keys {
		names[i] = variableName(key)
	}
	slices.Sort(names)

	return slices.Compact(names), err
}

// variableName is what a template calls an attribute: a column such as "Company name" is {{ Company_name }}.
func variableName(key string) string {
	name := strings.Map(func(c rune) rune {
		if c < 128 && (unicode.IsLetter(c) || unicode.IsDigit(c)) {
			return c
		}

		return '_'
	}, key)
	if name == "" || unicode.IsDigit(rune(name[0])) {
		return "_" + name
	}

	return name
}

func attributeKeys(ctx context.Context, workspaceID uuid.UUID) ([]string, error) {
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

// templateVariables lists the names a template reads in {{ … }}, minus the ones it binds itself with for or set.
func templateVariables(source string) []string {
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
