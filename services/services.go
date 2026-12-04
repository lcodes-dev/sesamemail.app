package services

import (
	"context"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/config"
)

type Services struct {
	Sesame Sesame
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

func New(env *config.Env, app *laravel.App) Services {
	return Services{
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
	}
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
