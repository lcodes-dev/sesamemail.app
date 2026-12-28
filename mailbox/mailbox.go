// Package mailbox knows which provider runs the mailboxes of a domain, from a list of the big ones and otherwise from
// where the domain's mail goes.
package mailbox

import (
	"context"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"

	"go.laravel.com/cache"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/queue"

	"app/dns"
	"app/models"
	"app/services"
)

const (
	perRun     = 500
	atOnce     = 20
	perLookup  = 5 * time.Second
	recheck    = 90 * 24 * time.Hour
	remembered = time.Hour
)

// names are the providers' own domains, without the ones that exist in many countries.
var names = map[string]models.Provider{
	"gmail.com": models.Google, "googlemail.com": models.Google,
	"msn.com": models.Microsoft, "passport.com": models.Microsoft,
	"ymail.com": models.Yahoo, "rocketmail.com": models.Yahoo, "aol.com": models.Yahoo, "aim.com": models.Yahoo,
	"icloud.com": models.Apple, "me.com": models.Apple, "mac.com": models.Apple,
	"libero.it": models.Libero, "virgilio.it": models.Libero, "iol.it": models.Libero, "inwind.it": models.Libero, "blu.it": models.Libero, "giallo.it": models.Libero,
	"gmx.de": models.GMX, "gmx.net": models.GMX, "gmx.at": models.GMX, "gmx.ch": models.GMX, "gmx.com": models.GMX, "web.de": models.GMX, "mail.com": models.GMX,
	"orange.fr": models.Orange, "wanadoo.fr": models.Orange,
	"laposte.net": models.LaPoste,
	"t-online.de": models.TOnline, "magenta.de": models.TOnline,
}

// families are names a provider uses under every country's ending, such as hotmail.it and hotmail.co.uk.
var families = map[string]models.Provider{
	"hotmail": models.Microsoft, "outlook": models.Microsoft, "live": models.Microsoft, "yahoo": models.Yahoo,
}

// exchanges are where the mail of domains hosted at a provider goes.
var exchanges = map[string]models.Provider{
	"google.com": models.Google, "googlemail.com": models.Google,
	"outlook.com": models.Microsoft, "microsoft": models.Microsoft,
	"yahoodns.net": models.Yahoo, "icloud.com": models.Apple, "libero.it": models.Libero,
	"gmx.net": models.GMX, "web.de": models.GMX,
	"orange.fr": models.Orange, "laposte.net": models.LaPoste, "t-online.de": models.TOnline,
}

// Known is the provider of a domain everybody knows, without looking anything up.
func Known(domain string) (models.Provider, bool) {
	if provider, ok := names[domain]; ok {
		return provider, true
	}
	name, ending, _ := strings.Cut(domain, ".")
	if provider, ok := families[name]; ok && len(ending) <= len("com.br") {
		return provider, true
	}

	return "", false
}

// Of is the provider of an address's domain. A domain Sesame meets for the first time counts as another provider's
// until the lookup it starts is done.
func Of(ctx context.Context, domain string) (models.Provider, error) {
	domain = strings.ToLower(domain)
	if provider, ok := Known(domain); ok {
		return provider, nil
	}

	return cache.Remember(ctx, "mailbox:"+domain, remembered, func(ctx context.Context) (models.Provider, error) {
		found, err := db.Table("email_domains").WhereEq("domain", domain).Get[models.EmailDomain](ctx)
		if err != nil {
			return "", err
		}
		if len(found) > 0 && found[0].Provider != nil {
			return *found[0].Provider, nil
		}

		return models.OtherProvider, Learn(ctx, domain)
	})
}

// reserved domains exist for documentation and tests (RFC 2606), and have no mailboxes.
func reserved(domain string) bool {
	return slices.Contains([]string{"example.com", "example.org", "example.net"}, domain) ||
		strings.HasSuffix(domain, ".example") || strings.HasSuffix(domain, ".test") || strings.HasSuffix(domain, ".invalid")
}

// Learn makes sure Sesame knows the domains, or finds out soon. It waits for the transaction that met them, so two that
// met the same domain don't wait for each other.
func Learn(ctx context.Context, domains ...string) error {
	domains = slices.DeleteFunc(slices.Clone(domains), reserved)
	if len(domains) == 0 {
		return nil
	}
	slices.Sort(domains)

	return db.AfterCommit(ctx, func(ctx context.Context) error { return learn(ctx, domains) })
}

func learn(ctx context.Context, domains []string) error {
	now := date.Now(ctx)
	rows := make([]db.Values, len(domains))
	unknown := false
	for i, domain := range domains {
		rows[i] = db.Values{"domain": domain, "provider": nil, "has_mx": nil, "disposable": Disposable(domain), "checked_at": nil, "created_at": now}
		if provider, ok := Known(domain); ok {
			rows[i]["provider"], rows[i]["has_mx"], rows[i]["checked_at"] = provider, true, now
		} else {
			unknown = true
		}
	}
	added, err := db.Table("email_domains").InsertOrIgnore(ctx, rows...)
	if err != nil || added == 0 || !unknown {
		return err
	}
	_, err = queue.Dispatch(ctx, Classify{})

	return err
}

