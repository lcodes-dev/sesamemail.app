package fake

import (
	"context"
	"slices"
	"strings"

	"app/aws"
)

// DedicatedIP is the one address every fake dedicated pool has.
const DedicatedIP = "192.0.2.10"

func (f *AWS) Suppress(ctx context.Context, target aws.Target, email, reason string) error {
	if err := f.call(ctx, "ses:PutSuppressedDestination", target); err != nil {
		return err
	}
	if strings.EqualFold(reason, "complaint") {
		reason = "COMPLAINT"
	} else {
		reason = "BOUNCE"
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	list := f.accountSuppressions[target.Region]
	for i := range list {
		if strings.EqualFold(list[i].Email, email) {
			list[i].Email, list[i].Reason = email, reason
			f.accountSuppressions[target.Region] = list
			return nil
		}
	}
	f.accountSuppressions[target.Region] = append(list, aws.AccountSuppression{Email: email, Reason: reason})

	return nil
}

func (f *AWS) Unsuppress(ctx context.Context, target aws.Target, email string) error {
	if err := f.call(ctx, "ses:DeleteSuppressedDestination", target); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.accountSuppressions[target.Region] = slices.DeleteFunc(f.accountSuppressions[target.Region],
		func(suppressed aws.AccountSuppression) bool { return suppressed.Email == email })

	return nil
}

func (f *AWS) CreateDedicatedPool(ctx context.Context, target aws.Target, name string) error {
	if err := f.call(ctx, "ses:CreateDedicatedIpPool", target); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.pools[key{target.Region, name}] = true

	return nil
}

func (f *AWS) DeleteDedicatedPool(ctx context.Context, target aws.Target, name string) error {
	if err := f.call(ctx, "ses:DeleteDedicatedIpPool", target); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.pools, key{target.Region, name})

	return nil
}

func (f *AWS) DedicatedIPs(ctx context.Context, target aws.Target, pool string) ([]string, error) {
	if err := f.call(ctx, "ses:GetDedicatedIps", target); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.pools[key{target.Region, pool}] {
		return []string{}, nil
	}

	return []string{DedicatedIP}, nil
}

func (f *AWS) PutDelivery(ctx context.Context, target aws.Target, configurationSet string, delivery aws.Delivery) error {
	if err := f.call(ctx, "ses:PutConfigurationSetDeliveryOptions", target); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.deliveries[key{target.Region, configurationSet}] = delivery

	return nil
}

func (f *AWS) PutValidation(ctx context.Context, target aws.Target, configurationSet string, on bool) error {
	if err := f.call(ctx, "ses:PutConfigurationSetSuppressionOptions", target); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.validated[key{target.Region, configurationSet}] = on

	return nil
}

// DeliveryOf is which IPs the configuration set was told to send from.
func (f *AWS) DeliveryOf(region, configurationSet string) aws.Delivery {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.deliveries[key{region, configurationSet}]
}

// HasPool says whether the pool exists.
func (f *AWS) HasPool(region, name string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.pools[key{region, name}]
}

// Validates says whether SES checks addresses for the configuration set.
func (f *AWS) Validates(region, configurationSet string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.validated[key{region, configurationSet}]
}
