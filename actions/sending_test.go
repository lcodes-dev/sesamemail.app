package actions

import "testing"

func TestBareEmailAddress(t *testing.T) {
	valid := map[string]string{
		"hello@acme.io":                      "hello@acme.io",
		"Hello@ACME.io":                      "hello@acme.io",
		"Acme <hello@acme.io>":               "hello@acme.io",
		`"Acme, Inc." <Team+Ops@Acme.io>`:    "team+ops@acme.io",
		"  Support <support@sub.acme.co.uk>": "support@sub.acme.co.uk",
	}
	for input, want := range valid {
		got, err := bareEmailAddress(input)
		if err != nil || got != want {
			t.Errorf("bareEmailAddress(%q) = %q, %v; want %q, nil", input, got, err, want)
		}
	}

	invalid := []string{
		"",
		"not-an-email",
		"user@localhost",
		"a b@acme.io",
		"a@acme.io, b@acme.io",
		"Acme <missing-close@acme.io",
	}
	for _, input := range invalid {
		if got, err := bareEmailAddress(input); err == nil {
			t.Errorf("bareEmailAddress(%q) = %q, nil; want error", input, got)
		}
	}
}
