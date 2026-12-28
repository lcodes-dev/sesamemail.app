package mailbox

import (
	"regexp"

	"app/models"
)

// refusals are the replies that say why a provider refused or delayed an email, the most specific first. They come from
// the providers' own docs: Microsoft's S3150/S3140 and 5.7.515, Gmail's 4.7.28 and 5.7.26. The rest are the words
// block lists and spam filters use.
var refusals = []struct {
	reply *regexp.Regexp
	why   models.Refusal
}{
	{regexp.MustCompile(`(?i)5\.1\.1\b|user unknown|no such user|does not exist|mailbox unavailable|unknown recipient`), ""},
	{regexp.MustCompile(`(?i)S3140|S3150|5\.7\.60[67]|5\.7\.511|part of their network is on our block list`), models.RefusedIP},
	{regexp.MustCompile(`(?i)5\.7\.515|[45]\.7\.2[67]\b|5\.7\.30\b|5\.7\.40\b|unauthenticated|DMARC|SPF.{0,20}(fail|check)|DKIM.{0,20}fail`), models.RefusedAuthentication},
	{regexp.MustCompile(`(?i)[45]\.7\.28\b|S77[57]|rate limit|too many (messages|connections)|unusual rate|TSS04|TSS0[89]`), models.RefusedPace},
	{regexp.MustCompile(`(?i)block ?list|black ?list|blocked using|listed (at|by|in|on)\b|spamhaus|barracuda|spamcop|\[IP\].{0,20}blocked|TSS1[01]`), models.RefusedIP},
	{regexp.MustCompile(`(?i)spam|\bPH01\b|junk|unsolicited|reputation|5\.7\.1\b|policy`), models.RefusedAsSpam},
}

// RefusalIn reads why a provider refused an email from its reply, or "" when it's about the address or says nothing.
func RefusalIn(reply string) models.Refusal {
	for _, known := range refusals {
		if known.reply.MatchString(reply) {
			return known.why
		}
	}

	return ""
}
