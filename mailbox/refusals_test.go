package mailbox

import (
	"testing"

	"app/models"
)

func TestRefusalIn(t *testing.T) {
	for reply, want := range map[string]models.Refusal{
		"550 5.7.1 Unfortunately, messages from [54.240.1.1] weren't sent. Please contact your Internet service provider since part of their network is on our block list (S3150).": models.RefusedIP,
		"550 5.7.515 Access denied, sending domain acme.io does not meet the required authentication level.":                                                                        models.RefusedAuthentication,
		"421-4.7.28 Gmail has detected an unusual rate of unsolicited mail originating from your SPF domain":                                                                        models.RefusedPace,
		"550-5.7.26 Your email has been blocked because the sender is unauthenticated.":                                                                                             models.RefusedAuthentication,
		"550-5.7.1 [54.240.1.1 12] Our system has detected that this message is likely unsolicited mail.":                                                                           models.RefusedAsSpam,
		"554 5.7.1 Service unavailable; Client host [54.240.1.1] blocked using zen.spamhaus.org":                                                                                    models.RefusedIP,
		"421 4.7.0 [TSS04] Messages from 54.240.1.1 temporarily deferred due to unexpected volume or user complaints":                                                               models.RefusedPace,
		"550 5.1.1 The email account that you tried to reach does not exist.":                                                                                                       "",
		"smtp; 550 5.5.0 Requested action not taken: mailbox unavailable (S2017062302).":                                                                                            "",
		"552 5.2.2 The email account that you tried to reach is over quota":                                                                                                         "",
	} {
		if got := RefusalIn(reply); got != want {
			t.Errorf("RefusalIn(%q) = %q, want %q", reply, got, want)
		}
	}
}
