package aws

import (
	"bytes"
	"context"
	"crypto"
	"crypto/rsa"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"sync"

	"go.laravel.com/httpclient"
)

// SNSMessage is an HTTP/HTTPS message delivered by Amazon SNS.
type SNSMessage struct {
	Type             string `json:"Type"`
	MessageID        string `json:"MessageId"`
	Token            string `json:"Token,omitempty"`
	TopicARN         string `json:"TopicArn"`
	Subject          string `json:"Subject,omitempty"`
	Message          string `json:"Message"`
	Timestamp        string `json:"Timestamp"`
	SignatureVersion string `json:"SignatureVersion"`
	Signature        string `json:"Signature"`
	SigningCertURL   string `json:"SigningCertURL"`
	SubscribeURL     string `json:"SubscribeURL,omitempty"`
	UnsubscribeURL   string `json:"UnsubscribeURL,omitempty"`
}

// ParseSNSMessage decodes an SNS HTTP/HTTPS JSON body.
func ParseSNSMessage(raw []byte) (SNSMessage, error) {
	var msg SNSMessage
	if err := json.Unmarshal(raw, &msg); err != nil {
		return SNSMessage{}, err
	}
	if msg.Type == "" || msg.TopicARN == "" {
		return SNSMessage{}, errors.New("missing SNS Type or TopicArn")
	}

	return msg, nil
}

var snsHostPattern = regexp.MustCompile(`^sns\.[a-z0-9-]+\.amazonaws\.com(\.cn)?$`)

// ValidSNSURL reports whether rawURL is an HTTPS URL hosted on Amazon SNS itself.
func ValidSNSURL(rawURL string) bool {
	parsed, err := url.Parse(rawURL)
	if err != nil || parsed.Scheme != "https" || parsed.User != nil || parsed.Port() != "" {
		return false
	}

	return snsHostPattern.MatchString(parsed.Hostname())
}

var snsCertCache sync.Map // map[string]*x509.Certificate

// VerifySNSMessage verifies an SNS HTTP/HTTPS message signature against its AWS-hosted X.509 certificate.
func VerifySNSMessage(ctx context.Context, msg SNSMessage) error {
	if !ValidSNSURL(msg.SigningCertURL) || !strings.HasSuffix(msg.SigningCertURL, ".pem") {
		return errors.New("invalid SNS SigningCertURL")
	}
	cert, err := loadSNSCertificate(ctx, msg.SigningCertURL)
	if err != nil {
		return err
	}

	return VerifySNSMessageWithCert(msg, cert)
}

// VerifySNSMessageWithCert verifies an SNS message signature using a parsed X.509 certificate.
func VerifySNSMessageWithCert(msg SNSMessage, cert *x509.Certificate) error {
	pub, ok := cert.PublicKey.(*rsa.PublicKey)
	if !ok {
		return errors.New("SNS signing certificate is not RSA")
	}
	sig, err := base64.StdEncoding.DecodeString(msg.Signature)
	if err != nil {
		return fmt.Errorf("decode SNS signature: %w", err)
	}
	payload, err := snsSigningBytes(msg)
	if err != nil {
		return err
	}

	switch msg.SignatureVersion {
	case "1":
		digest := sha1.Sum(payload)
		return rsa.VerifyPKCS1v15(pub, crypto.SHA1, digest[:], sig)
	case "2":
		digest := sha256.Sum256(payload)
		return rsa.VerifyPKCS1v15(pub, crypto.SHA256, digest[:], sig)
	default:
		return fmt.Errorf("unsupported SNS SignatureVersion %q", msg.SignatureVersion)
	}
}

// ConfirmSNSSubscription confirms an SNS HTTPS subscription by fetching its SubscribeURL.
func ConfirmSNSSubscription(ctx context.Context, subscribeURL string) error {
	return fetchSNSURL(ctx, subscribeURL, "SubscribeURL")
}

// UnsubscribeSNS unsubscribes an SNS HTTPS endpoint by fetching the UnsubscribeURL carried on a notification.
func UnsubscribeSNS(ctx context.Context, unsubscribeURL string) error {
	return fetchSNSURL(ctx, unsubscribeURL, "UnsubscribeURL")
}

func fetchSNSURL(ctx context.Context, rawURL, field string) error {
	if !ValidSNSURL(rawURL) {
		return fmt.Errorf("invalid SNS %s", field)
	}
	_, err := httpclient.EnsureSuccessful().Get(ctx, rawURL)

	return err
}

func loadSNSCertificate(ctx context.Context, certURL string) (*x509.Certificate, error) {
	if cached, ok := snsCertCache.Load(certURL); ok {
		return cached.(*x509.Certificate), nil
	}
	resp, err := httpclient.EnsureSuccessful().Get(ctx, certURL)
	if err != nil {
		return nil, fmt.Errorf("fetch SNS certificate: %w", err)
	}
	block, _ := pem.Decode(resp.Body)
	if block == nil {
		return nil, errors.New("SNS signing certificate is not valid PEM")
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("parse SNS certificate: %w", err)
	}
	snsCertCache.Store(certURL, cert)

	return cert, nil
}

func snsSigningBytes(msg SNSMessage) ([]byte, error) {
	var buf bytes.Buffer
	write := func(key, value string) {
		buf.WriteString(key)
		buf.WriteByte('\n')
		buf.WriteString(value)
		buf.WriteByte('\n')
	}

	switch msg.Type {
	case "Notification":
		write("Message", msg.Message)
		write("MessageId", msg.MessageID)
		if msg.Subject != "" {
			write("Subject", msg.Subject)
		}
		write("Timestamp", msg.Timestamp)
		write("TopicArn", msg.TopicARN)
		write("Type", msg.Type)
	case "SubscriptionConfirmation", "UnsubscribeConfirmation":
		write("Message", msg.Message)
		write("MessageId", msg.MessageID)
		write("SubscribeURL", msg.SubscribeURL)
		write("Timestamp", msg.Timestamp)
		write("Token", msg.Token)
		write("TopicArn", msg.TopicARN)
		write("Type", msg.Type)
	default:
		return nil, fmt.Errorf("unsupported SNS message type %q", msg.Type)
	}

	return buf.Bytes(), nil
}
