// Package email parses raw MIME messages and derives readable plain-text versions from HTML email bodies.
package email

import (
	"bytes"
	"cmp"
	"encoding/base64"
	"html"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/mail"
	"net/textproto"
	"net/url"
	"slices"
	"strings"
)

// Parsed is a received MIME message, read once: its headers, its text and HTML bodies, and every other part as an
// attachment.
type Parsed struct {
	Header      mail.Header
	Text        string
	HTML        string
	Attachments []Part
	leaves      int
}

// Part is a file in the message. Number is its place among all the message's parts, which stays the same however the
// parser sorts bodies from files.
type Part struct {
	Number      int
	Filename    string
	ContentType string
	ContentID   string
	Body        []byte
}

// Shown says whether the message's HTML shows the image in place.
func (p Part) Shown(html string) bool {
	return p.ContentID != "" && strings.HasPrefix(p.ContentType, "image/") &&
		(strings.Contains(html, "cid:"+p.ContentID) || strings.Contains(html, "cid:"+url.PathEscape(p.ContentID)))
}

// maxDepth is deeper than any real message nests its parts.
const maxDepth = 20

// Parse reads raw MIME. It returns false only when the headers can't be read at all.
func Parse(raw []byte) (*Parsed, bool) {
	message, err := mail.ReadMessage(bytes.NewReader(raw))
	if err != nil {
		return nil, false
	}
	cleanHeader(message.Header)
	parsed := &Parsed{Header: message.Header}
	found := parsed.walk(textproto.MIMEHeader(message.Header), message.Body, 0)
	parsed.Text, parsed.HTML = found.text, found.html

	return parsed, true
}

// body is what a part adds to the message itself, rather than to its files.
type body struct{ text, html string }

func (e *Parsed) walk(header textproto.MIMEHeader, content io.Reader, depth int) body {
	mediaType, params := parameters(header, "Content-Type")
	if !strings.Contains(mediaType, "/") {
		mediaType = "text/plain"
	}
	if strings.HasPrefix(mediaType, "multipart/") {
		var parts []body
		reader := multipart.NewReader(content, params["boundary"])
		for depth < maxDepth {
			part, err := reader.NextRawPart()
			if err != nil {
				break
			}
			parts = append(parts, e.walk(part.Header, part, depth+1))
		}
		if mediaType == "multipart/alternative" {
			return either(parts)
		}
		return joined(parts)
	}

	number := e.leaves
	e.leaves++
	decoded, _ := io.ReadAll(decodeMIME(header.Get("Content-Transfer-Encoding"), content))
	disposition, dispositionParams := parameters(header, "Content-Disposition")
	filename := cmp.Or(dispositionParams["filename"], params["name"])
	if disposition != "attachment" && filename == "" {
		switch mediaType {
		case "text/plain":
			return body{text: toUTF8(decoded, params["charset"])}
		case "text/html":
			return body{html: toUTF8(decoded, cmp.Or(params["charset"], charsetOf(decoded)))}
		}
	}
	e.Attachments = append(e.Attachments, Part{
		Number:      number,
		Filename:    cmp.Or(filename, nameFor(mediaType)),
		ContentType: mediaType,
		ContentID:   strings.Trim(strings.TrimSpace(header.Get("Content-Id")), "<>"),
		Body:        decoded,
	})

	return body{}
}

// either takes the first text and the first HTML of parts that say the same thing twice.
func either(parts []body) body {
	var chosen body
	for _, part := range parts {
		chosen.text = cmp.Or(chosen.text, part.text)
		chosen.html = cmp.Or(chosen.html, part.html)
	}

	return chosen
}

