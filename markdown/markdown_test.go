package markdown

import (
	"strings"
	"testing"
)

func render(t *testing.T, source string) string {
	t.Helper()
	page, err := HTML(source, Layout{Color: "#ff0000", Footer: "Acme, 1 Main St", LogoURL: "https://acme.example/logo.png"}, true)
	if err != nil {
		t.Fatal(err)
	}

	return page
}

func TestMarkdownBecomesStyledHTMLInTheLayout(t *testing.T) {
	page := render(t, "# Hello\n\nSome **bold** text.\n\n[Read it]{.button}(https://acme.example/a)\n\n- one\n")

	for _, want := range []string{
		"Hello</h1>", "<strong>bold</strong>", `<a href="https://acme.example/a" style="display:inline-block`, "background:#ff0000", "Read it</a>",
		"one</li>", "Acme, 1 Main St", "https://acme.example/logo.png", `href="{{ unsubscribe_url }}"`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("no %q in\n%s", want, page)
		}
	}
}

func TestJinjaSurvives(t *testing.T) {
	page := render(t, "Hi {{ first_name | default(\"there\") }},\n\n{% if plan == \"pro\" %}\n\nThanks\n\n{% endif %}\n\n[Go](https://acme.example/?u={{ user_id }})")

	for _, want := range []string{`Hi {{ first_name | default("there") }},`, "\n{% if plan == \"pro\" %}\n", "\n{% endif %}\n", `href="https://acme.example/?u={{ user_id }}"`} {
		if !strings.Contains(page, want) {
			t.Errorf("no %q in\n%s", want, page)
		}
	}
}

func TestUnsafeMarkupStaysOut(t *testing.T) {
	page := render(t, "<script>alert(1)</script>\n\n[x](javascript:alert(1)) <b onclick=x>y</b>")

	if strings.Contains(page, "script") || strings.Contains(page, "onclick") {
		t.Errorf("page = %s", page)
	}
}

func TestEscapedTextStartsNoBlock(t *testing.T) {
	for _, text := range []string{"1. One", "# One", "- One", "> One", "+ One", "--- One"} {
		if page := render(t, Escape(text)); strings.Contains(page, "<li") || strings.Contains(page, "<h1") || strings.Contains(page, "<blockquote") {
			t.Errorf("%q made a block", text)
		}
	}
}

func TestEscapedTextIsNeitherMarkdownNorJinja(t *testing.T) {
	page := render(t, Escape("*Not bold* {{{ email }} {% if %} [a](b) # & <i>"))

	if !strings.Contains(page, "*Not bold* &#123;&#123;&#123; email }} &#123;% if %} [a](b) # &amp; &lt;i&gt;") {
		t.Errorf("page = %s", page)
	}
}

func TestImagesKeepTheirSize(t *testing.T) {
	page := render(t, "![A cat]{.small}(https://acme.example/cat.png)\n\n![A dog](https://acme.example/dog.png)")
	if !strings.Contains(page, `cat.png" alt="A cat" width="160" style="width:160px;`) || strings.Contains(page, `dog.png" alt="A dog" width`) {
		t.Errorf("page = %s", page)
	}
	editable, err := Editable("![A cat]{.small}(https://acme.example/cat.png)")
	if err != nil || !strings.Contains(editable, `title="sesame-small"`) {
		t.Errorf("editable = %s, %v", editable, err)
	}
}
