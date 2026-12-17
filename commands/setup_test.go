package commands

import (
	"strings"
	"testing"
)

func TestUpsertEnvKeepsEveryOtherLine(t *testing.T) {
	contents := "APP_NAME=\"Sesame Mail\"\n# a comment\nexport APP_URL=http://old.example.com\n"

	got := upsertEnv(upsertEnv(contents, "APP_URL", "https://mail.example.com"), "DATABASE_URL", socketURL)

	want := "APP_NAME=\"Sesame Mail\"\n# a comment\nAPP_URL=https://mail.example.com\nDATABASE_URL=" + socketURL + "\n"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if upsertEnv("", "APP_ENV", "production") != "APP_ENV=production\n" {
		t.Error("an empty file gets just the line")
	}
}

func TestEnvValueReadsQuotedAndBareValues(t *testing.T) {
	contents := "APP_URL=\"https://mail.example.com\"\nDATABASE_URL=\nAPP_ENV = production\n"

	for name, want := range map[string]string{"APP_URL": "https://mail.example.com", "DATABASE_URL": "", "APP_ENV": "production", "MISSING": ""} {
		if got := envValue(contents, name); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
}

func TestHostOfAcceptsAURLOrADomain(t *testing.T) {
	for given, want := range map[string]string{
		"https://Mail.Example.com/":  "mail.example.com",
		"http://mail.example.com:80": "mail.example.com",
		" mail.example.com ":         "mail.example.com",
	} {
		if got := hostOf(given); got != want || !validDomain.MatchString(got) {
			t.Errorf("hostOf(%q) = %q", given, got)
		}
	}
	if validDomain.MatchString("localhost") || validDomain.MatchString("mail example.com") {
		t.Error("only full domain names are valid")
	}
}

func TestTheServiceRunsStartAsTheSesameUser(t *testing.T) {
	unit := serviceUnit("/opt/sesame")

	for _, line := range []string{"User=sesame", "WorkingDirectory=/opt/sesame", "ExecStart=/opt/sesame/sesame start", "Restart=always"} {
		if !strings.Contains(unit, line+"\n") {
			t.Errorf("unit has no %q:\n%s", line, unit)
		}
	}
}

func TestTheCaddyfileIsMarkedAsSetups(t *testing.T) {
	file := caddyfile("mail.example.com")

	if !strings.HasPrefix(file, managedMark+"\n") || !strings.Contains(file, "mail.example.com {\n\treverse_proxy 127.0.0.1:8000\n}") {
		t.Errorf("caddyfile = %q", file)
	}
}
