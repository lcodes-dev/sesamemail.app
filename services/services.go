package services

import (
	"context"
	"errors"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/config"

	"app/services/aws"
	"app/services/aws/fake"
	"app/services/dns"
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
	SaasEnabled     bool
	AwsRegion       string
	AwsDriver       string
	AllowFakeAws    bool
	SesRegions      []string
	AllowStaticKeys bool

	AdminEmail     string
	AdminPassword  string
	AdminWorkspace string
}

// New builds the services. throttle guards SES control-plane calls; it comes from the caller because it reads
// policy parameters, which live in models.
func New(env *config.Env, app *laravel.App, throttle func(ctx context.Context, target aws.Target) error) Services {
	s := Services{
		Sesame: Sesame{
			SaasEnabled:     env.Bool("SAAS_ENABLED", false),
			AwsRegion:       env.String("AWS_REGION", "eu-west-1"),
			AwsDriver:       env.String("AWS_DRIVER", "real"),
			AllowFakeAws:    env.Bool("ALLOW_FAKE_AWS", false),
			SesRegions:      env.List("SES_REGIONS"),
			AllowStaticKeys: env.Bool("ALLOW_STATIC_KEYS", true),
			AdminEmail:      env.String("ADMIN_EMAIL", ""),
			AdminPassword:   env.String("ADMIN_PASSWORD", ""),
			AdminWorkspace:  env.String("ADMIN_WORKSPACE", ""),
		},
		DNS: dns.System{},
		Creem: Creem{
			Enabled:        env.String("BILLING", "") == "creem",
			APIKey:         env.String("CREEM_API_KEY", ""),
			WebhookSecret:  env.String("CREEM_WEBHOOK_SECRET", ""),
			TestMode:       env.Bool("CREEM_TEST_MODE", false),
			OwnAWSProduct:  env.String("CREEM_PRODUCT_OWN_AWS", ""),
			ManagedProduct: env.String("CREEM_PRODUCT_MANAGED", ""),
			MeterEvent:     env.String("CREEM_METER_EVENT", "emails_sent"),
			IncludedEmails: env.Int("CREEM_INCLUDED_EMAILS", 1000),
		},
	}

	switch environment := app.Config().App.Env; {
	case s.Sesame.AwsDriver != "fake":
		s.awsErr = errors.New("the real AWS driver isn't available yet; set AWS_DRIVER=fake")
	case !s.Sesame.AllowFakeAws && environment != "local" && environment != "testing":
		s.awsErr = errors.New("AWS_DRIVER=fake only runs in the local and testing environments; set ALLOW_FAKE_AWS=true to use it anyway")
	default:
		driver := fake.New(s.Sesame.AwsRegion, throttle)
		s.aws, s.DNS = driver, driver
	}

	return s
}

// Creem is billing through Creem. It's off unless BILLING=creem, so a self-hosted install sends without any of it.
type Creem struct {
	Enabled        bool
	APIKey         string
	WebhookSecret  string
	TestMode       bool
	OwnAWSProduct  string
	ManagedProduct string
	MeterEvent     string
	IncludedEmails int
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
