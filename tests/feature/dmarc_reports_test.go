package feature_test

import (
	"archive/zip"
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"fmt"
	"testing"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/model"

	"app/dmarc"
	"app/models"
	"app/ses/inbound"
	"app/tests"
)

const report = `<?xml version="1.0" encoding="UTF-8"?>
<feedback>
  <report_metadata><org_name>google.com</org_name><report_id>%s</report_id><date_range><begin>%d</begin><end>%d</end></date_range></report_metadata>
  <policy_published><domain>%s</domain><p>none</p></policy_published>
  <record>
    <row><source_ip>54.240.1.1</source_ip><count>90</count><policy_evaluated><disposition>none</disposition><dkim>pass</dkim><spf>pass</spf></policy_evaluated></row>
    <auth_results><dkim><domain>acme.io</domain><result>pass</result></dkim><dkim><domain>amazonses.com</domain><result>pass</result></dkim><spf><domain>bounce.acme.io</domain><result>pass</result></spf></auth_results>
  </record>
  <record>
    <row><source_ip>203.0.113.7</source_ip><count>10</count><policy_evaluated><disposition>none</disposition><dkim>fail</dkim><spf>fail</spf></policy_evaluated></row>
    <auth_results><spf><domain>acme.io</domain><result>fail</result></spf></auth_results>
  </record>
</feedback>`

func reportEmail(headers, filename string, file []byte) string {
	return "From: noreply-dmarc-support@google.com\r\nTo: dmarc-reports@in.acme.io\r\nSubject: Report\r\n" + headers +
		"MIME-Version: 1.0\r\nContent-Type: application/octet-stream; name=\"" + filename + "\"\r\nContent-Transfer-Encoding: base64\r\n\r\n" +
		base64.StdEncoding.EncodeToString(file) + "\r\n"
}

func gzipped(text string) []byte {
	var out bytes.Buffer
	writer := gzip.NewWriter(&out)
	must(writer.Write([]byte(text)))
	check(writer.Close())

	return out.Bytes()
}

func zipped(text string) []byte {
	var out bytes.Buffer
	archive := zip.NewWriter(&out)
	must(must(archive.Create("report.xml")).Write([]byte(text)))
	check(archive.Close())

	return out.Bytes()
}

func TestDMARCReportsShowWhoSendsForADomain(t *testing.T) {
	client := tests.New(t)
	owner, workspace := tests.Member(client, models.Owner)
	receivingInbox(client, &workspace)
	fake := tests.FakeAWS(client)
	end := client.Now().Unix()
	about := func(id, domain string) string { return fmt.Sprintf(report, id, end-86400, end, domain) }

	fake.ReceiveEmail("eu-west-1", "dmarc-reports@in.acme.io", reportEmail("", "a.xml.gz", gzipped(about("1", "acme.io"))))
	fake.ReceiveEmail("eu-west-1", "dmarc-reports@in.acme.io", reportEmail("", "a.xml.gz", gzipped(about("1", "acme.io"))))
	fake.ReceiveEmail("eu-west-1", "dmarc-reports@in.acme.io", reportEmail("", "b.zip", zipped(about("2", "acme.io"))))
	fake.ReceiveEmail("eu-west-1", "dmarc-reports@in.acme.io", reportEmail("", "c.xml", []byte(about("3", "other.example"))))
	fake.ReceiveEmail("eu-west-1", "dmarc-reports@in.acme.io", reportEmail("X-Fake-Dmarc-Fail: yes\r\n", "d.xml", []byte(about("4", "acme.io"))))
	deliverInbound(client)

	if stored := must(model.Query[models.DmarcReport]().Count(client.Context())); stored != 2 {
		t.Fatalf("stored %d reports", stored)
	}
	if len(conversations(client)) != 0 {
		t.Error("a report opened a conversation")
	}
	domains := must(dmarc.DomainsOf(client.Context(), &workspace))
	if len(domains) != 1 || domains[0].Total != 200 || domains[0].Passed != 180 || domains[0].Address != "dmarc-reports@in.acme.io" {
		t.Fatalf("domains = %+v", domains)
	}
	if sources := domains[0].Sources; len(sources) != 2 || !sources[0].Sesame || sources[1].Name != "203.0.113.7" || sources[1].Passed != 0 {
		t.Errorf("sources = %+v", sources)
	}
	client.ActingAs(&owner).Get("/w/" + workspace.Slug + "/deliverability").AssertOK()
}

func TestDMARCReportsAreRecoveredFromS3(t *testing.T) {
	client := tests.New(t)
	_, workspace := tests.Member(client, models.Owner)
	receivingInbox(client, &workspace)
	ctx := client.Context()
	fake := tests.FakeAWS(client)
	end := client.Now().Unix()
	raw := "Received: from mx.google.com by inbound-smtp.eu-west-1.amazonaws.com with SMTP id r\r\n for dmarc-reports@in.acme.io;\r\n Mon, 1 Dec 2025 10:00:00 +0000 (UTC)\r\n" +
		reportEmail("", "missed.xml.gz", gzipped(fmt.Sprintf(report, "missed-1", end-86400, end, "acme.io")))
	if _, ok := fake.StoreEmail("eu-west-1", "dmarc-reports@in.acme.io", raw, date.Now(ctx).Add(-2*time.Hour)); !ok {
		t.Fatal("no receipt rule for dmarc-reports")
	}

	check(inbound.RecoverMissed(ctx))

	if stored := must(model.Query[models.DmarcReport]().Count(ctx)); stored != 1 {
		t.Fatalf("stored %d reports; want 1", stored)
	}
}
