package services

import (
	"context"
	"errors"
	"fmt"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"uuid"

	"app/aws"
	"app/aws/fake"
	"app/aws/real"
	"app/dns"
)

type Services struct {
	Sesame Sesame
	DNS    dns.Resolver
	Creem  Creem

	aws    aws.Driver
	awsErr error
}

// Sesame holds the settings that shape how this installation runs.
type Sesame struct {
	SaasEnabled bool
	AwsRegion   string
	// AwsProfile names a profile in ~/.aws for the server's own credentials; empty, the SDK's usual chain finds them.
	AwsProfile      string
	AwsDriver       string
	AllowFakeAws    bool
	SesRegions      []string
	AllowStaticKeys bool
	// AwsTemplateBucket is where aws:publish-template puts the template that quick-create links open.
	AwsTemplateBucket string
	// AwsOnboardingRegion is where every stack launches: IAM is global, and the stack reports to a topic there.
	AwsOnboardingRegion string

	AdminEmail     string
	AdminPassword  string
	AdminWorkspace string
}

// New builds the services. throttle guards SES control-plane calls and credentials looks up how a connection signs
// in; both come from the caller because they read models.
func New(
	env *config.Env,
	app *laravel.App,
	throttle func(ctx context.Context, target aws.Target) error,
	credentials func(ctx context.Context, connection uuid.UUID) (aws.Credentials, error),
) Services {
	s := Services{
		Sesame: Sesame{
			SaasEnabled:         env.Bool("SAAS_ENABLED", false),
			AwsRegion:           env.String("AWS_REGION", "eu-west-1"),
			AwsProfile:          env.String("AWS_PROFILE", ""),
			AwsDriver:           env.String("AWS_DRIVER", "real"),
			AllowFakeAws:        env.Bool("ALLOW_FAKE_AWS", false),
			SesRegions:          env.List("SES_REGIONS"),
			AllowStaticKeys:     env.Bool("ALLOW_STATIC_KEYS", true),
			AwsTemplateBucket:   env.String("AWS_TEMPLATE_BUCKET", ""),
			AwsOnboardingRegion: env.String("AWS_ONBOARDING_REGION", "us-east-1"),
			AdminEmail:          env.String("ADMIN_EMAIL", ""),
			AdminPassword:       env.String("ADMIN_PASSWORD", ""),
			AdminWorkspace:      env.String("ADMIN_WORKSPACE", ""),
		},
		DNS: dns.System{},
		Creem: Creem{
			Enabled:       env.String("BILLING", "") == "creem",
			APIKey:        env.String("CREEM_API_KEY", ""),
			WebhookSecret: env.String("CREEM_WEBHOOK_SECRET", ""),
			TestMode:      env.Bool("CREEM_TEST_MODE", false),
			Products:      env.String("CREEM_PRODUCTS", ""),
		},
	}

	switch environment := app.Config().App.Env; {
	case s.Sesame.AwsDriver != "fake":
		driver, err := real.New(context.Background(), s.Sesame.AwsProfile, throttle, credentials)
		s.aws, s.awsErr = driver, err
	case !s.Sesame.AllowFakeAws && environment != config.Local && environment != config.Testing:
		s.awsErr = errors.New("AWS_DRIVER=fake only runs in the local and testing environments; set ALLOW_FAKE_AWS=true to use it anyway")
	default:
		driver := fake.New(s.Sesame.AwsRegion, throttle)
		s.aws, s.DNS = driver, driver
	}

	return s
}

// Creem is billing through Creem. It's off unless BILLING=creem, so a self-hosted install sends without any of it.
type Creem struct {
	Enabled       bool
	APIKey        string
	WebhookSecret string
	TestMode      bool
	// Products holds each plan and interval's product, as "send_monthly=prod_…,send_yearly=prod_…,…".
	Products string
}

func (c Creem) BaseURL() string {
	if c.TestMode {
		return "https://test-api.creem.io"
	}

	return "https://api.creem.io"
}

// AWS is the driver AWS_DRIVER picks. It fails rather than the app refusing to boot, so migrate still runs.
func (s *Services) AWS() (aws.Driver, error) {
	return s.aws, s.awsErr
}

func From(ctx context.Context) *Services {
	return laravel.ServicesOf[*Services](ctx)
}

// TemplateBucketURL is the template bucket's address, or "" when templates aren't published.
func (s Sesame) TemplateBucketURL() string {
	if s.AwsTemplateBucket == "" {
		return ""
	}

	return fmt.Sprintf("https://%s.s3.%s.amazonaws.com", s.AwsTemplateBucket, s.AwsOnboardingRegion)
}

// OfferedRegions are the SES regions workspaces may use: SES_REGIONS, or the home region alone.
func (s Sesame) OfferedRegions() []string {
	var regions []string
	for _, region := range s.SesRegions {
		if region = strings.TrimSpace(region); region != "" {
			regions = append(regions, region)
		}
	}
	if len(regions) == 0 {
		return []string{s.AwsRegion}
	}

	return regions
}
