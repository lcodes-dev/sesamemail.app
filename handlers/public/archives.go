package public

import (
	"encoding/xml"
	"html"
	"strings"
	"time"

	"go.laravel.com/head"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/urls"
	"go.laravel.com/web"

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

// Show is an issue as it was sent, minus what belongs to one reader, on its own page or inside the archive's.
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
	if r.URL.Query().Get("inline") != "" {
		return indexing(issue(strings.Replace(rendered.HTML, "<head>", `<head><base target="_blank"><style>body{margin:16px}</style>`, 1), "'self'", "allow-same-origin"), &list)
	}
	top := `<div style="font:14px/1.4 system-ui,sans-serif;padding:12px 16px;border-bottom:1px solid #e5ded4;background:#faf6f0;text-align:center">` +
		`<a style="color:#3b2b2d;font-weight:600;text-decoration:none" href="/a/` + *list.ArchiveSlug + `">` + html.EscapeString(list.Name) + `: all issues</a></div>`
	page := strings.Replace(rendered.HTML, "<head>", `<head><meta name="viewport" content="width=device-width, initial-scale=1"><style>body{margin:0}</style><title>`+html.EscapeString(rendered.Subject)+`</title>`, 1)
	if at := strings.Index(page, "<body"); at >= 0 {
		if end := strings.Index(page[at:], ">"); end >= 0 {
			page = page[:at+end+1] + top + page[at+end+1:]
		}
	}

	return indexing(issue(page, "'none'", "allow-top-navigation-by-user-activation"), &list)
}

// issue is the email's own HTML, which runs no scripts. The archive page only measures the height of the one it frames.
func issue(page, framedBy, allow string) *web.Response {
	return web.HTML(page).
		WithHeader("Content-Security-Policy", "default-src 'none'; img-src https: data:; style-src 'unsafe-inline' https:; font-src https:; frame-ancestors "+framedBy+"; sandbox allow-popups allow-popups-to-escape-sandbox "+allow).
		WithHeader("Referrer-Policy", "no-referrer")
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

func issuesOf(r *web.Request, list *models.ContactList, most int) ([]models.PublishedIssue, error) {
	issues, err := models.PublishedIssuesOf(r, list.ID, most)
	for i := range issues {
		rendered, renderErr := actions.RenderParts(issues[i].Subject, "", nil, actions.ContactVars("", nil, nil, "", ""))
		if renderErr == nil {
			issues[i].Subject = rendered.Subject
		}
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
