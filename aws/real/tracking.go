package real

import (
	"context"

	awssdk "github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/acm"
	acmtypes "github.com/aws/aws-sdk-go-v2/service/acm/types"
	"github.com/aws/aws-sdk-go-v2/service/cloudfront"
	cftypes "github.com/aws/aws-sdk-go-v2/service/cloudfront/types"
	"github.com/aws/aws-sdk-go-v2/service/sesv2"
	sestypes "github.com/aws/aws-sdk-go-v2/service/sesv2/types"

	"app/aws"
	"app/outbound"
)

const (
	// certificateRegion is the only one CloudFront takes certificates from.
	certificateRegion = "us-east-1"
	// CloudFront's own policies: keep nothing, and pass on everything the reader sent, Host included, which SES needs.
	cachingDisabled = "4135ea2d-6df8-44a3-9df3-4b5a84be39ad"
	allViewer       = "216adef6-5c7f-47e4-b989-5492eafa07d3"
)

func (a *AWS) acm(ctx context.Context, target aws.Target) (*acm.Client, error) {
	cfg, err := a.config(ctx, target)
	cfg.Region = certificateRegion

	return acm.NewFromConfig(cfg), err
}

func (a *AWS) RequestCertificate(ctx context.Context, target aws.Target, host, token string) (string, error) {
	client, err := a.acm(ctx, target)
	if err != nil {
		return "", err
	}
	out, err := client.RequestCertificate(ctx, &acm.RequestCertificateInput{
		DomainName: &host, IdempotencyToken: &token, ValidationMethod: acmtypes.ValidationMethodDns,
	})
	if err != nil {
		return "", failure("acm:RequestCertificate", err)
	}

	return awssdk.ToString(out.CertificateArn), nil
}

func (a *AWS) Certificate(ctx context.Context, target aws.Target, arn string) (aws.Certificate, error) {
	client, err := a.acm(ctx, target)
	if err != nil {
		return aws.Certificate{}, err
	}
	out, err := client.DescribeCertificate(ctx, &acm.DescribeCertificateInput{CertificateArn: &arn})
	if err != nil {
		return aws.Certificate{}, failure("acm:DescribeCertificate", err)
	}
	certificate := aws.Certificate{
		Issued: out.Certificate.Status == acmtypes.CertificateStatusIssued,
		Failed: out.Certificate.Status == acmtypes.CertificateStatusFailed ||
			out.Certificate.Status == acmtypes.CertificateStatusValidationTimedOut,
	}
	for _, option := range out.Certificate.DomainValidationOptions {
		if record := option.ResourceRecord; record != nil {
			certificate.Host, certificate.Value = awssdk.ToString(record.Name), awssdk.ToString(record.Value)
		}
	}

	return certificate, nil
}

func (a *AWS) CreateTrackingDistribution(ctx context.Context, target aws.Target, host, certificateARN, token string) (aws.Distribution, error) {
	cfg, err := a.config(ctx, target)
	if err != nil {
		return aws.Distribution{}, err
	}
	origin := "ses-tracking"
	server := "r." + target.Region + ".awstrack.me"
	methods := []cftypes.Method{cftypes.MethodGet, cftypes.MethodHead}
	out, err := cloudfront.NewFromConfig(cfg).CreateDistribution(ctx, &cloudfront.CreateDistributionInput{
		DistributionConfig: &cftypes.DistributionConfig{
			CallerReference: &token,
			Comment:         new("Sesame: tracked links for " + host),
			Enabled:         new(true),
			HttpVersion:     cftypes.HttpVersionHttp2and3,
			IsIPV6Enabled:   new(true),
			Aliases:         &cftypes.Aliases{Quantity: new(int32(1)), Items: []string{host}},
			Origins: &cftypes.Origins{Quantity: new(int32(1)), Items: []cftypes.Origin{{
				Id: &origin, DomainName: &server,
				CustomOriginConfig: &cftypes.CustomOriginConfig{
					HTTPPort: new(int32(80)), HTTPSPort: new(int32(443)),
					OriginProtocolPolicy: cftypes.OriginProtocolPolicyHttpsOnly,
					OriginSslProtocols:   &cftypes.OriginSslProtocols{Quantity: new(int32(1)), Items: []cftypes.SslProtocol{cftypes.SslProtocolTLSv12}},
				},
			}}},
			DefaultCacheBehavior: &cftypes.DefaultCacheBehavior{
				TargetOriginId:        &origin,
				ViewerProtocolPolicy:  cftypes.ViewerProtocolPolicyRedirectToHttps,
				AllowedMethods:        &cftypes.AllowedMethods{Quantity: new(int32(2)), Items: methods},
				CachePolicyId:         new(cachingDisabled),
				OriginRequestPolicyId: new(allViewer),
			},
			ViewerCertificate: &cftypes.ViewerCertificate{
				ACMCertificateArn: &certificateARN, SSLSupportMethod: cftypes.SSLSupportMethodSniOnly,
				MinimumProtocolVersion: cftypes.MinimumProtocolVersionTLSv122021,
			},
		},
	})
	if err != nil {
		return aws.Distribution{}, failure("cloudfront:CreateDistribution", err)
	}

	return aws.Distribution{ID: awssdk.ToString(out.Distribution.Id), Host: awssdk.ToString(out.Distribution.DomainName)}, nil
}

// AnswersTracking asks for the file SES documents for this check. A host that can't be reached yet isn't an error.
func (a *AWS) AnswersTracking(ctx context.Context, target aws.Target, host string) (bool, error) {
	res, err := outbound.Client(false).Head(ctx, "https://"+host+"/favicon.ico")
	if err != nil {
		return false, ctx.Err()
	}

	return res.Header.Get("x-amz-ses-region") == target.Region && res.Header.Get("x-amz-ses-request-protocol") == "https", nil
}

func (a *AWS) PutTracking(ctx context.Context, target aws.Target, configurationSet, host string) error {
	client, err := a.ses(ctx, target)
	if err != nil {
		return err
	}
	input := &sesv2.PutConfigurationSetTrackingOptionsInput{ConfigurationSetName: &configurationSet}
	if host != "" {
		input.CustomRedirectDomain = &host
		input.HttpsPolicy = sestypes.HttpsPolicyRequire
	}
	if _, err := client.PutConfigurationSetTrackingOptions(ctx, input); err != nil {
		return failure("ses:PutConfigurationSetTrackingOptions", err)
	}

	return nil
}
