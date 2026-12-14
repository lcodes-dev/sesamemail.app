package real

import (
	"context"
	"errors"
	"net"
	"testing"

	awssdk "github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/smithy-go"
	"uuid"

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

func TestProviderCacheKeysByRegionAndEvictsOlderVersions(t *testing.T) {
	connID := uuid.NewV7()
	version := int32(1)
	driver := &AWS{
		providers: map[connectionKey]awssdk.CredentialsProvider{},
		credentials: func(_ context.Context, _ uuid.UUID) (aws.Credentials, error) {
			return aws.Credentials{
				Version:         version,
				AccessKeyID:     "AKIAEXAMPLE",
				SecretAccessKey: "secret",
			}, nil
		},
	}

	ctx := t.Context()
	if _, err := driver.provider(ctx, aws.Target{Connection: connID, Region: "eu-west-1"}); err != nil {
		t.Fatal(err)
	}
	if _, err := driver.provider(ctx, aws.Target{Connection: connID, Region: "us-east-1"}); err != nil {
		t.Fatal(err)
	}
	if got := len(driver.providers); got != 2 {
		t.Fatalf("providers = %d, want 2 (one per region)", got)
	}

	version = 2
	if _, err := driver.provider(ctx, aws.Target{Connection: connID, Region: "eu-west-1"}); err != nil {
		t.Fatal(err)
	}
	if got := len(driver.providers); got != 1 {
		t.Fatalf("providers after rotation = %d, want 1 (older versions evicted)", got)
	}
	if _, ok := driver.providers[connectionKey{connID, 2, "eu-west-1"}]; !ok {
		t.Errorf("missing rotated provider entry in %v", driver.providers)
	}
}
