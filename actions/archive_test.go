package actions

import (
	"strings"
	"testing"
)

func TestReaderLinksLeaveNoSeparatorsBehind(t *testing.T) {
	link := `<a href="` + nobodysLink + `">x</a>`
	for source, want := range map[string]string{
		"<p>" + link + " · " + link + "</p>":                       "<p></p>",
		"<p>Acme Ltd | " + link + "</p>":                           "<p>Acme Ltd</p>",
		"<p>Acme Ltd · " + link + " · Rome</p>":                    "<p>Acme Ltd · Rome</p>",
		"<p>" + link + ` · <a href="https://acme.io">Site</a></p>`: `<p><a href="https://acme.io">Site</a></p>`,
	} {
		got, err := withoutReaderLinks(source)
		if err != nil || !strings.Contains(got, "<body>"+want+"</body>") {
			t.Errorf("%s became %s, %v", source, got, err)
		}
	}
}
