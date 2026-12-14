package feature_test

import (
	"testing"

	emailpkg "app/email"
	"app/models"
)

func TestHTMLOnlyEmailsGetATextPart(t *testing.T) {
	html := `<html><head><title>Hi</title><style>p{color:red}</style></head><body>
		<h1>Spring&nbsp;sale</h1><p>Hi Ana,<br>everything is   20% off.</p>
		<ul><li>Shoes</li><li>Hats</li></ul>
		<p><a href="https://acme.io/shop">Shop now</a> or <a href="https://acme.io">https://acme.io</a></p>
		<img src="x.png" alt="Acme logo"></body></html>`

	want := "Spring sale\n\nHi Ana,\neverything is 20% off.\n\n- Shoes\n- Hats\n\nShop now (https://acme.io/shop) or https://acme.io\n\nAcme logo"
	if got := emailpkg.PlainText(html); got != want {
		t.Errorf("text =\n%q\nwant\n%q", got, want)
	}

	payload := models.Payload{HTML: &html}
	if text := payload.Outgoing().Text; text == nil || *text != want {
		t.Errorf("outgoing text = %v", text)
	}
}
