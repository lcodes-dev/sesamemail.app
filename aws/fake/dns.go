package fake

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"go.laravel.com/date"

	"app/dns"
)

// Publish answers DNS lookups of the record type at host with value, as a record the customer keeps elsewhere would.
func (f *AWS) Publish(recordType dns.Type, host, value string) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.published == nil {
		f.published = map[key][]string{}
	}
	f.published[key{string(recordType), host}] = append(f.published[key{string(recordType), host}], value)
}

// Lookup answers with the records of every domain the customer has "published", as DNS would.
func (f *AWS) Lookup(ctx context.Context, recordType dns.Type, host string) ([]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	host = strings.ToLower(strings.TrimSuffix(host, "."))
	now := date.Now(ctx)

	answers := slices.Clone(f.published[key{string(recordType), host}])
	for k, identity := range f.identities {
		if strings.Contains(k.name, "@") || !identity.published(now, k.name) {
			continue
		}

		for _, record := range dns.Expected(k.name, k.region, dkimTokens(k.name), dkimZone) {
			if record.Type != recordType || record.Host != host {
				continue
			}
			if identity.mailFromDomain == "" && record.Host == dns.MailFrom(k.name) {
				continue
			}

			if record.Priority != nil {
				answers = append(answers, fmt.Sprintf("%d %s", *record.Priority, record.Value))
			} else {
				answers = append(answers, record.Value)
			}
		}
	}

	return answers, nil
}
