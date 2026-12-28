package services

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/httpclient"
	"uuid"

	"app/aws"
	"app/aws/fake"
	"app/aws/limiter"
	"app/aws/real"
	"app/dns"
	"app/models"
	"app/outbound"
	"app/website"
)

type Services struct {
	Sesame   Sesame
	DNS      dns.Resolver
	Websites website.Fetcher
	// Outbound reaches addresses people type, such as webhook endpoints and links in emails.
	Outbound        *httpclient.Client
	Creem           Creem
	SendMessageJob  func(messageID uuid.UUID) any
	FeedCampaignJob func(campaignID uuid.UUID) any

	aws    aws.Driver
	awsErr error
}

// Sesame holds the settings that shape how this installation runs.
type Sesame struct {
	SaasEnabled bool
	AwsRegion   string
	// AwsKeys are the server's own credentials (SESAME_AWS_ACCESS_KEY_ID, SESAME_AWS_SECRET_ACCESS_KEY). They're kept
	// out of the standard AWS_* names because those would override the credentials a host such as Laravel Cloud
	// gives the SDK for its own services, like the managed queue.
	AwsKeys aws.Credentials
	// AwsProfile names a profile in ~/.aws for the server's own credentials when AwsKeys are empty; with neither, the
	// SDK's usual chain finds them.
	AwsProfile      string
	AwsDriver       string
	AllowFakeAws    bool
	AllowStaticKeys bool
	// AwsTemplateBucket is where aws:publish-template puts the template that quick-create links open.
	AwsTemplateBucket string
	// AwsOnboardingTopic names the SNS topic customers' stacks report to, so installations sharing an AWS account
	// and region don't receive each other's callbacks.
	AwsOnboardingTopic string

	AdminEmail     string
	AdminPassword  string
	AdminWorkspace string

	// NewsletterList is the name of the list, in the platform's own workspace, that the public site's newsletter form
	// and users' product-news consent feed.
	NewsletterList string
	// NewsletterFrom is the address the newsletter list sends from.
	NewsletterFrom string
	// SupportEmail is an optional support address shown as a mailto link in the user menu.
	SupportEmail string

	// AllowPrivateURLs lets webhooks, link checks and feeds reach private addresses, for a self-hosted install whose
	// own systems are the ones to reach.
	AllowPrivateURLs bool

	// TurnstileSiteKey and TurnstileSecretKey turn on Cloudflare Turnstile's bot check on the sign-up form.
	TurnstileSiteKey   string
	TurnstileSecretKey string

	// TrackingDomains lets workspaces put tracked links on their own domain. It adds CloudFront and certificate
	// permissions to the role customers create, so it's off until an installation wants them.
	TrackingDomains bool

	// BlogNewsletters makes campaigns from a blog's posts. It's off until it has been tried more.
	BlogNewsletters bool

	// SpamhausKey is a Data Query Service key, without which Spamhaus isn't among the block lists checked.
	SpamhausKey string

	// GoogleClientID and GoogleClientSecret let workspaces connect Google Postmaster Tools.
	GoogleClientID     string
	GoogleClientSecret string
}

// TurnstileOn says the sign-up form shows and checks Turnstile. It takes both keys: with only the site key the check
// would show but never be enforced, and with only the secret every sign-up would fail a check it was never shown.
func (s Sesame) TurnstileOn() bool {
	return s.TurnstileSiteKey != "" && s.TurnstileSecretKey != ""
}

// DefaultOnboardingTopic names the topic customers' stacks report to, in Sesame's own account, unless
// AWS_ONBOARDING_TOPIC names another: installations that share an AWS account and region need a topic each.
const DefaultOnboardingTopic = "sesame-onboarding"

