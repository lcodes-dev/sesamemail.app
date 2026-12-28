package dns

import (
	"context"
	"slices"
	"strings"
)

// A Listing is an IP or domain that a block list says sends spam.
type Listing struct {
	Name string `json:"name"`
	List string `json:"list"`
	// URL is where the list explains itself and takes requests to be removed.
	URL string `json:"url"`
}

type blockList struct {
	name string
	zone string
	url  string
	// ignored are answers that don't mean the name sends spam.
	ignored []string
}

const spamhaus = "https://check.spamhaus.org/"

// policyBlocks are Spamhaus's IPs that shouldn't send email at all, by their provider's own rules: home connections.
var policyBlocks = []string{"127.0.0.10", "127.0.0.11"}

// Listings asks the block lists that providers use about IPv4 addresses and domains. Spamhaus answers only servers with
// a Data Query Service key.
func Listings(ctx context.Context, resolver Resolver, spamhausKey string, ips, domains []string) ([]Listing, error) {
	ipLists := []blockList{
		{name: "SpamCop", zone: "bl.spamcop.net", url: "https://www.spamcop.net/bl.shtml"},
		{name: "PSBL", zone: "psbl.surriel.com", url: "https://psbl.org/"},
	}
	var domainLists []blockList
	if spamhausKey != "" {
		ipLists = append(ipLists, blockList{
			name: "Spamhaus", zone: spamhausKey + ".zen.dq.spamhaus.net", url: spamhaus, ignored: policyBlocks,
		})
		domainLists = append(domainLists, blockList{name: "Spamhaus", zone: spamhausKey + ".dbl.dq.spamhaus.net", url: spamhaus})
	}

	listings := []Listing{}
	ask := func(name, query string, lists []blockList) error {
		for _, list := range lists {
			answers, err := resolver.Lookup(ctx, A, query+"."+list.zone)
			if err != nil {
				return err
			}
			if slices.ContainsFunc(answers, list.lists) {
				listings = append(listings, Listing{Name: name, List: list.name, URL: list.url})
			}
		}

		return nil
	}
	for _, ip := range ips {
		octets := strings.Split(ip, ".")
		if len(octets) != 4 {
			continue
		}
		slices.Reverse(octets)
		if err := ask(ip, strings.Join(octets, "."), ipLists); err != nil {
			return nil, err
		}
	}
	for _, domain := range domains {
		if err := ask(domain, domain, domainLists); err != nil {
			return nil, err
		}
	}

	return listings, nil
}

// lists says the answer means "listed": 127.255.255.x is an error, and anything outside 127.0.0.0/8 is a resolver
// that answers for names that don't exist.
func (l blockList) lists(answer string) bool {
	return strings.HasPrefix(answer, "127.") && !strings.HasPrefix(answer, "127.255.255.") && !slices.Contains(l.ignored, answer)
}
