package segments

import (
	"context"
	"errors"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"uuid"

	"app/models"
)

const (
	sampleSize = 20
	// patience is how long a person waits for a count before Sesame says the filter is too slow.
	patience = "5s"
)

// Audience is who a campaign to the list would reach now, as the part of a query from its `from` on: subscribed, active
// and not suppressed people the filter keeps. Each row has the contact as `contacts`.
func Audience(ctx context.Context, workspaceID, listID uuid.UUID, filter *models.Filter) (string, []any, error) {
	query := `from list_members join contacts on contacts.id = list_members.contact_id
		where list_members.list_id = ? and list_members.status = ? and contacts.status = ?
		  and not exists (select 1 from suppressions
		                  where suppressions.workspace_id = ? and suppressions.email = contacts.email)`
	args := []any{listID, models.MemberSubscribed, models.ContactActive, workspaceID}
	if filter == nil {
		return query, args, nil
	}
	condition, values, err := Compile(ctx, listID, *filter)
	if err != nil {
		return "", nil, err
	}

	return query + " and (" + condition + ")", append(args, values...), nil
}

// Preview is how many people a filter reaches, by provider, with a few of them.
type Preview struct {
	Count     int                     `json:"count"`
	Inactive  int                     `json:"inactive"`
	Providers map[models.Provider]int `json:"providers"`
	Sample    []Person                `json:"sample"`
}

type Person struct {
	ID    uuid.UUID `json:"id"`
	Email string    `json:"email"`
	Name  *string   `json:"name"`
}

func Count(ctx context.Context, workspaceID, listID uuid.UUID, filter *models.Filter) (Preview, error) {
	preview := Preview{Providers: map[models.Provider]int{}, Sample: []Person{}}
	audience, args, err := Audience(ctx, workspaceID, listID, filter)
	if err != nil {
		return preview, err
	}
	tier, tierArgs, err := models.TierSQL(ctx)
	if err != nil {
		return preview, err
	}
	err = db.Transaction(ctx, func(ctx context.Context) error {
		if _, err := db.Exec(ctx, "set local statement_timeout = '"+patience+"'"); err != nil {
			return err
		}
		counts, err := db.Select[struct {
			Provider models.Provider
			Inactive bool
			Count    int
		}](ctx, `
			select coalesce(email_domains.provider, 'other') as provider, reached.tier = 'D' as inactive, count(*) as count
			from (select contacts.domain, `+tier+` as tier `+audience+`) reached
			left join email_domains on email_domains.domain = reached.domain
			group by 1, 2`, append(tierArgs, args...)...)
		if err != nil {
			return err
		}
		for _, row := range counts {
			preview.Count += row.Count
			if row.Inactive {
				preview.Inactive += row.Count
			} else {
				preview.Providers[row.Provider] += row.Count
			}
		}
		sample, err := db.Select[Person](ctx, "select contacts.id, contacts.email, contacts.name "+audience+" order by contacts.created_at desc limit ?",
			append(args, sampleSize)...)
		preview.Sample = append(preview.Sample, sample...)
		if err != nil {
			return err
		}
		// The transaction may be part of a longer one.
		_, err = db.Exec(ctx, "set local statement_timeout = 0")

		return err
	})
	if canceled(err) {
		return preview, Invalid("This filter takes too long to count. Use fewer conditions.")
	}

	return preview, err
}

// canceled reports whether Postgres gave up on a statement that ran past its timeout.
func canceled(err error) bool {
	state, ok := errors.AsType[interface {
		error
		SQLState() string
	}](err)

	return ok && state.SQLState() == "57014"
}

// Recount brings a segment's count up to date.
func Recount(ctx context.Context, segment *models.Segment) (Preview, error) {
	preview, err := Count(ctx, segment.WorkspaceID, segment.ListID, &segment.Filter.V)
	if err != nil {
		return preview, err
	}

	return preview, model.Update(ctx, segment, db.Values{"cached_count": preview.Count, "counted_at": date.Now(ctx).Truncate(time.Second)})
}
