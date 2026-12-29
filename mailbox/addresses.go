package mailbox

import (
	"context"
	"slices"
	"strings"

	"go.laravel.com/db"

	"app/dns"
	"app/models"
)

// AddressProblem is why an address probably can't be reached, or shouldn't be.
type AddressProblem string

const (
	// Mistyped is an address at a well-known misspelling of a mailbox provider, which spam traps often sit on.
	Mistyped AddressProblem = "mistyped"
	// NoMail is an address at a domain that receives no email.
	NoMail AddressProblem = "unreachable"
	// ThrownAway is an address from a service that throws it away after minutes.
	ThrownAway AddressProblem = "disposable"
)

// AddressCheck is what can be told about an address without writing to it.
type AddressCheck struct {
	Problem AddressProblem `json:"problem,omitempty"`
	// Suggestion is what they probably meant.
	Suggestion string `json:"suggestion,omitempty"`
	// Role is an address such as info@ that several people read, which complains more often.
	Role bool `json:"role"`
}

// CheckAddress looks at the address's domain, asking DNS only about domains Sesame already looked up.
func CheckAddress(ctx context.Context, email string) (AddressCheck, error) {
	domain := dns.DomainOf(strings.ToLower(email))
	known, err := db.Table("email_domains").WhereEq("domain", domain).First[models.EmailDomain](ctx)
	if err != nil && !db.IsNotFound(err) {
		return AddressCheck{}, err
	}

	return checkAt(email, err == nil && known.HasMX != nil && !*known.HasMX), nil
}

// CheckAddressNow also asks DNS about a domain Sesame never saw, for somebody who is there to correct a mistake.
func CheckAddressNow(ctx context.Context, email string) (AddressCheck, error) {
	unreachable, err := Unreachable(ctx, dns.DomainOf(strings.ToLower(email)))

	return checkAt(email, unreachable), err
}

// CheckAddresses checks many at once, by address.
func CheckAddresses(ctx context.Context, emails []string) (map[string]AddressCheck, error) {
	domains := make([]string, 0, len(emails))
	for _, email := range emails {
		domains = append(domains, dns.DomainOf(strings.ToLower(email)))
	}
	slices.Sort(domains)
	dead, err := db.Table("email_domains").WhereIn("domain", slices.Compact(domains)).WhereEq("has_mx", false).Pluck[string](ctx, "domain")
	if err != nil {
		return nil, err
	}
	checks := make(map[string]AddressCheck, len(emails))
	for _, email := range emails {
		checks[email] = checkAt(email, slices.Contains(dead, dns.DomainOf(strings.ToLower(email))))
	}

	return checks, nil
}

func checkAt(email string, unreachable bool) AddressCheck {
	name, domain, _ := strings.Cut(strings.ToLower(email), "@")
	check := AddressCheck{Role: slices.Contains(roles, name)}
	meant, typo := misspelled[domain]
	switch {
	case typo:
		check.Problem, check.Suggestion = Mistyped, name+"@"+meant
	case Disposable(domain):
		check.Problem = ThrownAway
	case unreachable:
		check.Problem = NoMail
	}

	return check
}

var roles = []string{
	"abuse", "admin", "billing", "contact", "help", "hello", "hostmaster", "info", "mail", "marketing", "no-reply", "noreply", "office",
	"postmaster", "sales", "spam", "support", "team", "webmaster",
}

// misspelled are domains nobody means. Real providers with similar names, such as ymail.com and mail.com, stay out.
var misspelled = map[string]string{
	"gmial.com": "gmail.com", "gmai.com": "gmail.com", "gmal.com": "gmail.com", "gamil.com": "gmail.com", "gnail.com": "gmail.com",
	"gmaill.com": "gmail.com", "gmail.con": "gmail.com", "gmail.co": "gmail.com", "gmail.cm": "gmail.com", "gmail.om": "gmail.com",
	"gmail.comm": "gmail.com", "gmail.it": "gmail.com", "gmail.fr": "gmail.com", "gmil.com": "gmail.com", "gmsil.com": "gmail.com",
	"hotmial.com": "hotmail.com", "hotmai.com": "hotmail.com", "hotmal.com": "hotmail.com", "hotmil.com": "hotmail.com",
	"hotamil.com": "hotmail.com", "hotmaill.com": "hotmail.com", "hotmail.con": "hotmail.com", "hotmail.co": "hotmail.com", "hotnail.com": "hotmail.com",
	"outlok.com": "outlook.com", "outloo.com": "outlook.com", "outlook.con": "outlook.com", "outllook.com": "outlook.com", "oulook.com": "outlook.com",
	"yaho.com": "yahoo.com", "yahooo.com": "yahoo.com", "yahoo.con": "yahoo.com", "yhaoo.com": "yahoo.com", "yahho.com": "yahoo.com", "yaoo.com": "yahoo.com",
	"iclod.com": "icloud.com", "icloud.con": "icloud.com", "icoud.com": "icloud.com", "icluod.com": "icloud.com",
	"libero.com": "libero.it", "lbero.it": "libero.it", "liberoo.it": "libero.it", "virgillio.it": "virgilio.it",
}