// LearnContacts picks up the domains of contacts that came in bulk.
func LearnContacts(ctx context.Context) error {
	for {
		domains, err := db.Select[struct{ Domain string }](ctx, `
			select distinct contacts.domain from contacts
			where not exists (select 1 from email_domains where email_domains.domain = contacts.domain)
			  and contacts.domain not in ('example.com', 'example.org', 'example.net') and contacts.domain !~ '\.(example|test|invalid)$'
			limit ?`, perRun)
		if err != nil || len(domains) == 0 {
			return err
		}
		names := make([]string, len(domains))
		for i, row := range domains {
			names[i] = row.Domain
		}
		if err := Learn(ctx, names...); err != nil {
			return err
		}
	}
}

// Refresh is the daily look for domains no import or sign-up reported, and for ones that may have moved.
func Refresh(ctx context.Context) error {
	if err := LearnContacts(ctx); err != nil {
		return err
	}
	_, err := queue.Dispatch(ctx, Classify{})

	return err
}

// Classify looks up the domains Sesame doesn't know yet, and those it hasn't looked at for months.
type Classify struct{}

func (Classify) JobName() string { return "mailbox.classify" }

func (Classify) JobOptions() queue.Options {
	return queue.Options{Tries: 2, Timeout: 80 * time.Second}
}

func (Classify) Handle(ctx context.Context) error {
	now := date.Now(ctx)
	due, err := db.Select[models.EmailDomain](ctx, `
		select * from email_domains where checked_at is null or checked_at < ? order by checked_at nulls first limit ?`,
		now.Add(-recheck), perRun)
	if err != nil {
		return err
	}
	turns := make(chan struct{}, atOnce)
	var lookups sync.WaitGroup
	found := make([]lookup, len(due))
	for i, domain := range due {
		lookups.Go(func() {
			turns <- struct{}{}
			defer func() { <-turns }()
			found[i] = look(ctx, domain.Domain)
		})
	}
	lookups.Wait()
	for i, domain := range due {
		values := db.Values{"checked_at": now, "disposable": Disposable(domain.Domain)}
		if found[i].err != nil {
			slog.WarnContext(ctx, "couldn't look up a domain's mail servers", "domain", domain.Domain, "error", found[i].err)
		} else {
			values["provider"], values["has_mx"] = found[i].provider, found[i].hasMX
		}
		if _, err := db.Table("email_domains").WhereEq("domain", domain.Domain).Update(ctx, values); err != nil {
			return err
		}
		if err := cache.Forget(ctx, "mailbox:"+domain.Domain); err != nil {
			return err
		}
	}
	if len(due) < perRun {
		return nil
	}
	_, err = queue.Delay(time.Second).Dispatch(ctx, Classify{})

	return err
}

// Unreachable says whether the domain surely receives no mail, asking DNS about one Sesame never looked up. When DNS doesn't
// answer the domain gets the benefit of the doubt.
func Unreachable(ctx context.Context, domain string) (bool, error) {
	if _, ok := Known(domain); ok || reserved(domain) {
		return false, nil
	}
	found, err := db.Table("email_domains").WhereEq("domain", domain).Get[models.EmailDomain](ctx)
	if err != nil {
		return false, err
	}
	if len(found) > 0 && found[0].HasMX != nil {
		return !*found[0].HasMX, nil
	}
	answer := look(ctx, domain)

	return answer.err == nil && !answer.hasMX, nil
}

type lookup struct {
	provider models.Provider
	hasMX    bool
	err      error
}

func look(ctx context.Context, domain string) lookup {
	ctx, cancel := context.WithTimeout(ctx, perLookup)
	defer cancel()
	resolver := services.From(ctx).DNS
	answers, err := resolver.Lookup(ctx, dns.MX, domain)
	if err != nil {
		return lookup{err: err}
	}
	if len(answers) == 0 {
		// Without MX records mail goes to the domain's own address, if it has one.
		addresses, err := resolver.Lookup(ctx, dns.A, domain)
		return lookup{provider: models.OtherProvider, hasMX: len(addresses) > 0, err: err}
	}
	if len(answers) == 1 && strings.TrimSuffix(answers[0], ".") == "0 " {
		return lookup{provider: models.OtherProvider}
	}
	for _, answer := range answers {
		_, host, _ := strings.Cut(strings.ToLower(strings.TrimSuffix(answer, ".")), " ")
		for exchange, provider := range exchanges {
			if host == exchange || strings.HasSuffix(host, "."+exchange) {
				return lookup{provider: provider, hasMX: true}
			}
		}
	}

	return lookup{provider: models.OtherProvider, hasMX: true}
}
