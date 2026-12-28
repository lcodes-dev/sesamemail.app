package relays

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"mime"
	"mime/multipart"
	"net/http"
	"net/mail"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/model"
	"go.laravel.com/web"
	"uuid"

	"app/access"
	"app/actions"
	"app/audience"
	"app/email"
	"app/mailgun"
	"app/models"
)

const (
	largestBatch = 1000
	largestBody  = 12 << 20
)

// Limits leave room for a 10 MB email and what a form adds around it.
var Limits = web.Limits{Body: largestBody, Uploads: largestBody, Fields: 1000, Files: 20}

type Messages struct{}

// Store sends an email. One that comes with recipient variables is Mailgun's way of sending in bulk, and becomes a
// campaign; any other goes out right away.
func (Messages) Store(r *web.Request) *web.Response {
	form := r.Value(formKey{}).(form)
	content, err := contentOf(form, domainOf(r))
	if err != nil {
		return web.Fail(err)
	}
	to, err := addressesOf("to", form.Value["to"])
	if err != nil {
		return web.Fail(err)
	}
	if len(to) == 0 {
		return web.Fail(invalid("Add at least one address in “to”."))
	}
	sendAt, err := deliveryTime(r, form.get("o:deliverytime"))
	if err != nil {
		return web.Fail(err)
	}
	variables, err := variablesOf(form.get("recipient-variables"))
	if err != nil {
		return web.Fail(err)
	}
	answer := map[string]string{"id": cmp.Or(content.ID, newID(content.Domain)), "message": "Queued. Thank you."}
	if isYes(form.get("o:testmode")) {
		return web.JSON(answer)
	}

	content.ID = answer["id"]
	if len(variables) > 0 || form.get("recipient-variables") != "" && len(to) > 1 {
		err = sendBatch(r, form, content, to, variables, sendAt)
	} else {
		err = sendOne(r, form, content, to, sendAt)
	}
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(answer)
}

func sendBatch(r *web.Request, form form, content models.RelayedContent, to []string, variables map[string]map[string]any, sendAt *time.Time) error {
	workspace := access.Workspace(r)
	if len(form.Value["cc"])+len(form.Value["bcc"]) > 0 {
		return invalid("Leave out cc and bcc when you use recipient-variables: everyone gets a copy of their own.")
	}
	if len(to) > largestBatch {
		return invalid(fmt.Sprintf("One request can go to %d people at most. Send the rest in another.", largestBatch))
	}
	people := make([]actions.RelayPerson, len(to))
	for i, address := range to {
		person := mailgun.Person{Email: address, Vars: variables[address]}
		people[i] = actions.RelayPerson{
			Email: address, Vars: person.Vars,
			Reference: cmp.Or(strings.Trim(person.Fill(content.ID), "<> "), strings.Trim(newID(content.Domain), "<>")),
		}
	}
	key := cmp.Or(content.Variables["email-id"], uuid.NewV7().String())
	_, err := actions.RelayCampaign(r, &workspace, actions.Relay{
		Key: content.Domain + " " + key, Content: content, People: people, SendAt: sendAt,
	})

	return err
}

func sendOne(r *web.Request, form form, content models.RelayedContent, to []string, sendAt *time.Time) error {
	workspace := access.Workspace(r)
	cc, err := addressesOf("cc", form.Value["cc"])
	if err != nil {
		return err
	}
	bcc, err := addressesOf("bcc", form.Value["bcc"])
	if err != nil {
		return err
	}
	person := mailgun.Person{Email: to[0]}
	if mailgun.OffersUnsubscribe(content.HTML, content.Text) {
		left, err := model.Query[models.RelayOptOut]().WhereEq("workspace_id", workspace.ID).WhereEq("email", to[0]).Exists(r)
		if err != nil {
			return err
		}
		if left {
			return invalid(to[0] + " unsubscribed from these emails.")
		}
		if person.Unsubscribe, err = audience.RelayedUnsubscribeURL(r, workspace.ID, content.Domain, to[0], nil); err != nil {
			return err
		}
	}
	payload := content.Compose(person.Fill, person.Header)
	payload.To, payload.Cc, payload.Bcc = to, cc, bcc
	payload.Marketing, payload.Untracked = content.Opens, false
	content.ID = strings.Trim(content.ID, "<>")
	_, _, err = actions.Admit(r, &workspace, actions.KeySend(access.KeyOfMailgun(r)),
		actions.Outgoing{Payload: payload, SendAt: sendAt, Relayed: &content.Relayed}, "")

	return err
}

type form struct{ *multipart.Form }

func (f form) get(name string) string {
	if values := f.Value[name]; len(values) > 0 {
		return values[0]
	}

	return ""
}

type formKey struct{}

// Form reads the fields as they came. Input elsewhere in Sesame has its spaces trimmed and keeps one value for each
// name, which would change the email and lose people who get it.
type Form struct{}

func (Form) Handle(r *web.Request, next web.Next) *web.Response {
	err := r.ParseMultipartForm(largestBody)
	values := &multipart.Form{Value: map[string][]string(r.PostForm)}
	switch {
	case err == nil:
		values = r.MultipartForm
	case errors.Is(err, http.ErrNotMultipart):
	case web.StatusOf(err) == http.StatusRequestEntityTooLarge || errors.Is(err, multipart.ErrMessageTooLarge):
		return web.Fail(&actions.SendError{Status: http.StatusRequestEntityTooLarge, Message: "This email is too large. With its files it can be 10 MB at most."})
	default:
		return web.Fail(invalid("Sesame couldn't read this request. Send it as a form, as Mailgun's own libraries do."))
	}
	r.Body = http.NoBody

	return next(r.WithContext(context.WithValue(r.Context(), formKey{}, form{values})))
}

