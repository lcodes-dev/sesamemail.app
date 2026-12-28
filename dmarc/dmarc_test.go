package dmarc

import "testing"

func TestAnAddressJoinsTheOnesAPolicyHas(t *testing.T) {
	for policy, want := range map[string]string{
		"v=DMARC1; p=none":                                "v=DMARC1; p=none; rua=mailto:us@in.acme.io",
		"v=DMARC1; p=reject;":                             "v=DMARC1; p=reject; rua=mailto:us@in.acme.io",
		"v=DMARC1; p=none; rua=mailto:a@b.c; adkim=s":     "v=DMARC1; p=none; rua=mailto:a@b.c,mailto:us@in.acme.io; adkim=s",
		"v=DMARC1; p=none; rua=mailto:US@in.acme.io; x=y": "v=DMARC1; p=none; rua=mailto:US@in.acme.io; x=y",
	} {
		if got := WithAddress(policy, "us@in.acme.io"); got != want {
			t.Errorf("WithAddress(%q) = %q, want %q", policy, got, want)
		}
	}
}
