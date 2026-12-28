package website

import (
	"errors"
	"testing"
)

func TestCheckJudgesThePageTheWayAReviewerWould(t *testing.T) {
	privacy := `<footer><a href="/privacy">Privacy</a></footer>`
	cases := []struct {
		name string
		page Page
		err  error
		want Problem
	}{
		{"a real site", Page{URL: "https://www.acme.io/", Status: 200, Body: privacy}, nil, ""},
		{"down", Page{}, errors.New("refused"), Unreachable},
		{"an error page", Page{URL: "https://acme.io/", Status: 503, Body: privacy}, nil, Unreachable},
		{"a placeholder", Page{URL: "https://acme.io/", Status: 200, Body: "Coming soon!"}, nil, Placeholder},
		{"another domain", Page{URL: "https://acme.shop/", Status: 200, Body: privacy}, nil, OtherDomain},
		{"no privacy policy", Page{URL: "https://acme.io/", Status: 200, Body: "<h1>Acme</h1>"}, nil, NoPrivacy},
	}
	for _, c := range cases {
		if got := Check(c.page, c.err, "mail.acme.io"); got != c.want {
			t.Errorf("%s: Check = %q; want %q", c.name, got, c.want)
		}
	}
}
