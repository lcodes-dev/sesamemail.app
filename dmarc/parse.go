// Package dmarc reads the reports mailbox providers send about who mails in a domain's name.
package dmarc

import (
	"archive/zip"
	"bytes"
	"compress/gzip"
	"encoding/xml"
	"errors"
	"io"
	"strings"
	"time"

	"app/dns"
	"app/email"
	"app/models"
)

// Reports are XML of a few KB. The limits stop a small file that unpacks into gigabytes.
const (
	largestReport = 20 << 20
	mostRows      = 5000
)

type feedback struct {
	Metadata struct {
		Organization string `xml:"org_name"`
		ReportID     string `xml:"report_id"`
		Range        struct {
			Begin int64 `xml:"begin"`
			End   int64 `xml:"end"`
		} `xml:"date_range"`
	} `xml:"report_metadata"`
	Policy struct {
		Domain string `xml:"domain"`
	} `xml:"policy_published"`
	Records []record `xml:"record"`
}

type record struct {
	Row struct {
		IP     string `xml:"source_ip"`
		Count  int64  `xml:"count"`
		Policy struct {
			DKIM string `xml:"dkim"`
			SPF  string `xml:"spf"`
		} `xml:"policy_evaluated"`
	} `xml:"row"`
	Results struct {
		DKIM []result `xml:"dkim"`
		SPF  []result `xml:"spf"`
	} `xml:"auth_results"`
}

type result struct {
	Domain string `xml:"domain"`
	Result string `xml:"result"`
}

var errNoReport = errors.New("the email has no DMARC report")

// Parse reads the report attached to an email: XML on its own, gzipped or zipped.
func Parse(message *email.Parsed) (models.DmarcReport, error) {
	for _, file := range message.Attachments {
		content, err := unpack(file.Body)
		if err != nil {
			continue
		}
		if report, err := read(content); err == nil {
			return report, nil
		}
	}

	return models.DmarcReport{}, errNoReport
}

func unpack(file []byte) ([]byte, error) {
	switch {
	case bytes.HasPrefix(file, []byte{0x1f, 0x8b}):
		unzipped, err := gzip.NewReader(bytes.NewReader(file))
		if err != nil {
			return nil, err
		}
		return limited(unzipped)
	case bytes.HasPrefix(file, []byte("PK")):
		archive, err := zip.NewReader(bytes.NewReader(file), int64(len(file)))
		if err != nil {
			return nil, err
		}
		for _, inside := range archive.File {
			if !strings.HasSuffix(strings.ToLower(inside.Name), ".xml") {
				continue
			}
			content, err := inside.Open()
			if err != nil {
				return nil, err
			}
			defer content.Close()
			return limited(content)
		}
		return nil, errNoReport
	}

	return file, nil
}

func limited(content io.Reader) ([]byte, error) {
	read, err := io.ReadAll(io.LimitReader(content, largestReport+1))
	if err == nil && len(read) > largestReport {
		return nil, errNoReport
	}

	return read, err
}

func read(content []byte) (models.DmarcReport, error) {
	var parsed feedback
	decoder := xml.NewDecoder(bytes.NewReader(content))
	decoder.CharsetReader = func(_ string, input io.Reader) (io.Reader, error) { return input, nil }
	if err := decoder.Decode(&parsed); err != nil {
		return models.DmarcReport{}, err
	}
	domain := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(parsed.Policy.Domain), "."))
	if domain == "" || parsed.Metadata.ReportID == "" || parsed.Metadata.Range.End == 0 {
		return models.DmarcReport{}, errNoReport
	}
	report := models.DmarcReport{
		Domain: clip(domain), Reporter: clip(parsed.Metadata.Organization), ReportID: clip(parsed.Metadata.ReportID),
		BeganAt: time.Unix(parsed.Metadata.Range.Begin, 0).UTC(), EndedAt: time.Unix(parsed.Metadata.Range.End, 0).UTC(),
	}
	report.Rows.V = []models.DmarcRow{}
	for _, record := range parsed.Records[:min(len(parsed.Records), mostRows)] {
		if record.Row.Count < 1 {
			continue
		}
		report.Rows.V = append(report.Rows.V, models.DmarcRow{
			Source: clip(sourceOf(record, domain)), IP: clip(strings.TrimSpace(record.Row.IP)), Count: record.Row.Count,
			Passed: passed(record.Row.Policy.DKIM) || passed(record.Row.Policy.SPF),
		})
	}

	return report, nil
}

func passed(result string) bool { return strings.EqualFold(strings.TrimSpace(result), "pass") }

// sourceOf names the service a server belongs to by the other domain it signs with or returns mail to. Services sign
// for themselves too, or use a return address of their own. Mail that shows neither goes by its IP.
func sourceOf(record record, domain string) string {
	own := dns.OrganizationalDomain(domain)
	for _, results := range [][]result{record.Results.DKIM, record.Results.SPF} {
		for _, result := range results {
			signer := dns.OrganizationalDomain(strings.ToLower(strings.TrimSpace(result.Domain)))
			if passed(result.Result) && signer != "" && signer != own {
				return signer
			}
		}
	}

	return strings.TrimSpace(record.Row.IP)
}

func clip(text string) string {
	runes := []rune(strings.ToValidUTF8(strings.TrimSpace(text), ""))

	return string(runes[:min(len(runes), 255)])
}
