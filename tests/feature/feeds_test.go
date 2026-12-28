package feature_test

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/notificationtest"

	"app/actions"
	"app/models"
	"app/notifications"
	"app/tests"
)

var blogNewsletters = laraveltest.Env(map[string]string{"SESAME_BLOG_NEWSLETTERS": "true"})

func TestBlogNewslettersStayAwayUntilSwitchedOn(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.Owner)
	list := models.ContactList{WorkspaceID: workspace.ID, Name: "News"}
	check(model.Create(client.Context(), &list))
	path := "/w/" + workspace.Slug + "/contact-lists/" + list.ID.String()

	if client.ActingAs(&user).Get(path).AssertInertia("contact_lists/Show").Prop[bool]("blog") {
		t.Error("the tab shows")
	}
	client.ActingAs(&user).PostJSON(path+"/feed", map[string]any{"url": "https://blog.example", "time_zone": "Europe/Rome"}).AssertNotFound()
}

func rss(titles ...string) string {
	var out strings.Builder
	out.WriteString(`<rss version="2.0"><channel><title>Acme blog</title>`)
	for _, title := range titles {
		out.WriteString("<item><title>" + title + "</title><link>https://blog.example/" + title + "</link><description>About {{ email }} *" + title + "*</description></item>")
	}

	return out.String() + `</channel></rss>`
}

// blog is a site whose feed a test can add posts to.
type blog struct {
	posts  []string
	status int
}

func newBlog(client *laraveltest.Client, posts ...string) *blog {
	b := &blog{posts: posts, status: http.StatusOK}
	httpclienttest.New(client).Respond("blog.example/*", httpclienttest.AnswerFunc(func(*httpclienttest.Request) httpclienttest.Answer {
		return httpclienttest.Text(rss(b.posts...)).WithStatus(b.status)
	}))

	return b
}

func connectFeed(client *laraveltest.Client, s *campaignSetup, changes db.Values) models.Feed {
	feed := must(actions.ConnectFeed(client.Context(), &s.workspace, &s.list, "https://blog.example/feed", "Europe/Rome"))
	if changes != nil {
		check(model.Update(client.Context(), &feed, changes))
	}

	return feed
}

func readFeed(client *laraveltest.Client, feed *models.Feed) []models.Campaign {
	check(model.Update(client.Context(), feed, db.Values{"next_at": client.Now().Add(-time.Second)}))
	client.Attempt(actions.ReadFeed{FeedID: feed.ID}).AssertSucceeded()
	client.Refresh(feed)

	return must(model.Query[models.Campaign]().WhereEq("feed_id", feed.ID).OrderBy("created_at").Get(client.Context()))
}

func TestAWeeklyDigestWaitsForSomebodyToSendIt(t *testing.T) {
	client := tests.New(t, blogNewsletters)
	s := setupCampaign(client)
	b := newBlog(client, "Old")
	told := notificationtest.New(client)
	owner := client.ActingAs(&s.owner)
	owner.PostJSON("/w/"+s.workspace.Slug+"/contact-lists/"+s.list.ID.String()+"/feed", map[string]any{"url": "https://blog.example/feed", "time_zone": "Europe/Rome"})
	feed := must(model.Query[models.Feed]().First(client.Context()))
	if feed.Mode != models.WeeklyDigest || feed.AutoSend || feed.FromAddress != "news@acme.io" {
		t.Errorf("feed = %+v", feed)
	}

	if made := readFeed(client, &feed); len(made) != 0 {
		t.Errorf("made %d issues from posts older than the connection", len(made))
	}
	b.posts = []string{"New", "Newer", "Old"}
	made := readFeed(client, &feed)
	if len(made) != 1 || made[0].Status != models.CampaignDraft || made[0].Name != "New, and 1 more" {
		t.Fatalf("made = %+v", made)
	}
	told.AssertSentTo[notifications.Notice](&s.owner)
	version := must(model.Find[models.TemplateVersion](client.Context(), made[0].TemplateVersionID))
	if strings.Contains(version.HTML, "Old") || !strings.Contains(version.HTML, "About &#123;&#123; email }} *New*") {
		t.Errorf("html = %s", version.HTML)
	}
	if made := readFeed(client, &feed); len(made) != 1 {
		t.Errorf("the same posts made %d issues", len(made))
	}

	owner.PostJSON(campaignPath(&s.workspace, &made[0])+"/launches", nil)
	if campaign := reloadCampaign(client, &made[0]); campaign.Status != models.CampaignSending {
		t.Errorf("status = %s", campaign.Status)
	}
}

func TestEditsMadeInReviewGoOut(t *testing.T) {
	client := tests.New(t, blogNewsletters)
	s := setupCampaign(client)
	b := newBlog(client)
	feed := connectFeed(client, &s, nil)
	b.posts = []string{"New"}
	campaign := readFeed(client, &feed)[0]

	template := must(model.Find[models.Template](client.Context(), *feed.TemplateID))
	client.ActingAs(&s.owner).PutJSON(templatePath(&s.workspace, &template), map[string]any{"subject": "Better", "markdown": "Hello"})

	version := must(model.Find[models.TemplateVersion](client.Context(), reloadCampaign(client, &campaign).TemplateVersionID))
	if version.Subject != "Better" {
		t.Errorf("subject = %s", version.Subject)
	}
}

func TestEveryPostCanGoOutOnItsOwn(t *testing.T) {
	client := tests.New(t, blogNewsletters)
	s := setupCampaign(client)
	b := newBlog(client)
	feed := connectFeed(client, &s, db.Values{"mode": models.EveryPost, "auto_send": true})
	b.posts = []string{"Two", "One"}

	made := readFeed(client, &feed)

	if len(made) != 2 || made[0].Name != "One" || made[0].Status != models.CampaignSending || made[1].Status != models.CampaignSending {
		t.Errorf("made = %+v", made)
	}
}

func TestAFeedThatStopsAnsweringTriesAgainAndSaysSo(t *testing.T) {
	client := tests.New(t, blogNewsletters)
	s := setupCampaign(client)
	b := newBlog(client)
	feed := connectFeed(client, &s, nil)
	told := notificationtest.New(client)
	b.status = http.StatusNotFound

	readFeed(client, &feed)
	if feed.Problem == nil || !strings.Contains(*feed.Problem, "Not Found") || feed.NextAt.After(client.Now().Add(time.Hour)) {
		t.Errorf("problem = %v, next %s", feed.Problem, feed.NextAt)
	}
	told.AssertNothingSent()
	for range 23 {
		readFeed(client, &feed)
	}
	told.AssertSentTimes[notifications.Notice](1)

	b.status = http.StatusOK
	if readFeed(client, &feed); feed.Problem != nil {
		t.Errorf("problem = %s", *feed.Problem)
	}
}

func TestDigestsKeepTheirHourWhereTheOwnerIs(t *testing.T) {
	feed := models.Feed{Mode: models.WeeklyDigest, Weekday: 1, Hour: 9, TimeZone: "Europe/Rome"}

	// The clocks in Rome go forward on Sunday March 28, 2027.
	next := feed.Next(time.Date(2027, 3, 22, 8, 0, 0, 0, time.UTC))
	if want := time.Date(2027, 3, 29, 7, 0, 0, 0, time.UTC); !next.Equal(want) {
		t.Errorf("next = %s", next.UTC())
	}
}
