// Package mailgun speaks the parts of Mailgun's API that apps send bulk email with, so they can move to Sesame by
// changing an address and a key.
package mailgun

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

var (
	placeholder = regexp.MustCompile(`%(recipient(?:_email)?|recipient\.[\w.-]+|tag_unsubscribe_email|(?:mailing_list_|tag_)?unsubscribe_url|unsubscribe_email)%`)
	// unsubscribes are the links Mailgun writes itself.
	unsubscribes = regexp.MustCompile(`%(?:mailing_list_|tag_)?unsubscribe_url%`)
	anchor       = regexp.MustCompile(`(?i)<a(\s)`)
)

// Person is who one copy of a batch goes to.
type Person struct {
	Email string
	Vars  map[string]any
	// Unsubscribe is Sesame's own link to stop these emails, for apps that let Mailgun make it.
	Unsubscribe string
}

// Fill writes the person's values where the text asks for them. One the app gave no value for is left out.
func (p Person) Fill(text string) string {
	return placeholder.ReplaceAllStringFunc(text, func(found string) string {
		name := strings.Trim(found, "%")
		if key, ok := strings.CutPrefix(name, "recipient."); ok {
			return written(p.Vars[key])
		}
		switch {
		case name == "recipient" || name == "recipient_email":
			return p.Email
		case strings.HasSuffix(name, "unsubscribe_url"):
			return p.Unsubscribe
		}

		return ""
	})
}

// Header fills in a header, without the parts that only Mailgun could, such as its unsubscribe address.
func (p Person) Header(value string) string {
	parts := strings.Split(value, ", ")
	kept := parts[:0]
	for _, part := range parts {
		if filled := strings.TrimSpace(p.Fill(part)); filled != "" && filled != "<>" {
			kept = append(kept, filled)
		}
	}

	return strings.Join(strings.Fields(strings.Join(kept, ", ")), " ")
}

func written(value any) string {
	switch value := value.(type) {
	case nil:
		return ""
	case string:
		return value
	case map[string]any, []any:
		encoded, _ := json.Marshal(value)
		return string(encoded)
	}

	return fmt.Sprint(value)
}

// OffersUnsubscribe says whether the email asks for a link Mailgun would have made.
func OffersUnsubscribe(texts ...*string) bool {
	for _, text := range texts {
		if text != nil && unsubscribes.MatchString(*text) {
			return true
		}
	}

	return false
}

// Untracked marks every link for SES to leave as it is.
func Untracked(html string) string { return anchor.ReplaceAllString(html, "<a ses:no-track$1") }