// New builds the application's services from environment settings.
func New(env *config.Env, app *laravel.App) Services {
	s := Services{
		Sesame: Sesame{
			SaasEnabled: env.Bool("SAAS_ENABLED", false),
			AwsRegion:   env.String("AWS_REGION", "eu-west-1"),
			AwsKeys: aws.Credentials{
				AccessKeyID:     env.String("SESAME_AWS_ACCESS_KEY_ID", ""),
				SecretAccessKey: env.String("SESAME_AWS_SECRET_ACCESS_KEY", ""),
			},
			AwsProfile:         env.String("AWS_PROFILE", ""),
			AwsDriver:          env.String("AWS_DRIVER", "real"),
			AllowFakeAws:       env.Bool("ALLOW_FAKE_AWS", false),
			AllowStaticKeys:    env.Bool("ALLOW_STATIC_KEYS", true),
			AwsTemplateBucket:  env.String("AWS_TEMPLATE_BUCKET", ""),
			AwsOnboardingTopic: env.String("AWS_ONBOARDING_TOPIC", DefaultOnboardingTopic),
			AdminEmail:         env.String("ADMIN_EMAIL", ""),
			AdminPassword:      env.String("ADMIN_PASSWORD", ""),
			AdminWorkspace:     env.String("ADMIN_WORKSPACE", ""),
			NewsletterList:     env.String("SESAME_NEWSLETTER_LIST", "Sesame Mail Newsletter"),
			NewsletterFrom:     env.String("SESAME_NEWSLETTER_FROM", "contact@sesamemail.app"),
			SupportEmail:       strings.TrimSpace(env.String("SUPPORT_EMAIL", "")),
			AllowPrivateURLs:   env.Bool("SESAME_ALLOW_PRIVATE_URLS", false),
			TurnstileSiteKey:   env.String("TURNSTILE_SITE_KEY", ""),
			TurnstileSecretKey: env.String("TURNSTILE_SECRET_KEY", ""),
			TrackingDomains:    env.Bool("SESAME_TRACKING_DOMAINS", false),
			BlogNewsletters:    env.Bool("SESAME_BLOG_NEWSLETTERS", false),
			SpamhausKey:        env.String("SPAMHAUS_DQS_KEY", ""),
			GoogleClientID:     env.String("GOOGLE_POSTMASTER_CLIENT_ID", ""),
			GoogleClientSecret: env.String("GOOGLE_POSTMASTER_CLIENT_SECRET", ""),
		},
		DNS: dns.System{},
		Creem: Creem{
			Enabled:       env.String("BILLING", "") == "creem",
			APIKey:        env.String("CREEM_API_KEY", ""),
			WebhookSecret: env.String("CREEM_WEBHOOK_SECRET", ""),
			TestMode:      env.Bool("CREEM_TEST_MODE", false),
			PlansSoon:     env.Bool("PLANS_COMING_SOON", false),
			Products:      parseProducts(env.String("CREEM_PRODUCTS", "")),
		},
	}

	s.Outbound = outbound.Client(s.Sesame.AllowPrivateURLs && !s.Sesame.SaasEnabled)
	s.Websites = website.System{Client: outbound.Client(false)}

	switch environment := app.Config().App.Env; {
	case s.Sesame.AwsDriver != "fake":
		driver, err := real.New(context.Background(), s.Sesame.AwsKeys, s.Sesame.AwsProfile, limiter.ControlPlane, models.CredentialsOf)
		s.aws, s.awsErr = driver, err
	case !s.Sesame.AllowFakeAws && environment != config.Local && environment != config.Testing:
		s.awsErr = errors.New("AWS_DRIVER=fake only runs in the local and testing environments; set ALLOW_FAKE_AWS=true to use it anyway")
	default:
		driver := fake.New(s.Sesame.AwsRegion, limiter.ControlPlane)
		s.aws, s.DNS, s.Websites = driver, driver, driver
	}

	return s
}

func parseProducts(raw string) map[string]string {
	products := map[string]string{}
	for entry := range strings.SplitSeq(raw, ",") {
		if key, id, ok := strings.Cut(strings.TrimSpace(entry), "="); ok {
			key, id = strings.TrimSpace(key), strings.TrimSpace(id)
			if key != "" && id != "" {
				products[key] = id
			}
		}
	}

	return products
}

// Creem is billing through Creem. It's off unless BILLING=creem, so a self-hosted install sends without any of it.
type Creem struct {
	Enabled       bool
	APIKey        string
	WebhookSecret string
	TestMode      bool
	// PlansSoon holds checkouts back, while Creem isn't ready to take payments, and keeps every trial running until
	// they open.
	PlansSoon bool
	// Products maps "<plan>_<interval>" to each Creem product ID, parsed from CREEM_PRODUCTS.
	Products map[string]string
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

// AllowsCredentialMode says whether a connection may use mode on this server.
func (s Sesame) AllowsCredentialMode(mode models.CredentialMode, workloadAvailable bool) bool {
	return mode.Allowed(workloadAvailable, s.SaasEnabled, s.AllowStaticKeys)
}

// TemplateBucketURL is the template bucket's address, or "" when templates aren't published.
func (s Sesame) TemplateBucketURL() string {
	if s.AwsTemplateBucket == "" {
		return ""
	}

	return fmt.Sprintf("https://%s.s3.%s.amazonaws.com", s.AwsTemplateBucket, s.AwsRegion)
}

// sesRegions are all commercial AWS regions where Amazon SES is available.
var sesRegions = []string{
	"us-east-1", "us-east-2", "us-west-1", "us-west-2", "ca-central-1", "ca-west-1", "mx-central-1", "sa-east-1",
	"eu-west-1", "eu-west-2", "eu-west-3", "eu-central-1", "eu-central-2", "eu-north-1", "eu-south-1", "eu-south-2",
	"me-south-1", "me-central-1", "il-central-1", "af-south-1",
	"ap-south-1", "ap-south-2", "ap-northeast-1", "ap-northeast-2", "ap-northeast-3",
	"ap-southeast-1", "ap-southeast-2", "ap-southeast-3", "ap-southeast-4", "ap-southeast-5", "ap-southeast-6", "ap-southeast-7",
	"ap-east-1", "ap-east-2",
}

// OfferedRegions are all commercial AWS regions where Amazon SES is available.
func (s Sesame) OfferedRegions() []string {
	return slices.Clone(sesRegions)
}
