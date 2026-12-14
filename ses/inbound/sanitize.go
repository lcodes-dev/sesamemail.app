package inbound

import (
	"encoding/json"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/microcosm-cc/bluemonday"

	"app/aws"
	"app/models"
)

// bodyLimit cuts longer bodies; the original stays in the bucket.
const bodyLimit = 1_000_000

type notification struct {
	Receipt struct {
		Recipients   []string
		SpamVerdict  verdict
		VirusVerdict verdict
		SpfVerdict   verdict
		DkimVerdict  verdict
		DmarcVerdict verdict
		Action       struct {
			BucketName string
			ObjectKey  string
		}
	}
}

type verdict struct{ Status string }

func (v verdict) failed() bool { return v.Status == "FAIL" }

// inboundReceipt is what SES says about one received email, read from its SNS envelope.
type inboundReceipt struct {
	snsMessageID string
	recipients   []string
	bucket       string
	key          string
	verdicts     models.Verdicts
}

// parseReceipt reads the receipt out of its envelope, or says why the email is dropped. Which workspace mail
// belongs to comes from Sesame's own records (topic, bucket, key prefix), never from the payload.
func parseReceipt(region *models.ConnectionRegion, message aws.QueueMessage) (inboundReceipt, string) {
	envelope, err := aws.ParseSNSEnvelope(message.Body)
	var received notification
	if err != nil || envelope.MessageID == "" || json.Unmarshal([]byte(envelope.Message), &received) != nil {
		return inboundReceipt{}, "inbound_malformed"
	}
	receipt := received.Receipt
	bucket, key := receipt.Action.BucketName, receipt.Action.ObjectKey
	if bucket == "" || key == "" {
		return inboundReceipt{}, "inbound_malformed"
	}
	if region.InboundTopicARN == nil || *region.InboundTopicARN != envelope.TopicARN ||
		region.InboundBucket == nil || *region.InboundBucket != bucket ||
		!strings.HasPrefix(key, region.WorkspaceID.String()+"/") {
		return inboundReceipt{}, "inbound_unregistered_source"
	}
	if receipt.VirusVerdict.failed() {
		return inboundReceipt{}, "inbound_virus"
	}

	return inboundReceipt{
		snsMessageID: envelope.MessageID,
		recipients:   receipt.Recipients,
		bucket:       bucket,
		key:          key,
		verdicts: models.Verdicts{
			Spf:   receipt.SpfVerdict.failed(),
			Dkim:  receipt.DkimVerdict.failed(),
			Dmarc: receipt.DmarcVerdict.failed(),
			Spam:  receipt.SpamVerdict.failed(),
		},
	}, ""
}

var confirmationCode = regexp.MustCompile(`\d{6,10}`)

// forwardConfirmationSenders are the addresses providers send forward confirmations from. Outlook and Microsoft 365
// forward without asking for one.
var forwardConfirmationSenders = []string{"forwarding-noreply@google.com"}

var policy = func() *bluemonday.Policy {
	policy := bluemonday.UGCPolicy()
	policy.AllowURLSchemes("http", "https", "mailto", "cid", "data")
	policy.AllowDataURIImages()
	policy.RequireNoReferrerOnLinks(true)
	policy.AllowStyling()

	return policy
}()

// Sanitize strips scripts and handlers from received HTML; the page itself holds remote images back until asked.
func Sanitize(html string) string {
	return policy.Sanitize(html)
}

func truncate(text string) string {
	if len(text) <= bodyLimit {
		return text
	}
	end := bodyLimit
	for end > 0 && !utf8.RuneStart(text[end]) {
		end--
	}

	return text[:end]
}
