package mailgun

import "testing"

func TestFill(t *testing.T) {
	ana := Person{Email: "ana@gmail.com", Vars: map[string]any{"name": "Ana", "seats": 3.0}, Unsubscribe: "https://sesame.test/u"}
	for text, want := range map[string]string{
		"Hi %recipient.name%, %recipient.seats% seats":       "Hi Ana, 3 seats",
		"Hi %recipient.nick%!":                               "Hi !",
		"To %recipient% at 50% off, 100%":                    "To ana@gmail.com at 50% off, 100%",
		`<a href="%unsubscribe_url%">Leave</a>`:              `<a href="https://sesame.test/u">Leave</a>`,
		`<a href="%mailing_list_unsubscribe_url%">Leave</a>`: `<a href="https://sesame.test/u">Leave</a>`,
	} {
		if got := ana.Fill(text); got != want {
			t.Errorf("Fill(%q) = %q, want %q", text, got, want)
		}
	}
}

func TestHeaderDropsWhatOnlyMailgunKnows(t *testing.T) {
	ana := Person{Vars: map[string]any{"list_unsubscribe": "https://blog.example/leave?k=1", "evil": "a\r\nBcc: b@c.d"}}
	if got := ana.Header("<%recipient.list_unsubscribe%>, <%tag_unsubscribe_email%>"); got != "<https://blog.example/leave?k=1>" {
		t.Errorf("header = %q", got)
	}
	if got := ana.Header("%recipient.evil%"); got != "a Bcc: b@c.d" {
		t.Errorf("header = %q", got)
	}
}
