package actions

import (
	"slices"
	"testing"
)

func TestCompiledTemplateRendersRepeatedlyWithoutLeakingVars(t *testing.T) {
	text := "Plain {{ name }}"
	compiled, err := CompileTemplate(
		`{% set secret = "leak" %}Hi {{ first_name | default("friend") }}`,
		`<p>{{ name }} ({{ count }}){{ secret }}</p>`,
		&text,
	)
	if err != nil {
		t.Fatalf("CompileTemplate: %v", err)
	}

	first, err := compiled.Render(map[string]any{"first_name": "Ana", "name": "Ana <L>", "count": float64(3)})
	if err != nil {
		t.Fatalf("first Render: %v", err)
	}
	if first.Subject != "Hi Ana" || first.HTML != "<p>Ana &lt;L&gt; (3)</p>" || first.Text == nil || *first.Text != "Plain Ana <L>" {
		t.Errorf("first = %+v", first)
	}

	second, err := compiled.Render(map[string]any{"name": "Bob", "count": float64(10)})
	if err != nil {
		t.Fatalf("second Render: %v", err)
	}
	if second.Subject != "Hi friend" || second.HTML != "<p>Bob (10)</p>" || second.Text == nil || *second.Text != "Plain Bob" {
		t.Errorf("second = %+v", second)
	}
}

func TestImageSourcesUsesHTMLTokenizer(t *testing.T) {
	html := `
		<!-- <img src="http://commented.example/ignored.png"> -->
		<img src="http://cdn.acme.io/a.png">
		<img alt="x" data-src="http://ignored.example/x.png" src='https://localhost:8000/b.png'>
		<img src="https://cdn.acme.io/c.png">
		<img src="{{ logo }}">
		<IMG SRC=https://app.test/d.png>
		<img src="http://cdn.acme.io/a.png">
	`
	got := ImageSources(html)
	want := []string{
		"http://cdn.acme.io/a.png",
		"https://localhost:8000/b.png",
		"https://cdn.acme.io/c.png",
		"https://app.test/d.png",
	}
	if !slices.Equal(got, want) {
		t.Errorf("ImageSources = %q; want %q", got, want)
	}
}

func TestIsPublicHTTPS(t *testing.T) {
	for _, raw := range []string{"https://cdn.acme.io/a.png", "https://sesame.example.com"} {
		if !IsPublicHTTPS(raw) {
			t.Errorf("IsPublicHTTPS(%q) = false; want true", raw)
		}
	}
	for _, raw := range []string{
		"http://cdn.acme.io/a.png",
		"https://localhost:8000/b.png",
		"https://127.0.0.1/b.png",
		"https://[::1]/b.png",
		"https://app.test/d.png",
		"https://app.local/d.png",
		"https://svc.internal/d.png",
		"not a url",
	} {
		if IsPublicHTTPS(raw) {
			t.Errorf("IsPublicHTTPS(%q) = true; want false", raw)
		}
	}
}
