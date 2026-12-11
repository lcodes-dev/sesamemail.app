package real

import (
	"context"
	"errors"
	"net"
	"testing"

	"github.com/aws/smithy-go"

	"app/aws"
)

func TestOnlyAFailureToConnectCountsAsNeverSent(t *testing.T) {
	refused := &net.OpError{Op: "dial", Net: "tcp", Err: errors.New("connection refused")}
	if !neverReached(refused) {
		t.Error("a refused connection should count as never sent")
	}
	if !neverReached(&net.DNSError{Err: "no such host", Name: "email.eu-west-1.amazonaws.com"}) {
		t.Error("a failed lookup should count as never sent")
	}

	readTimeout := &net.OpError{Op: "read", Net: "tcp", Err: context.DeadlineExceeded}
	if neverReached(readTimeout) {
		t.Error("a request that timed out may have reached SES")
	}
	if kind := outcome(readTimeout).Kind; kind != aws.TimedOut {
		t.Errorf("outcome = %v", kind)
	}
}

func TestAnAccountWideRefusalBlocksTheRegion(t *testing.T) {
	cases := map[string]struct {
		err  error
		want aws.SendOutcomeKind
	}{
		"quota":     {&smithy.GenericAPIError{Code: "ThrottlingException", Message: "Daily message quota exceeded."}, aws.Blocked},
		"quota v2":  {&smithy.GenericAPIError{Code: "LimitExceededException", Message: "Daily message quota exceeded."}, aws.Blocked},
		"paused":    {&smithy.GenericAPIError{Code: "SendingPausedException", Message: "Sending paused"}, aws.Blocked},
		"suspended": {&smithy.GenericAPIError{Code: "AccountSuspendedException", Message: "Suspended"}, aws.Blocked},
		"rate":      {&smithy.GenericAPIError{Code: "TooManyRequestsException", Message: "Maximum sending rate exceeded."}, aws.Throttled},
		"rejected":  {&smithy.GenericAPIError{Code: "MessageRejected", Message: "Email address is not verified."}, aws.Rejected},
	}
	for name, c := range cases {
		if got := outcome(c.err).Kind; got != c.want {
			t.Errorf("%s: outcome = %s, want %s", name, got, c.want)
		}
	}
}
