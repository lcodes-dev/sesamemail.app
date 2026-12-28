package email

import (
	"io"
	"mime"
	"net/mail"
	"net/textproto"
	"strings"
	"unicode/utf8"

	"golang.org/x/net/html/charset"
	"golang.org/x/text/encoding/charmap"
)

// headerWords decodes =?charset?Q?…?= words in any charset a mail client may use.
var headerWords = mime.WordDecoder{
	CharsetReader: func(label string, input io.Reader) (io.Reader, error) {
		return charset.NewReaderLabel(label, input)
	},
}

// toUTF8 reads text in the charset it was declared in. PostgreSQL refuses text that isn't UTF-8 or has a NUL, so
// neither ever comes out of here: a byte that can't be read becomes �.
func toUTF8(body []byte, label string) string {
	// Clients that declare nothing, or plain ASCII, often send UTF-8 anyway.
	undeclared := label == "" || strings.EqualFold(label, "us-ascii")
	if encoding, _ := charset.Lookup(label); encoding != nil && (!undeclared || !utf8.Valid(body)) {
		if decoded, err := encoding.NewDecoder().Bytes(body); err == nil {
			body = decoded
		}
	} else if !utf8.Valid(body) {
		body, _ = charmap.Windows1252.NewDecoder().Bytes(body)
	}

	return clean(string(body))
}

// charsetOf is the charset an HTML body names in its own <meta>, for one whose part doesn't and that isn't UTF-8.
func charsetOf(html []byte) string {
	if utf8.Valid(html) {
		return ""
	}
	_, name, _ := charset.DetermineEncoding(html, "text/html")

	return name
}

func clean(text string) string {
	return strings.ReplaceAll(strings.ToValidUTF8(text, "�"), "\x00", "")
}

// cleanHeader makes every header readable text: some senders put raw 8-bit characters in them.
func cleanHeader(header mail.Header) {
	for _, values := range header {
		for i, value := range values {
			values[i] = toUTF8([]byte(value), "")
		}
	}
}

func decodeWords(value string) string {
	decoded, err := headerWords.DecodeHeader(value)
	if err != nil {
		return value
	}

	return clean(decoded)
}

// parameters reads a header such as Content-Type leniently: mail clients leave spaces unquoted and name files in
// charsets that mime.ParseMediaType gives up on.
func parameters(header textproto.MIMEHeader, name string) (value string, params map[string]string) {
	raw := toUTF8([]byte(header.Get(name)), "")
	pieces := splitParameters(raw)
	value = strings.ToLower(strings.TrimSpace(pieces[0]))
	params = map[string]string{}
	continued := map[string]*strings.Builder{}
	charsets := map[string]string{}
	for _, piece := range pieces[1:] {
		key, text, ok := strings.Cut(piece, "=")
		if !ok {
			continue
		}
		key, text = strings.ToLower(strings.TrimSpace(key)), unquote(strings.TrimSpace(text))
		base, section, extended := strings.Cut(key, "*")
		if !extended {
			params[key] = decodeWords(text)
			continue
		}

		// RFC 2231: name*=charset'language'text, split over name*0*, name*1… when long.
		encoded := section == "" || strings.HasSuffix(section, "*")
		first := section == "" || strings.TrimSuffix(section, "*") == "0"
		if first && encoded {
			if parts := strings.SplitN(text, "'", 3); len(parts) == 3 {
				charsets[base], text = parts[0], parts[2]
			}
		}
		if encoded {
			text = percentDecode(text)
		}
		if continued[base] == nil {
			continued[base] = &strings.Builder{}
		}
		continued[base].WriteString(text)
	}
	for base, text := range continued {
		params[base] = toUTF8([]byte(text.String()), charsets[base])
	}

	return value, params
}

// splitParameters splits at the semicolons outside quotes.
func splitParameters(raw string) []string {
	var pieces []string
	quoted, escaped, start := false, false, 0
	for i, char := range raw {
		switch {
		case escaped:
			escaped = false
		case char == '\\' && quoted:
			escaped = true
		case char == '"':
			quoted = !quoted
		case char == ';' && !quoted:
			pieces = append(pieces, raw[start:i])
			start = i + 1
		}
	}

	return append(pieces, raw[start:])
}

func unquote(text string) string {
	inner, ok := strings.CutPrefix(text, `"`)
	if !ok {
		return text
	}
	inner = strings.TrimSuffix(inner, `"`)

	return strings.NewReplacer(`\\`, `\`, `\"`, `"`).Replace(inner)
}

func percentDecode(text string) string {
	var out strings.Builder
	for i := 0; i < len(text); i++ {
		if text[i] == '%' && i+2 < len(text) {
			high, low := fromHex(text[i+1]), fromHex(text[i+2])
			if high >= 0 && low >= 0 {
				out.WriteByte(byte(high<<4 | low))
				i += 2
				continue
			}
		}
		out.WriteByte(text[i])
	}

	return out.String()
}

func fromHex(char byte) int {
	return strings.IndexByte("0123456789abcdef", char|0x20)
}