// joined puts the pieces of a message split around its files back together. A piece only one version has, such as a
// mailing list's plain text footer under an HTML email, is added to the other too.
func joined(parts []body) body {
	var hasText, hasHTML bool
	for _, part := range parts {
		hasText = hasText || part.text != ""
		hasHTML = hasHTML || part.html != ""
	}
	var texts, htmls []string
	for _, part := range parts {
		if part.text == "" && part.html != "" && hasText {
			part.text = PlainText(part.html)
		} else if part.html == "" && strings.TrimSpace(part.text) != "" && hasHTML {
			part.html = `<div style="white-space: pre-wrap">` + html.EscapeString(part.text) + "</div>"
		}
		if part.text != "" {
			texts = append(texts, part.text)
		}
		if part.html != "" {
			htmls = append(htmls, part.html)
		}
	}

	return body{text: strings.Join(texts, "\n"), html: strings.Join(htmls, "\n")}
}

// nameFor names a part that came without a filename after its type.
func nameFor(mediaType string) string {
	switch mediaType {
	case "message/rfc822":
		return "forwarded.eml"
	case "text/calendar":
		return "invite.ics"
	case "text/plain", "message/delivery-status":
		return "attachment.txt"
	case "text/html":
		return "attachment.html"
	case "image/jpeg":
		return "image.jpg"
	}
	kind, subtype, _ := strings.Cut(mediaType, "/")
	if kind == "image" {
		subtype, _, _ = strings.Cut(subtype, "+")
		return "image." + strings.TrimPrefix(subtype, "x-")
	}
	if extensions, _ := mime.ExtensionsByType(mediaType); len(extensions) > 0 {
		return "attachment" + extensions[0]
	}

	return "attachment"
}

func decodeMIME(encoding string, body io.Reader) io.Reader {
	switch strings.ToLower(strings.TrimSpace(encoding)) {
	case "base64":
		return base64.NewDecoder(base64.StdEncoding, &lineless{body})
	case "quoted-printable":
		return quotedprintable.NewReader(body)
	}

	return body
}

// lineless drops the line breaks base64 bodies are wrapped with.
type lineless struct{ r io.Reader }

func (l *lineless) Read(p []byte) (int, error) {
	n, err := l.r.Read(p)
	kept := 0
	for _, b := range p[:n] {
		if b != '\r' && b != '\n' {
			p[kept] = b
			kept++
		}
	}
	if kept == 0 && n > 0 && err == nil {
		return l.Read(p)
	}

	return kept, err
}

func (e *Parsed) Subject() string {
	return decodeWords(e.Header.Get("Subject"))
}

// From is the first sender, its address lowercased.
func (e *Parsed) From() (address string, name *string) {
	from := e.Addresses("From")
	if len(from) == 0 {
		return "", nil
	}
	if from[0].Name != "" {
		name = &from[0].Name
	}

	return strings.ToLower(from[0].Address), name
}

func (e *Parsed) Addresses(header string) []*mail.Address {
	parser := mail.AddressParser{WordDecoder: &headerWords}
	addresses, _ := parser.ParseList(e.Header.Get(header))
	for _, address := range addresses {
		address.Name, address.Address = clean(address.Name), clean(address.Address)
	}

	return addresses
}

func (e *Parsed) AddressStrings(header string) []string {
	addresses := []string{}
	for _, address := range e.Addresses(header) {
		addresses = append(addresses, strings.ToLower(address.Address))
	}

	return addresses
}

// IDs reads a Message-ID style header, without its angle brackets.
func (e *Parsed) IDs(header string) []string {
	var ids []string
	for _, field := range strings.Fields(e.Header.Get(header)) {
		if id := strings.Trim(field, "<>"); id != "" {
			ids = append(ids, id)
		}
	}

	return ids
}

// Automatic is mail a machine sent, which an automatic reply must never answer, or two auto-responders loop.
func (e *Parsed) Automatic() bool {
	header := func(name string) string { return strings.ToLower(strings.TrimSpace(e.Header.Get(name))) }
	from, _ := e.From()

	return header("Auto-Submitted") != "" && header("Auto-Submitted") != "no" ||
		slices.Contains([]string{"bulk", "list", "junk"}, header("Precedence")) ||
		e.Header.Get("List-Id") != "" ||
		slices.ContainsFunc([]string{"noreply", "no-reply", "mailer-daemon", "postmaster"}, func(marker string) bool {
			return strings.HasPrefix(from, marker)
		})
}