// carried are the headers an app may set itself. SES or Sesame writes the others.
func carried(name string) bool {
	name = strings.ToLower(name)

	return strings.HasPrefix(name, "x-") || strings.HasPrefix(name, "list-") ||
		slices.Contains([]string{"auto-submitted", "references", "in-reply-to", "precedence", "feedback-id"}, name)
}

func contentOf(form form, domain string) (models.RelayedContent, error) {
	content := models.RelayedContent{
		Relayed: models.Relayed{
			ID: strings.TrimSpace(form.get("h:Message-Id")), Domain: domain, Variables: map[string]string{},
			Tags: slices.Concat(form.Value["o:tag"], form.Value["o:tag[]"]),
		},
		From: form.get("from"), Subject: form.get("subject"),
		HTML: models.OptionalString(form.get("html")), Text: models.OptionalString(form.get("text")),
	}
	switch {
	case form.get("template") != "":
		return content, invalid("Mailgun's templates don't work in Sesame. Send the html yourself, or use a Sesame template with Sesame's own API.")
	case content.From == "":
		return content, invalid("Add a “from” address.")
	case content.Subject == "":
		return content, invalid("Add a subject.")
	case content.HTML == nil && content.Text == nil:
		return content, invalid("Add html or text to the email.")
	}
	for _, field := range slices.Sorted(maps.Keys(form.Value)) {
		value := form.get(field)
		kind, name, _ := strings.Cut(field, ":")
		switch {
		case kind == "v":
			content.Variables[name] = value
		case kind != "h":
		case strings.EqualFold(name, "reply-to"):
			addresses, err := addressesOf("h:Reply-To", form.Value[field])
			if err != nil {
				return content, err
			}
			content.ReplyTo = addresses
		case strings.EqualFold(name, "message-id"):
			content.ID = strings.TrimSpace(value)
		case carried(name):
			content.Headers = append(content.Headers, [2]string{name, value})
		}
	}

	bulk := form.get("recipient-variables") != ""
	everything, opens, clicks := form.get("o:tracking"), form.get("o:tracking-opens"), form.get("o:tracking-clicks")
	content.Opens = isYes(cmp.Or(opens, everything, map[bool]string{true: "yes", false: "no"}[bulk]))
	content.Clicks = content.Opens && (isYes(cmp.Or(clicks, everything, "no")) || clicks == "htmlonly")
	if content.HTML != nil && content.Opens && !content.Clicks {
		content.HTML = new(mailgun.Untracked(*content.HTML))
	}

	var err error
	content.Files, err = filesOf(slices.Concat(form.File["attachment"], form.File["inline"]))

	return content, err
}

func filesOf(uploads []*multipart.FileHeader) ([]models.File, error) {
	files := make([]models.File, 0, len(uploads))
	for _, upload := range uploads {
		if refused := email.RefusedType(upload.Filename); refused != "" {
			return nil, invalid("Email providers refuse ." + refused + " files, so " + upload.Filename + " can't be sent.")
		}
		opened, err := upload.Open()
		if err != nil {
			return nil, err
		}
		body, err := io.ReadAll(opened)
		if err := errors.Join(err, opened.Close()); err != nil {
			return nil, err
		}
		files = append(files, models.File{
			Filename: upload.Filename, Content: body,
			ContentType: cmp.Or(upload.Header.Get("Content-Type"), mime.TypeByExtension(path.Ext(upload.Filename)), "application/octet-stream"),
		})
	}

	return files, nil
}

// addressesOf reads the bare addresses of a field that apps repeat, or fill with several.
func addressesOf(field string, values []string) ([]string, error) {
	addresses := []string{}
	for _, value := range values {
		if strings.TrimSpace(value) == "" {
			continue
		}
		parsed, err := mail.ParseAddressList(strings.Trim(value, ", "))
		if err != nil {
			return nil, invalid("“" + field + "” has something that isn't an email address: " + value)
		}
		for _, address := range parsed {
			bare := strings.ToLower(address.Address)
			if len(bare) > 254 {
				return nil, invalid("“" + field + "” has an address that is too long: " + bare)
			}
			if !slices.Contains(addresses, bare) {
				addresses = append(addresses, bare)
			}
		}
	}

	return addresses, nil
}

func variablesOf(source string) (map[string]map[string]any, error) {
	if source == "" {
		return nil, nil
	}
	var given map[string]map[string]any
	if err := json.Unmarshal([]byte(source), &given); err != nil {
		return nil, invalid("recipient-variables isn't valid JSON: it needs an object with one object for each address.")
	}
	variables := make(map[string]map[string]any, len(given))
	for address, values := range given {
		variables[strings.ToLower(strings.TrimSpace(address))] = values
	}

	return variables, nil
}

func deliveryTime(r *web.Request, value string) (*time.Time, error) {
	if value == "" {
		return nil, nil
	}
	at, err := mail.ParseDate(value)
	if seconds, unixErr := strconv.ParseInt(value, 10, 64); err != nil && unixErr == nil {
		at, err = time.Unix(seconds, 0), nil
	}
	if err != nil {
		return nil, invalid("o:deliverytime needs a date such as “Fri, 25 Oct 2030 23:10:10 +0000”.")
	}
	if !at.After(date.Now(r)) {
		return nil, nil
	}

	return &at, nil
}

func isYes(value string) bool {
	return slices.Contains([]string{"yes", "true", "1"}, strings.ToLower(value))
}

func newID(domain string) string { return "<" + uuid.NewV7().String() + "@" + domain + ">" }
