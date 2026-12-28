package contactlists

import (
	"context"
	"errors"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/models"
	"app/segments"
	"app/services"
)

// Segments are the saved parts of a list.
type Segments struct{}

type SaveSegment struct {
	Name   string        `json:"name"`
	Filter models.Filter `json:"filter"`
}

func (f *SaveSegment) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Name, rule.Required.Message("Give the segment a name."), rule.Max(120)))
}

func (Segments) Store(r *web.Request) *web.Response {
	workspace, list, err := listFromRoute(r)
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[SaveSegment]()
	if err != nil {
		return web.Fail(err)
	}
	segment := models.Segment{WorkspaceID: workspace.ID, ListID: list.ID, Name: form.Name, Filter: db.NewJSON(form.Filter)}
	err = db.Transaction(r, func(ctx context.Context) error {
		if err := model.Create(ctx, &segment); err != nil {
			return err
		}
		_, err := segments.Recount(ctx, &segment)

		return err
	})
	if err != nil {
		return failFilter(err)
	}
	inertia.Flash(r, "toast", "Segment saved.")

	return web.Back()
}

func (Segments) Update(r *web.Request) *web.Response {
	segment, err := segmentFromRoute(r)
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[SaveSegment]()
	if err != nil {
		return web.Fail(err)
	}
	err = db.Transaction(r, func(ctx context.Context) error {
		if err := model.Update(ctx, &segment, db.Values{"name": form.Name, "filter": db.NewJSON(form.Filter)}); err != nil {
			return err
		}
		_, err := segments.Recount(ctx, &segment)

		return err
	})
	if err != nil {
		return failFilter(err)
	}
	inertia.Flash(r, "toast", "Segment saved.")

	return web.Back()
}

func (Segments) Destroy(r *web.Request) *web.Response {
	segment, err := segmentFromRoute(r)
	if err != nil {
		return web.Fail(err)
	}
	using, err := model.Query[models.Campaign]().
		WhereEq("segment_id", segment.ID).
		WhereIn("status", []models.CampaignStatus{models.CampaignScheduled, models.CampaignSending, models.CampaignPaused}).
		OrderBy("created_at").
		First(r)
	if err == nil {
		return web.Invalid("segment", "“"+using.Name+"” is going to this segment. Delete it once that campaign is done.")
	} else if !db.IsNotFound(err) {
		return web.Fail(err)
	}
	feeding, err := model.Query[models.Feed]().WhereEq("segment_id", segment.ID).Exists(r)
	if err != nil {
		return web.Fail(err)
	}
	if feeding && services.From(r).Sesame.BlogNewsletters {
		return web.Invalid("segment", "This list’s blog newsletter goes to this segment. Pick another there first.")
	}
	if err := model.Delete(r, &segment); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Segment deleted. Nobody left the list.")

	return web.Back()
}

func segmentFromRoute(r *web.Request) (models.Segment, error) {
	_, list, err := listFromRoute(r)
	if err != nil {
		return models.Segment{}, err
	}

	return model.Related[models.Segment](&list, "segments").FromRoute(r, "segment")
}

func failFilter(err error) *web.Response {
	if wrong, ok := errors.AsType[segments.Invalid](err); ok {
		return web.Invalid("filter", string(wrong))
	}

	return web.Fail(err)
}

// SegmentPreviews counts who a filter reaches while it's being made.
type SegmentPreviews struct{}

type PreviewFilter struct {
	Filter *models.Filter `json:"filter"`
}

func (f *PreviewFilter) Rules() validation.Rules { return validation.For(f) }

func (SegmentPreviews) Store(r *web.Request) *web.Response {
	workspace, list, err := listFromRoute(r)
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[PreviewFilter]()
	if err != nil {
		return web.Fail(err)
	}
	preview, err := segments.Count(r, workspace.ID, list.ID, form.Filter)
	if err != nil {
		return failFilter(err)
	}

	return web.JSON(preview)
}
