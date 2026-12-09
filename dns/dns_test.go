package dns

import "testing"

func record(purpose Purpose) Record {
	for _, record := range Expected("acme.io", "eu-west-1", []string{"abc"}, "dkim.amazonses.com") {
		if record.Purpose == purpose {
			return record
		}
	}
	panic("no " + string(purpose) + " record")
}

func TestDkimAndMxMustMatchExactlyButIgnoreCaseAndTheTrailingDot(t *testing.T) {
	dkim := record(Dkim)
	if dkim.Host != "abc._domainkey.acme.io" {
		t.Errorf("host = %s", dkim.Host)
	}
	if !dkim.SatisfiedBy([]string{"ABC.dkim.amazonses.com."}) || dkim.SatisfiedBy([]string{"abc.dkim.example.com"}) || dkim.SatisfiedBy(nil) {
		t.Error("DKIM matched the wrong answers")
	}

	mx := record(MailFromMx)
	if !mx.SatisfiedBy([]string{"10 feedback-smtp.eu-west-1.amazonses.com."}) || mx.SatisfiedBy([]string{"20 feedback-smtp.eu-west-1.amazonses.com"}) {
		t.Error("MX matched the wrong answers")
	}
}

func TestSpfAndDmarcAcceptTheCustomersOwnPolicies(t *testing.T) {
	spf := record(MailFromSpf)
	if !spf.SatisfiedBy([]string{"v=spf1 include:_spf.google.com include:amazonses.com -all"}) || spf.SatisfiedBy([]string{"v=spf1 include:_spf.google.com ~all"}) {
		t.Error("SPF matched the wrong answers")
	}

	dmarc := record(Dmarc)
	if !dmarc.SatisfiedBy([]string{"v=DMARC1; p=none"}) || dmarc.SatisfiedBy([]string{"google-site-verification=abc"}) {
		t.Error("DMARC matched the wrong answers")
	}
}
