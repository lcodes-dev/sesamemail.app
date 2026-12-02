use app::models::{ExpectedRecord, RecordPurpose};

fn record(purpose: RecordPurpose) -> ExpectedRecord {
    ExpectedRecord::for_domain("acme.io", "eu-west-1", &["abc".to_owned()], "dkim.amazonses.com")
        .into_iter()
        .find(|record| record.purpose == purpose)
        .unwrap()
}

#[test]
fn dkim_and_mx_must_match_exactly_but_ignore_case_and_the_trailing_dot() {
    let dkim = record(RecordPurpose::Dkim);
    assert_eq!(dkim.host, "abc._domainkey.acme.io");
    assert!(dkim.satisfied_by(&["ABC.dkim.amazonses.com.".to_owned()]));
    assert!(!dkim.satisfied_by(&["abc.dkim.example.com".to_owned()]));
    assert!(!dkim.satisfied_by(&[]));

    let mx = record(RecordPurpose::MailFromMx);
    assert!(mx.satisfied_by(&["10 feedback-smtp.eu-west-1.amazonses.com.".to_owned()]));
    assert!(!mx.satisfied_by(&["20 feedback-smtp.eu-west-1.amazonses.com".to_owned()]));
}

#[test]
fn spf_and_dmarc_accept_the_customers_own_policies() {
    let spf = record(RecordPurpose::MailFromSpf);
    assert!(spf.satisfied_by(&["v=spf1 include:_spf.google.com include:amazonses.com -all".to_owned()]));
    assert!(!spf.satisfied_by(&["v=spf1 include:_spf.google.com ~all".to_owned()]));

    let dmarc = record(RecordPurpose::Dmarc);
    assert!(dmarc.satisfied_by(&["v=DMARC1; p=none".to_owned()]));
    assert!(!dmarc.satisfied_by(&["google-site-verification=abc".to_owned()]));
    assert!(!dmarc.required());
}
