package real

import (
	"context"
	"errors"
	"net"
	"testing"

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
