package fake

import (
	"context"

	"app/aws"
	"app/dns"
)

const distributionHost = "d111111abcdef8.cloudfront.net"

func (f *AWS) RequestCertificate(ctx context.Context, target aws.Target, host, _ string) (string, error) {
	if err := f.call(ctx, "acm:RequestCertificate", target); err != nil {
		return "", err
	}

	return "arn:aws:acm:us-east-1:" + AccountID + ":certificate/" + host, nil
}

// Certificate is issued once the test, or the demo, has published its record.
func (f *AWS) Certificate(ctx context.Context, target aws.Target, arn string) (aws.Certificate, error) {
	if err := f.call(ctx, "acm:DescribeCertificate", target); err != nil {
		return aws.Certificate{}, err
	}
	host := arn[len("arn:aws:acm:us-east-1:"+AccountID+":certificate/"):]
	certificate := aws.Certificate{Host: "_c0ffee." + host, Value: "_decaf.acm-validations.aws"}
	certificate.Issued = f.points(certificate.Host, certificate.Value)

	return certificate, nil
}

func (f *AWS) CreateTrackingDistribution(ctx context.Context, target aws.Target, _, _, token string) (aws.Distribution, error) {
	if err := f.call(ctx, "cloudfront:CreateDistribution", target); err != nil {
		return aws.Distribution{}, err
	}

	return aws.Distribution{ID: token, Host: distributionHost}, nil
}

func (f *AWS) AnswersTracking(_ context.Context, _ aws.Target, host string) (bool, error) {
	return f.points(host, distributionHost), nil
}

func (f *AWS) PutTracking(ctx context.Context, target aws.Target, configurationSet, host string) error {
	if err := f.call(ctx, "ses:PutConfigurationSetTrackingOptions", target); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.trackedAt[key{target.Region, configurationSet}] = host

	return nil
}

// TracksAt is the domain the configuration set's tracked links go through, or "" for Amazon's own.
func (f *AWS) TracksAt(region, configurationSet string) string {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.trackedAt[key{region, configurationSet}]
}

func (f *AWS) points(host, value string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	answers := f.published[key{string(dns.CNAME), host}]

	return len(answers) > 0 && answers[len(answers)-1] == value
}
