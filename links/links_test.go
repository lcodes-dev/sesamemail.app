package links

import (
	"slices"
	"strings"
	"testing"
)

func TestTheLinksOfAnEmailAreFoundOnce(t *testing.T) {
	found := Extract(`<a href="https://acme.io/a">Read <b>more</b></a> <a href="https://acme.io/a">again</a>
		<a href="mailto:hi@acme.io">Mail</a> <a href="#top">Top</a> <img src="https://acme.io/x.png" alt="Us">`)

	want := []Link{{URL: "https://acme.io/a", Text: "Read more"}, {URL: "https://acme.io/x.png", Text: "Us", Image: true}}
	if !slices.Equal(found, want) {
		t.Errorf("found = %+v", found)
	}
}

func TestTagsGoOnTheWorkspacesOwnLinks(t *testing.T) {
	tags := Tags{Mode: AddMissing, Source: "newsletter", Medium: "email", Campaign: "spring"}
	all := "utm_source=newsletter&amp;utm_medium=email&amp;utm_campaign=spring"
	for source, want := range map[string]string{
		`<a href="https://acme.io">x</a>`:                 `<a href="https://acme.io?` + all + `">x</a>`,
		`<a class=b href='https://shop.acme.io/a?b=1#c'>`: `<a class=b href="https://shop.acme.io/a?b=1&amp;` + all + `#c">`,
		`<a href="https://acme.io/{{ slug }}?x={{ y }}">`: `<a href="https://acme.io/{{ slug }}?x={{ y }}&amp;` + all + `">`,
		`<a href="https://acme.io?utm_source=mine">`:      `<a href="https://acme.io?utm_source=mine&amp;utm_medium=email&amp;utm_campaign=spring">`,
		`<a href="https://other.io">`:                     `<a href="https://other.io">`,
		`<a href="https://notacme.io">`:                   `<a href="https://notacme.io">`,
		`<a href="{{ unsubscribe_url }}">Leave</a>`:       `<a href="{{ unsubscribe_url }}">Leave</a>`,
		`{% if a < b %}<img src="https://acme.io/x.png">`: `{% if a < b %}<img src="https://acme.io/x.png">`,
	} {
		if got := tags.Apply(source, []string{"acme.io"}); got != want {
			t.Errorf("tagging %s\n got %s\nwant %s", source, got, want)
		}
	}

	tags.Mode, tags.Everywhere, tags.Positions = Overwrite, true, true
	got := tags.Apply(`<a href="https://a.io?utm_source=x"><a href="https://b.io">`, nil)
	if strings.Contains(got, "utm_source=x") || !strings.Contains(got, "utm_content=link-2") {
		t.Errorf("got = %s", got)
	}
}
