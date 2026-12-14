package aws

import "testing"

func TestParseSNSEnvelopeUnwrapsNotificationFields(t *testing.T) {
	raw := `{"MessageId":"msg-1","TopicArn":"arn:aws:sns:eu-west-1:123456789012:sesame-events","Message":"{\"eventType\":\"Delivery\"}"}`

	envelope, err := ParseSNSEnvelope(raw)
	if err != nil {
		t.Fatalf("ParseSNSEnvelope: %v", err)
	}
	if envelope.MessageID != "msg-1" || envelope.TopicARN != "arn:aws:sns:eu-west-1:123456789012:sesame-events" || envelope.Message != `{"eventType":"Delivery"}` {
		t.Errorf("envelope = %+v", envelope)
	}
}

func TestParseSNSEnvelopeRejectsMalformedJSON(t *testing.T) {
	if _, err := ParseSNSEnvelope("{not-json"); err == nil {
		t.Error("expected error for malformed JSON")
	}
}
