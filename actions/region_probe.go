package actions

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"time"

	"go.laravel.com/cache"

	"app/aws"
	"app/models"
	"app/services"
)

const (
	regionProbeTTL         = 5 * time.Minute
	regionProbeTimeout     = 8 * time.Second
	regionProbeConcurrency = 16
)

// RegionProbe is what one offered region's SES account looks like before it is enabled.
type RegionProbe struct {
	Region           string  `json:"region"`
	Available        bool    `json:"available"`
	ProductionAccess bool    `json:"production_access"`
	SendingEnabled   bool    `json:"sending_enabled"`
	Max24h           float64 `json:"max_24h"`
	MaxRate          float64 `json:"max_rate"`
	IdentitiesCount  int     `json:"identities_count"`
	VerifiedCount    int     `json:"verified_count"`
	Error            *string `json:"error,omitempty"`
}

// ProbeAvailableRegions checks every offered region's SES account in parallel, so the enable drawer can show
// which are in production, which are in the sandbox, and which already hold identities to import. Results are
// cached for five minutes unless refresh is set.
func ProbeAvailableRegions(ctx context.Context, connection *models.AwsConnection, regions []string, refresh bool) ([]RegionProbe, error) {
	key := "region_probes:" + connection.ID.String() + ":" + strings.Join(slices.Sorted(slices.Values(regions)), ",")
	if !refresh {
		probes, found, err := cache.Get[[]RegionProbe](ctx, key)
		if err != nil {
			return nil, err
		}
		if found {
			return probes, nil
		}
	}

	driver, err := services.From(ctx).AWS()
	if err != nil {
		return nil, err
	}
	probeCtx, cancel := context.WithTimeout(ctx, regionProbeTimeout)
	defer cancel()

	probes := make([]RegionProbe, len(regions))
	sem := make(chan struct{}, regionProbeConcurrency)
	var wg sync.WaitGroup
	for i, region := range regions {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			probes[i] = probeRegion(probeCtx, driver, connection, region)
		}()
	}
	wg.Wait()

	slices.SortFunc(probes, compareRegionProbes)
	if len(probes) > 0 {
		if err := cache.Put(ctx, key, probes, regionProbeTTL); err != nil {
			return nil, err
		}
	}

	return probes, nil
}

func probeRegion(ctx context.Context, driver aws.Driver, connection *models.AwsConnection, region string) RegionProbe {
	probe := RegionProbe{Region: region}
	target := connection.Target(region)
	account, err := driver.Account(ctx, target)
	if errors.Is(err, aws.ErrRegionDisabled) {
		return probe
	}
	if err != nil {
		message := probeErrorMessage(err)
		probe.Error = &message

		return probe
	}

	probe.Available = true
	probe.ProductionAccess = account.ProductionAccess
	probe.SendingEnabled = account.SendingEnabled
	probe.Max24h = account.Max24h
	probe.MaxRate = account.MaxRate

	identities, err := driver.EmailIdentities(ctx, target)
	if err != nil {
		return probe
	}
	probe.IdentitiesCount = len(identities)
	for _, identity := range identities {
		if identity.Verified {
			probe.VerifiedCount++
		}
	}

	return probe
}

func probeErrorMessage(err error) string {
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		return "Timed out checking this region"
	}
	if _, ok := errors.AsType[*aws.ThrottledError](err); ok {
		return "AWS rate-limited this check; try refreshing"
	}

	return err.Error()
}

func compareRegionProbes(a, b RegionProbe) int {
	return cmp.Or(
		cmp.Compare(trueFirst(a.Available), trueFirst(b.Available)),
		cmp.Compare(b.IdentitiesCount, a.IdentitiesCount),
		cmp.Compare(trueFirst(a.ProductionAccess), trueFirst(b.ProductionAccess)),
		strings.Compare(a.Region, b.Region),
	)
}

func trueFirst(value bool) int {
	if value {
		return 0
	}

	return 1
}
