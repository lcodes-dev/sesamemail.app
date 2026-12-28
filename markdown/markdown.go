// Package markdown turns an email written in Markdown into the HTML that's sent, inside the workspace's layout.
package markdown

import (
	"bytes"
	"cmp"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// Layout is how every Markdown email of a workspace looks around its text.
type Layout struct {
	LogoURL string `json:"logo_url"`
	// LogoSize is small, medium or large, and LogoAlign left or center. Medium and left when empty.
	LogoSize  string `json:"logo_size"`
	LogoAlign string `json:"logo_align"`
	// Color is for buttons and links.
	Color string `json:"color"`
	// Footer is the small print, such as the sender's postal address.
	Footer string `json:"footer"`
}

const (
	DefaultColor = "#1d4ed8"
	fonts        = "font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',Roboto,Helvetica,Arial,sans-serif"
	buttonTitle  = "sesame-button"
)

var (
	converter = goldmark.New(goldmark.WithExtensions(extension.Strikethrough, extension.Linkify))
	jinja     = regexp.MustCompile(`(?s)\{\{.*?\}\}|\{%.*?%\}`)
	kept      = regexp.MustCompile(`SESAMEJINJA(\d+)END`)
	// anywhere and atTheStart are the characters that mean something in Markdown, inside a line and at the start of one.
	anywhere   = regexp.MustCompile("[\\\\`*_{}\\[\\]<>~|&]")
	atTheStart = regexp.MustCompile(`^(\d*)([#+=.)-])`)
	sized      = regexp.MustCompile(`!\[([^\]]*)\]\{\.(small|medium)\}\(([^)\s]*)\)`)
	buttons    = regexp.MustCompile(`\[([^\]]+)\]\{\.button\}\(([^)\s]*)\)`)
)

// widths are what images made smaller take, by the title that marks them. Others are as wide as the text at most.
var widths = map[string]string{"sesame-small": "160", "sesame-medium": "320"}

var logoHeights = map[string]string{"small": "28", "medium": "40", "large": "64"}

// styles are inline because email clients drop stylesheets.
var styles = map[atom.Atom]string{
	atom.H1:         "margin:0 0 16px;font-size:26px;line-height:1.25",
	atom.H2:         "margin:28px 0 12px;font-size:20px;line-height:1.3",
	atom.H3:         "margin:24px 0 8px;font-size:17px;line-height:1.35",
	atom.P:          "margin:0 0 16px",
	atom.Ul:         "margin:0 0 16px;padding-left:24px",
	atom.Ol:         "margin:0 0 16px;padding-left:24px",
	atom.Li:         "margin:0 0 6px",
	atom.Img:        "display:block;max-width:100%;height:auto;border:0;border-radius:6px",
	atom.Blockquote: "margin:0 0 16px;padding:2px 0 2px 16px;border-left:3px solid #d1d5db;color:#4b5563",
	atom.Pre:        "margin:0 0 16px;padding:12px;background:#f3f4f6;border-radius:6px;white-space:pre-wrap;font-size:14px",
	atom.Code:       "font-family:ui-monospace,Menlo,Consolas,monospace;font-size:14px",
	atom.Hr:         "margin:24px 0;border:0;border-top:1px solid #e5e7eb",
}

// HTML is the whole email. Jinja tags come through untouched, and HTML in the source is left out. A marketing email
// ends with the links to leave the list and change preferences.
func HTML(source string, layout Layout, marketing bool) (string, error) {
	var tags []string
	keep := func(tag string) string {
		tags = append(tags, tag)

		return "SESAMEJINJA" + strconv.Itoa(len(tags)-1) + "END"
	}
	source = jinja.ReplaceAllStringFunc(source, keep)
	source = titled(source)

	color := cmp.Or(layout.Color, DefaultColor)
	var converted bytes.Buffer
	if err := converter.Convert([]byte(source), &converted); err != nil {
		return "", err
	}
	body, err := styled(converted.String(), color)
	if err != nil {
		return "", err
	}
	footer := ""
	for line := range strings.Lines(jinja.ReplaceAllStringFunc(strings.TrimSpace(layout.Footer), keep)) {
		footer += html.EscapeString(strings.TrimSpace(line)) + "<br>\n"
	}

	// Every tag of the author's is kept aside by now, so a brace left over is text, perhaps somebody else's.
	literal := func(part string) string { return strings.ReplaceAll(part, "{", "&#123;") }
	page := around(literal(body), literal(footer), literal(logoOf(layout)), marketing)

	return putBack(page, tags), nil
}

// Editable is the source as plain HTML for an editor that shows it formatted. Buttons are links titled sesame-button,
// and smaller images are titled sesame-small or sesame-medium.
func Editable(source string) (string, error) {
	var tags []string
	source = jinja.ReplaceAllStringFunc(source, func(tag string) string {
		tags = append(tags, html.EscapeString(tag))

		return "SESAMEJINJA" + strconv.Itoa(len(tags)-1) + "END"
	})
	source = titled(source)
	var converted bytes.Buffer
	if err := converter.Convert([]byte(source), &converted); err != nil {
		return "", err
	}

	return putBack(converted.String(), tags), nil
}

// titled marks buttons and sized images with a title, which Markdown has a place for.
func titled(source string) string {
	source = sized.ReplaceAllString(source, `![$1]($3 "sesame-$2")`)

	return buttons.ReplaceAllString(source, `[$1]($2 "`+buttonTitle+`")`)
}

// putBack restores the Jinja tags that were kept aside.
func putBack(page string, tags []string) string {
	return kept.ReplaceAllStringFunc(page, func(token string) string {
		at, err := strconv.Atoi(kept.FindStringSubmatch(token)[1])
		if err != nil || at >= len(tags) {
			return token
		}

		return tags[at]
	})
}

func styled(source, color string) (string, error) {
	nodes, err := html.ParseFragment(strings.NewReader(source), &html.Node{Type: html.ElementNode, Data: "body", DataAtom: atom.Body})
	if err != nil {
		return "", err
	}
	var out strings.Builder
	for _, top := range nodes {
		if top.Type == html.CommentNode {
			continue
		}
		if tag, alone := onlyTag(top); alone {
			out.WriteString(tag + "\n")
			continue
		}
		style(top, color)
		for node := range top.Descendants() {
			style(node, color)
		}
		if err := html.Render(&out, top); err != nil {
			return "", err
		}
	}

	return out.String(), nil
}

// onlyTag finds a paragraph that's nothing but one Jinja tag, such as {% if %} on a line of its own.
func onlyTag(node *html.Node) (string, bool) {
	if node.DataAtom != atom.P || node.FirstChild == nil || node.FirstChild != node.LastChild || node.FirstChild.Type != html.TextNode {
		return "", false
	}
	text := strings.TrimSpace(node.FirstChild.Data)

	return text, kept.FindString(text) == text && text != ""
}

func style(node *html.Node, color string) {
	if node.Type != html.ElementNode {
		return
	}
	value := styles[node.DataAtom]
	if node.DataAtom == atom.A {
		value = "color:" + color
		for i, attribute := range node.Attr {
			if attribute.Key == "title" && attribute.Val == buttonTitle {
				value = "display:inline-block;padding:12px 20px;border-radius:6px;background:" + color + ";color:#ffffff;font-weight:600;text-decoration:none"
				node.Attr = append(node.Attr[:i], node.Attr[i+1:]...)
				break
			}
		}
	}
	if node.DataAtom == atom.Img {
		for i, attribute := range node.Attr {
			// Outlook goes by the attribute.
			if width := widths[attribute.Val]; attribute.Key == "title" && width != "" {
				value = "width:" + width + "px;" + value
				node.Attr[i] = html.Attribute{Key: "width", Val: width}
			}
		}
	}
	if value != "" {
		node.Attr = append(node.Attr, html.Attribute{Key: "style", Val: value})
	}
}

func logoOf(layout Layout) string {
	if layout.LogoURL == "" {
		return ""
	}
	height := cmp.Or(logoHeights[layout.LogoSize], logoHeights["medium"])
	margin := "0 0 24px"
	if layout.LogoAlign == "center" {
		margin = "0 auto 24px"
	}

	return fmt.Sprintf(`<img src="%s" alt="" height="%s" style="display:block;height:%spx;width:auto;max-width:100%%;object-fit:contain;border:0;margin:%s">`+"\n",
		html.EscapeString(layout.LogoURL), height, height, margin)
}

func around(body, footer, header string, marketing bool) string {
	if marketing {
		footer += `<a href="{{ unsubscribe_url }}" style="color:#6b7280">Unsubscribe</a> · <a href="{{ preferences_url }}" style="color:#6b7280">Email preferences</a>`
	}
	if footer != "" {
		footer = `<tr><td style="padding:20px 32px;font-size:13px;line-height:1.6;color:#6b7280;` + fonts + `">` + "\n" + footer + "\n</td></tr>\n"
	}

	return `<!DOCTYPE html>
<html>
<head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"></head>
<body style="margin:0;padding:0;background:#f5f5f4">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="background:#f5f5f4"><tr><td align="center" style="padding:24px 12px">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="max-width:600px;text-align:left">
<tr><td style="padding:32px;background:#ffffff;border-radius:8px;font-size:16px;line-height:1.6;color:#1f2937;` + fonts + `">
` + header + body + `</td></tr>
` + footer + `</table>
</td></tr></table>
</body>
</html>
`
}

// Escape makes text from somewhere else read as written: neither Markdown nor Jinja takes any of it for markup.
func Escape(text string) string {
	text = anywhere.ReplaceAllString(strings.Join(strings.Fields(text), " "), `\$0`)

	return atTheStart.ReplaceAllString(text, `$1\$2`)
}
