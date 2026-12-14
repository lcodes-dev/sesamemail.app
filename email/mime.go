// Package email parses raw MIME messages and derives readable plain-text versions from HTML email bodies.
package email

import (
	"bytes"
	"cmp"
	"encoding/base64"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/mail"
	"slices"
	"strings"
)

// Parsed is a received MIME message, read once: its headers, first text and HTML bodies, and attachments.
type Parsed struct {
	Header      mail.Header
	Text        string
	HTML        string
	Attachments []Part
}

type Part struct {
	Filename    string
	ContentType string
	Body        []byte
}

var mimeWords = mime.WordDecoder{}

// Parse reads raw MIME. It returns false only when the headers can't be read at all.
func Parse(raw []byte) (*Parsed, bool) {
	message, err := mail.ReadMessage(bytes.NewReader(raw))
	if err != nil {
		return nil, false
	}
	parsed := &Parsed{Header: message.Header}
	parsed.walk(message.Header.Get("Content-Type"), message.Header.Get("Content-Transfer-Encoding"),
		message.Header.Get("Content-Disposition"), message.Body)

	return parsed, true
}

func (e *Parsed) walk(contentType, encoding, disposition string, body io.Reader) {
	mediaType, params, err := mime.ParseMediaType(contentType)
	if err != nil {
		mediaType = "text/plain"
	}

	if strings.HasPrefix(mediaType, "multipart/") {
		reader := multipart.NewReader(body, params["boundary"])
		for {
			part, err := reader.NextRawPart()
			if err != nil {
				return
			}
			e.walk(part.Header.Get("Content-Type"), part.Header.Get("Content-Transfer-Encoding"),
				part.Header.Get("Content-Disposition"), part)
		}
	}

	decoded, _ := io.ReadAll(decodeMIME(encoding, body))
	dispositionType, dispositionParams, _ := mime.ParseMediaType(disposition)
	filename := cmp.Or(dispositionParams["filename"], params["name"])
	switch {
	case dispositionType == "attachment" || filename != "" && !strings.HasPrefix(mediaType, "text/"):
		name, _ := mimeWords.DecodeHeader(cmp.Or(filename, "attachment"))
		e.Attachments = append(e.Attachments, Part{Filename: name, ContentType: mediaType, Body: decoded})
	case mediaType == "text/plain" && e.Text == "":
		e.Text = string(decoded)
	case mediaType == "text/html" && e.HTML == "":
		e.HTML = string(decoded)
	}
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
	subject, err := mimeWords.DecodeHeader(e.Header.Get("Subject"))
	if err != nil {
		return e.Header.Get("Subject")
	}

	return subject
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
	addresses, _ := e.Header.AddressList(header)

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
