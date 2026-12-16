package aws

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"math/big"
	"testing"
	"time"
)

func TestValidSNSURL(t *testing.T) {
	valid := []string{
		"https://sns.eu-central-1.amazonaws.com/SimpleNotificationService-abc.pem",
		"https://sns.us-east-1.amazonaws.com/?Action=ConfirmSubscription&TopicArn=arn",
		"https://sns.cn-north-1.amazonaws.com.cn/cert.pem",
	}
	for _, u := range valid {
		if !ValidSNSURL(u) {
			t.Errorf("ValidSNSURL(%q) = false; want true", u)
		}
	}

	invalid := []string{
		"http://sns.eu-central-1.amazonaws.com/cert.pem",
		"https://evil.example.com/sns.eu-central-1.amazonaws.com/cert.pem",
		"https://sns.eu-central-1.amazonaws.com.evil.com/cert.pem",
		"https://user@sns.eu-central-1.amazonaws.com/cert.pem",
		"https://sns.eu-central-1.amazonaws.com:8443/cert.pem",
	}
	for _, u := range invalid {
		if ValidSNSURL(u) {
			t.Errorf("ValidSNSURL(%q) = true; want false", u)
		}
	}
}

func TestVerifySNSMessageWithCert(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "sns.amazonaws.com"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}

	sign := func(msg *SNSMessage, version string) {
		msg.SignatureVersion = version
		payload, err := snsSigningBytes(*msg)
		if err != nil {
			t.Fatal(err)
		}
		var sig []byte
		if version == "1" {
			h := sha1.Sum(payload)
			sig, err = rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA1, h[:])
		} else {
			h := sha256.Sum256(payload)
			sig, err = rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, h[:])
		}
		if err != nil {
			t.Fatal(err)
		}
		msg.Signature = base64.StdEncoding.EncodeToString(sig)
	}

	notif := SNSMessage{
		Type:      "Notification",
		MessageID: "msg-1",
		TopicARN:  "arn:aws:sns:eu-central-1:123456789012:sesame-events",
		Message:   `{"eventType":"Delivery"}`,
		Timestamp: "2026-12-16T12:00:00.000Z",
	}
	sign(&notif, "1")
	if err := VerifySNSMessageWithCert(notif, cert); err != nil {
		t.Errorf("v1 notification failed: %v", err)
	}

	sign(&notif, "2")
	if err := VerifySNSMessageWithCert(notif, cert); err != nil {
		t.Errorf("v2 notification failed: %v", err)
	}

	tampered := notif
	tampered.Message = `{"eventType":"Bounce"}`
	if err := VerifySNSMessageWithCert(tampered, cert); err == nil {
		t.Error("expected tampered notification to fail verification")
	}

	confirm := SNSMessage{
		Type:         "SubscriptionConfirmation",
		MessageID:    "msg-2",
		Token:        "tok-123",
		TopicARN:     "arn:aws:sns:eu-central-1:123456789012:sesame-events",
		Message:      "You have chosen to subscribe",
		SubscribeURL: "https://sns.eu-central-1.amazonaws.com/?Action=ConfirmSubscription",
		Timestamp:    "2026-12-16T12:00:00.000Z",
	}
	sign(&confirm, "2")
	if err := VerifySNSMessageWithCert(confirm, cert); err != nil {
		t.Errorf("subscription confirmation failed: %v", err)
	}
}
