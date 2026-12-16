package aws

import "testing"

func TestParseSNSMessageUnwrapsNotificationFields(t *testing.T) {
	raw := []byte(`{"Type":"Notification","MessageId":"msg-1","TopicArn":"arn:aws:sns:eu-west-1:123456789012:sesame-events","Message":"{\"eventType\":\"Delivery\"}"}`)

	envelope, err := ParseSNSMessage(raw)
	if err != nil {
		t.Fatalf("ParseSNSMessage: %v", err)
	}
	if envelope.MessageID != "msg-1" || envelope.TopicARN != "arn:aws:sns:eu-west-1:123456789012:sesame-events" || envelope.Message != `{"eventType":"Delivery"}` {
		t.Errorf("envelope = %+v", envelope)
	}
}

func TestParseSNSMessageRejectsMalformedJSON(t *testing.T) {
	if _, err := ParseSNSMessage([]byte("{not-json")); err == nil {
		t.Error("expected error for malformed JSON")
	}
}
