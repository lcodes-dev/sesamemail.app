package models

import (
	"regexp"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// PlainText is a readable text version of an HTML email, for the text/plain part every email should carry: spam
// filters score HTML-only mail worse, and some people read text only. Links keep their address after their words.
func PlainText(source string) string {
	var out strings.Builder
	tokens := html.NewTokenizer(strings.NewReader(source))
	skipping := 0
	var href string
	var linkText strings.Builder

	write := func(text string) {
		if href != "" {
			linkText.WriteString(text)
		}
		out.WriteString(text)
	}

	for {
		switch tokens.Next() {
		case html.ErrorToken:
			return tidy(out.String())
		case html.TextToken:
			if skipping == 0 {
				write(html.UnescapeString(string(tokens.Text())))
			}
		case html.StartTagToken, html.SelfClosingTagToken:
			name, _ := tokens.TagName()
			tag := atom.Lookup(name)
			attributes := attributesOf(tokens)
			switch {
			case tag == atom.Head || tag == atom.Style || tag == atom.Script || tag == atom.Title:
				skipping++
			case skipping > 0:
			case tag == atom.Br:
				out.WriteString("\n")
			case tag == atom.Li:
				out.WriteString("\n- ")
			case tag == atom.Img && attributes["alt"] != "":
				write(attributes["alt"])
			case tag == atom.A:
				href = strings.TrimSpace(attributes["href"])
				linkText.Reset()
			case blocks[tag]:
				out.WriteString("\n\n")
			}
		case html.EndTagToken:
			name, _ := tokens.TagName()
			tag := atom.Lookup(name)
			switch {
			case tag == atom.Head || tag == atom.Style || tag == atom.Script || tag == atom.Title:
				skipping = max(skipping-1, 0)
			case skipping > 0:
			case tag == atom.A:
				if linked(href, linkText.String()) {
					out.WriteString(" (" + href + ")")
				}
				href = ""
			case blocks[tag]:
				out.WriteString("\n\n")
			}
		}
	}
}

var blocks = map[atom.Atom]bool{
	atom.P: true, atom.Div: true, atom.Table: true, atom.Tr: true, atom.Ul: true, atom.Ol: true, atom.Hr: true,
	atom.H1: true, atom.H2: true, atom.H3: true, atom.H4: true, atom.H5: true, atom.H6: true, atom.Blockquote: true,
	atom.Section: true, atom.Header: true, atom.Footer: true,
}

func attributesOf(tokens *html.Tokenizer) map[string]string {
	attributes := map[string]string{}
	for {
		key, value, more := tokens.TagAttr()
		if len(key) > 0 {
			attributes[string(key)] = string(value)
		}
		if !more {
			return attributes
		}
	}
}

// linked says whether a link's address is worth writing out: a real address its words don't already show.
func linked(href, text string) bool {
	return href != "" && !strings.HasPrefix(href, "#") && !strings.HasPrefix(href, "mailto:") &&
		!strings.Contains(strings.TrimSpace(text), href)
}

var (
	spaces     = regexp.MustCompile(`[ \t\r\f\v]+`)
	blankLines = regexp.MustCompile(`\n{3,}`)
)

func tidy(text string) string {
	lines := strings.Split(spaces.ReplaceAllString(text, " "), "\n")
	for i, line := range lines {
		lines[i] = strings.TrimSpace(line)
	}

	return strings.TrimSpace(blankLines.ReplaceAllString(strings.Join(lines, "\n"), "\n\n"))
}
