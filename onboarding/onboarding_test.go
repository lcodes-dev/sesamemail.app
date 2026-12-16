package onboarding

import (
	"encoding/json"
	"testing"

	"app/aws"
)

func TestRequestFromValidatesAWSResponseURL(t *testing.T) {
	wrap := func(responseURL string) aws.SNSMessage {
		inner, _ := json.Marshal(map[string]any{
			"RequestType": "Create",
			"ResponseURL": responseURL,
			"StackId":     "arn:aws:cloudformation:us-east-1:123456789012:stack/Sesame/abc",
		})

		return aws.SNSMessage{
			Type:      "Notification",
			MessageID: "sns-1",
			TopicARN:  "arn:aws:sns:us-east-1:123456789012:sesame-onboarding",
			Message:   string(inner),
		}
	}

	valid := "https://cloudformation-custom-resource-response-useast1.s3.amazonaws.com/answer"
	if _, ok := requestFrom(wrap(valid)); !ok {
		t.Errorf("requestFrom(%q) = false; want true", valid)
	}

	for _, bad := range []string{
		"http://cloudformation.s3.amazonaws.com/answer",
		"https://evil.example.com/amazonaws.com",
		"https://evil.example.com#.amazonaws.com",
		"https://evil.example.com@s3.amazonaws.com",
		"https://s3.amazonaws.com:8443/answer",
		"https://.amazonaws.com/answer",
	} {
		if _, ok := requestFrom(wrap(bad)); ok {
			t.Errorf("requestFrom(%q) = true; want false", bad)
		}
	}
}
