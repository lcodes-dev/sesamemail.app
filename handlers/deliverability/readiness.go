package deliverability

import (
	"context"
	"fmt"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/model"
	"uuid"

	"app/aws"
	"app/dns"
	"app/models"
	"app/services"
)

// The rates Gmail and SES hold senders to: worth a look above the first, trouble above the second.
const (
	someComplaints  = 0.001
	manyComplaints  = 0.003
	someBounces     = 0.02
	manyBounces     = 0.05
	enoughToCompare = 200
)

// readiness is what a sending domain still needs before Gmail, Yahoo and Outlook trust its mail.
type readiness struct {
	ID     uuid.UUID `json:"id"`
	Name   string    `json:"name"`
	Checks []check   `json:"checks"`
}

type check struct {
	Name  string     `json:"name"`
	State checkState `json:"state"`
	Text  string     `json:"text"`
	// Fix is what the button that helps says, or empty when there is none.
	Fix string `json:"fix"`
}

type checkState string

const (
	passed checkState = "ok"
	warned checkState = "warn"
	failed checkState = "bad"
	// advice is worth knowing, and nothing is wrong without it.
	advice checkState = "tip"
)

func readinessOf(ctx context.Context, workspaceID uuid.UUID, senders []models.Identity) ([]readiness, error) {
	now := date.Now(ctx)
	stats, err := models.DeliveryStatsOf(ctx, models.StatsQuery{
		WorkspaceID: workspaceID, From: now.AddDate(0, 0, -7), To: now, GroupBy: models.ByIdentity,
	})
	if err != nil {
		return nil, err
	}
	byIdentity := map[string]models.DeliveryStats{}
	for _, row := range stats {
		byIdentity[row.Group] = row
	}
	domains := []readiness{}
	for i := range senders {
		if senders[i].Kind != models.DomainIdentity {
			continue
		}
		checks, err := checksOf(ctx, &senders[i], byIdentity[senders[i].ID.String()])
		if err != nil {
			return nil, err
		}
		domains = append(domains, readiness{senders[i].ID, senders[i].Name, checks})
	}

	return domains, nil
}

func checksOf(ctx context.Context, domain *models.Identity, week models.DeliveryStats) ([]check, error) {
	checks := []check{{Name: "DKIM", State: passed, Text: "Signs its mail"}}
	if domain.DkimStatus == nil || *domain.DkimStatus != aws.DkimSuccess {
		checks[0] = check{Name: "DKIM", State: failed, Text: "Its emails aren't signed, so Gmail may refuse them.", Fix: "Fix signing"}
	}
	spf := check{Name: "SPF", State: passed, Text: "Returns mail to its own domain"}
	if domain.MailFromStatus == nil || *domain.MailFromStatus != aws.MailFromSuccess {
		spf = check{Name: "SPF", State: warned, Text: "Bounces go to Amazon's domain instead of its own.", Fix: "Add records"}
	}
	dmarc, err := dmarcOf(ctx, domain.Name)
	if err != nil {
		return nil, err
	}
	checks = append(checks, spf, dmarc, check{Name: "One-click unsubscribe", State: passed, Text: "In every campaign"})

	mixed, err := sendsBoth(ctx, domain.ID)
	if err != nil {
		return nil, err
	}
	if mixed {
		checks = append(checks, check{
			Name: "Separate domains", State: advice,
			Text: "Campaigns and account email share it. A subdomain for campaigns keeps receipts and passwords safe.",
		})
	}

	return append(checks,
		rateCheck("Spam complaints", week.ComplaintRate(), week.Delivered, someComplaints, manyComplaints),
		rateCheck("Bounces", week.BounceRate(), week.Sent, someBounces, manyBounces),
	), nil
}

func dmarcOf(ctx context.Context, domain string) (check, error) {
	policy, err := dns.DmarcOf(ctx, services.From(ctx).DNS, domain)
	switch {
	case err != nil:
		return check{Name: "DMARC", State: warned, Text: "We couldn't read its DMARC record just now."}, nil
	case policy == "":
		return check{Name: "DMARC", State: failed, Text: "No DMARC record. Gmail and Yahoo need one for bulk mail.", Fix: "Add record"}, nil
	case !strings.Contains(strings.ToLower(policy), "rua="):
		return check{Name: "DMARC", State: warned, Text: "Nobody gets its DMARC reports, which show who sends as your domain.", Fix: "Turn on reports"}, nil
	}

	return check{Name: "DMARC", State: passed, Text: policy}, nil
}

func sendsBoth(ctx context.Context, identityID uuid.UUID) (bool, error) {
	since := date.Now(ctx).AddDate(0, 0, -30)
	recent := func() *model.Builder[models.Message] {
		return model.Query[models.Message]().WhereEq("identity_id", identityID).Where("created_at", ">=", since)
	}
	campaigns, err := recent().WhereNotNull("campaign_recipient_id").Exists(ctx)
	if err != nil || !campaigns {
		return false, err
	}

	return recent().WhereNull("campaign_recipient_id").Exists(ctx)
}

// rateCheck ignores a rate over so little mail that one unlucky email decides it.
func rateCheck(name string, rate float64, of int64, some, many float64) check {
	text := fmt.Sprintf("%s are %.2f%% in the last 7 days. Keep them under %g%%.", name, rate*100, some*100)
	switch {
	case of < enoughToCompare || rate < some:
		return check{Name: name, State: passed, Text: text}
	case rate < many:
		return check{Name: name, State: warned, Text: text}
	}

	return check{Name: name, State: failed, Text: text}
}
