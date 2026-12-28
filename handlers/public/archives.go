package public

import (
	"encoding/xml"
	"html"
	"strings"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/head"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/urls"
	"go.laravel.com/web"
	"uuid"

	"app/actions"
	"app/audience"
	"app/billing"
	"app/models"
)

const (
	issuesShown = 200
	feedIssues  = 20
)

// Archives are the public pages where a list's published campaigns can be read.
type Archives struct{}

type issue struct {
	ID        uuid.UUID `json:"id"`
	Subject   string    `json:"subject"`
	StartedAt time.Time `json:"started_at"`
}

func (Archives) Index(r *web.Request) *web.Response {
	list, err := archiveFromRoute(r)
	if err != nil {
		return failClosed(err)
	}
	issues, err := issuesOf(r, &list, issuesShown)
	if err != nil {
		return web.Fail(err)
	}
	var form *publicForm
	found, err := model.Query[models.SignupForm]().With("workspace").WhereEq("list_id", list.ID).Limit(1).Get(r)
	if err != nil {
		return web.Fail(err)
	}
	if len(found) > 0 && found[0].Enabled {
		found[0].List = &list
		form = new(present(&found[0]))
	}
	feed, err := urls.Route(r, "archives.feed", "archive", *list.ArchiveSlug)
	if err != nil {
		return web.Fail(err)
	}
	head.Merge(r, head.Head{Title: list.Name, TitleTemplate: "%s", Description: text(list.Description), Canonical: head.CurrentURL()})
	page := inertia.Render("public/Archive", inertia.Props{
		"list": list.Name, "description": list.Description, "slug": list.ArchiveSlug, "issues": issues, "form": form, "feed_url": feed,
		"turnstile_site_key": siteKey(r),
	})

	return indexing(page, &list)
}

// Show is an issue as it was sent, minus what belongs to one reader. The email's own HTML runs no scripts and can't reach
// Sesame's pages.
func (Archives) Show(r *web.Request) *web.Response {
	list, err := archiveFromRoute(r)
	if err != nil {
		return failClosed(err)
	}
	campaign, err := model.Query[models.Campaign]().
		WhereEq("list_id", list.ID).WhereNotNull("published_at").WhereNotNull("started_at").FromRoute(r, "campaign")
	if err != nil {
		return web.Fail(err)
	}
	rendered, err := actions.RenderForWeb(r, &campaign)
	if err != nil {
		return web.Fail(err)
	}
	top := `<div style="font:14px/1.4 system-ui,sans-serif;padding:12px 16px;border-bottom:1px solid #e5ded4;background:#faf6f0;text-align:center">` +
		`<a style="color:#3b2b2d;font-weight:600;text-decoration:none" href="/a/` + *list.ArchiveSlug + `">` + html.EscapeString(list.Name) + `: all issues</a></div>`
	page := strings.Replace(rendered.HTML, "<head>", `<head><meta name="viewport" content="width=device-width, initial-scale=1"><style>body{margin:0}</style><title>`+html.EscapeString(rendered.Subject)+`</title>`, 1)
	if at := strings.Index(page, "<body"); at >= 0 {
		if end := strings.Index(page[at:], ">"); end >= 0 {
			page = page[:at+end+1] + top + page[at+end+1:]
		}
	}

	return indexing(web.HTML(page).
		WithHeader("Content-Security-Policy", "default-src 'none'; img-src https: data:; style-src 'unsafe-inline' https:; font-src https:; frame-ancestors 'none'; sandbox allow-popups allow-popups-to-escape-sandbox allow-top-navigation-by-user-activation").
		WithHeader("Referrer-Policy", "no-referrer"), &list)
}

// Feed is the archive for feed readers.
func (Archives) Feed(r *web.Request) *web.Response {
	list, err := archiveFromRoute(r)
	if err != nil {
		return failClosed(err)
	}
	issues, err := issuesOf(r, &list, feedIssues)
	if err != nil {
		return web.Fail(err)
	}
	home, err := urls.Route(r, "archives.show", "archive", *list.ArchiveSlug)
	if err != nil {
		return web.Fail(err)
	}
	type item struct {
		Title string `xml:"title"`
		Link  string `xml:"link"`
		GUID  string `xml:"guid"`
		Date  string `xml:"pubDate"`
	}
	var rss struct {
		XMLName xml.Name `xml:"rss"`
		Version string   `xml:"version,attr"`
		Channel struct {
			Title       string `xml:"title"`
			Link        string `xml:"link"`
			Description string `xml:"description"`
			Items       []item `xml:"item"`
		} `xml:"channel"`
	}
	rss.Version, rss.Channel.Title, rss.Channel.Link, rss.Channel.Description = "2.0", list.Name, home, text(list.Description)
	for _, issue := range issues {
		link := home + "/" + issue.ID.String()
		rss.Channel.Items = append(rss.Channel.Items, item{issue.Subject, link, link, issue.StartedAt.UTC().Format(time.RFC1123Z)})
	}
	body, err := xml.Marshal(rss)
	if err != nil {
		return web.Fail(err)
	}

	return web.Text(xml.Header+string(body)).WithHeader("Content-Type", "application/rss+xml; charset=utf-8")
}

func issuesOf(r *web.Request, list *models.ContactList, most int) ([]issue, error) {
	rows, err := db.Select[struct {
		ID        uuid.UUID
		Subject   string
		StartedAt time.Time
	}](r, `
		select campaigns.id, coalesce(campaign_variants.subject, campaigns.subject_override, template_versions.subject) as subject, campaigns.started_at
		from campaigns join template_versions on template_versions.id = campaigns.template_version_id
		left join campaign_variants on campaign_variants.id = campaigns.winner_variant_id
		where campaigns.list_id = ? and campaigns.published_at is not null and campaigns.started_at is not null
		order by campaigns.started_at desc limit ?`, list.ID, most)
	issues := make([]issue, 0, len(rows))
	for _, row := range rows {
		rendered, renderErr := actions.RenderParts(row.Subject, "", nil, actions.ContactVars("", nil, nil, "", ""))
		if renderErr == nil {
			row.Subject = rendered.Subject
		}
		issues = append(issues, issue(row))
	}

	return issues, err
}

func archiveFromRoute(r *web.Request) (models.ContactList, error) {
	list, err := model.Query[models.ContactList]().With("workspace").
		WhereEq("archive_slug", r.PathValue("archive")).WhereEq("archive_enabled", true).First(r)
	if err != nil {
		return list, err
	}
	gate, err := billing.GateOf(r, list.Workspace)
	if err == nil && !gate.Has(models.Marketing) {
		err = audience.ErrClosed
	}

	return list, err
}

func indexing(page *web.Response, list *models.ContactList) *web.Response {
	if list.ArchiveIndexable {
		return page
	}

	return page.WithHeader("X-Robots-Tag", "noindex")
}

func text(value *string) string {
	if value == nil {
		return ""
	}

	return *value
}
