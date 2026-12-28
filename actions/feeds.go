package actions

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/queue"
	"go.laravel.com/urls"
	"go.laravel.com/web"
	"uuid"

	"app/billing"
	"app/feeds"
	"app/links"
	"app/markdown"
	"app/models"
	"app/notifications"
	"app/services"
)

const (
	// digestItems is how many posts a digest shows at most, the newest ones.
	digestItems = 10
	// issuesAtOnce stops a site that republishes everything from filling inboxes.
	issuesAtOnce = 3
	// failuresToTell is about a day of hourly tries.
	failuresToTell = 24
)

// ConnectFeed starts making campaigns for the list from what the site publishes from now on.
func ConnectFeed(ctx context.Context, workspace *models.Workspace, list *models.ContactList, address, timeZone string) (models.Feed, error) {
	from, err := feedSender(ctx, workspace, list)
	if err != nil {
		return models.Feed{}, err
	}
	read, err := feeds.Read(ctx, services.From(ctx).Outbound, address)
	if unreadable, ok := errors.AsType[feeds.Unreadable](err); ok {
		return models.Feed{}, Invalid("url", string(unreadable))
	} else if err != nil {
		return models.Feed{}, err
	}
	feed := models.Feed{
		WorkspaceID: workspace.ID, ListID: list.ID, URL: read.URL, Title: clip(read.Title, 255),
		Mode: models.WeeklyDigest, Weekday: int(time.Monday), Hour: 9, TimeZone: timeZone, FromAddress: from, ReadAt: new(date.Now(ctx)),
	}
	feed.NextAt = feed.Next(date.Now(ctx))

	return feed, db.Transaction(ctx, func(ctx context.Context) error {
		if err := model.Create(ctx, &feed); err != nil {
			return err
		}

		return markSeen(ctx, &feed, read.Items)
	})
}

// feedSender is the address the list already sends from, or the first one that can send.
func feedSender(ctx context.Context, workspace *models.Workspace, list *models.ContactList) (string, error) {
	if list.FromAddress != nil {
		return *list.FromAddress, nil
	}
	senders, err := models.SenderOptions(ctx, workspace)
	if err != nil {
		return "", err
	}
	for _, sender := range senders {
		if sender.Verified && len(sender.Addresses) > 0 {
			return sender.Addresses[0], nil
		}
	}

	return "", Invalid("url", "Add an address to send from first, under Addresses.")
}

func markSeen(ctx context.Context, feed *models.Feed, items []feeds.Item) error {
	rows := make([]db.Values, len(items))
	for i, item := range items {
		rows[i] = db.Values{"feed_id": feed.ID, "key": clip(item.Key, 255), "title": item.Title, "created_at": date.Now(ctx)}
	}
	_, err := db.Table("feed_items").InsertOrIgnore(ctx, rows...)

	return err
}

// ReadDueFeeds queues every feed whose time has come.
func ReadDueFeeds(ctx context.Context) error {
	if !services.From(ctx).Sesame.BlogNewsletters {
		return nil
	}
	due, err := model.Query[models.Feed]().Where("next_at", "<=", date.Now(ctx)).Pluck[uuid.UUID](ctx, "id")
	if err != nil {
		return err
	}
	for _, id := range due {
		if _, err := queue.Dispatch(ctx, ReadFeed{FeedID: id}); err != nil {
			return err
		}
	}

	return nil
}

// ReadFeed makes campaigns out of what's new in a feed.
type ReadFeed struct {
	FeedID uuid.UUID `json:"feed_id"`
}

func (ReadFeed) JobName() string { return "feeds.read" }

func (ReadFeed) JobOptions() queue.Options { return queue.Options{Tries: 1, Timeout: time.Minute} }

func (j ReadFeed) Handle(ctx context.Context) error {
	if !services.From(ctx).Sesame.BlogNewsletters {
		return nil
	}
	feed, err := model.Query[models.Feed]().With("workspace", "list").WhereEq("id", j.FeedID).First(ctx)
	if db.IsNotFound(err) {
		return nil
	} else if err != nil {
		return err
	}
	now := date.Now(ctx)
	if feed.NextAt.After(now) {
		return nil
	}
	gate, err := billing.GateOf(ctx, feed.Workspace)
	if err != nil {
		return err
	}
	if !gate.Has(models.Marketing) {
		return model.Update(ctx, &feed, db.Values{"next_at": feed.Next(now), "problem": billing.MarketingRequired})
	}
	read, err := feeds.Read(ctx, services.From(ctx).Outbound, feed.URL)
	if err == nil {
		err = makeNewIssues(ctx, &feed, read.Items)
	}
	if problem := feedProblem(err); problem != "" {
		return feedFailed(ctx, &feed, problem)
	}

	return err
}

// feedProblem is an error its owner can do something about, or "".
func feedProblem(err error) string {
	if unreadable, ok := errors.AsType[feeds.Unreadable](err); ok {
		return string(unreadable)
	}
	if invalid, ok := errors.AsType[*web.InputError](err); ok {
		return invalid.Fields[0].Messages[0]
	}

	return ""
}

func feedFailed(ctx context.Context, feed *models.Feed, problem string) error {
	err := model.Update(ctx, feed, db.Values{"next_at": feed.Retry(date.Now(ctx)), "problem": problem, "failures": feed.Failures + 1})
	if err != nil || feed.Failures != failuresToTell {
		return err
	}

	return tellAboutFeed(ctx, feed, notifications.Notice{
		Subject: "No newsletter from " + feed.Title + " since yesterday",
		Title:   "Sesame can’t make issues from " + feed.Title,
		Body:    []string{problem, "It keeps trying every hour."},
		Action:  "Open the list",
	}, nil)
}

// makeNewIssues turns the items the feed didn't have before into campaigns. The feed's row is locked, so an item never
// becomes two issues.
func makeNewIssues(ctx context.Context, feed *models.Feed, items []feeds.Item) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		now := date.Now(ctx)
		locked, err := model.Query[models.Feed]().With("workspace", "list").WhereEq("id", feed.ID).LockForNoKeyUpdate().First(ctx)
		if err != nil || locked.NextAt.After(now) {
			return err
		}
		keys := make([]string, len(items))
		for i, item := range items {
			keys[i] = clip(item.Key, 255)
		}
		seen, err := models.SeenItems(ctx, feed.ID, keys)
		if err != nil {
			return err
		}
		fresh := []feeds.Item{}
		for i, item := range items {
			if !seen[keys[i]] {
				fresh = append(fresh, item)
			}
		}
		if err := makeIssues(ctx, &locked, fresh); err != nil {
			return err
		}
		if err := markSeen(ctx, &locked, fresh); err != nil {
			return err
		}

		return model.Update(ctx, &locked, db.Values{"next_at": locked.Next(now), "read_at": now, "problem": nil, "failures": 0})
	})
}

func makeIssues(ctx context.Context, feed *models.Feed, fresh []feeds.Item) error {
	if len(fresh) == 0 {
		return nil
	}
	if feed.Mode != models.EveryPost {
		return deliverIssue(ctx, feed, fresh[:min(len(fresh), digestItems)])
	}
	for i := min(len(fresh), issuesAtOnce) - 1; i >= 0; i-- {
		if err := deliverIssue(ctx, feed, fresh[i:i+1]); err != nil {
			return err
		}
	}

	return nil
}

// deliverIssue makes an issue and sends it, or asks the owners to look at it first.
func deliverIssue(ctx context.Context, feed *models.Feed, items []feeds.Item) error {
	campaign, err := makeIssue(ctx, feed, items)
	if err != nil {
		return err
	}
	if !feed.AutoSend {
		return askForReview(ctx, feed, &campaign, "")
	}

	return sendIssue(ctx, feed, &campaign)
}

// TryFeed makes a draft from the newest posts right away, to see what issues look like. It doesn't count as the
// feed's next issue.
func TryFeed(ctx context.Context, feed *models.Feed) (models.Campaign, error) {
	read, err := feeds.Read(ctx, services.From(ctx).Outbound, feed.URL)
	if problem := feedProblem(err); problem != "" {
		return models.Campaign{}, Invalid("feed", problem)
	} else if err != nil {
		return models.Campaign{}, err
	}
	if len(read.Items) == 0 {
		return models.Campaign{}, Invalid("feed", "The feed has no posts yet.")
	}
	most := 5
	if feed.Mode == models.EveryPost {
		most = 1
	}

	return db.TransactionValue(ctx, func(ctx context.Context) (models.Campaign, error) {
		return makeIssue(ctx, feed, read.Items[:min(len(read.Items), most)])
	})
}

func makeIssue(ctx context.Context, feed *models.Feed, items []feeds.Item) (models.Campaign, error) {
	sender, err := model.Related[models.Identity](feed.Workspace, "identities").Scope(models.SendsAs(feed.FromAddress)).First(ctx)
	if db.IsNotFound(err) {
		return models.Campaign{}, Invalid("from_address", feed.FromAddress+" isn't a verified sender of this workspace.")
	} else if err != nil {
		return models.Campaign{}, err
	}
	version, err := writeIssue(ctx, feed, items)
	if err != nil {
		return models.Campaign{}, err
	}
	campaign := models.Campaign{
		WorkspaceID: feed.WorkspaceID, Name: clip(issueTitle(items), 255), Status: models.CampaignDraft, ListID: &feed.ListID,
		TemplateVersionID: &version.ID, FromAddress: feed.FromAddress, IdentityID: &sender.ID, Region: sender.Region,
		SegmentID: feed.SegmentID, FeedID: &feed.ID,
		LinkTags: linkTags(&links.Tags{Mode: links.AddMissing, Source: "newsletter", Medium: "email"}),
	}
	if feed.List.ArchiveEnabled {
		campaign.PublishedAt = new(date.Now(ctx))
	}

	return campaign, model.Create(ctx, &campaign)
}

// sendIssue sends an issue nobody has to look at. When something keeps it from going out, it waits as a draft instead.
func sendIssue(ctx context.Context, feed *models.Feed, campaign *models.Campaign) error {
	version, err := model.Find[models.TemplateVersion](ctx, *campaign.TemplateVersionID)
	if err != nil {
		return err
	}
	template, err := model.Find[models.Template](ctx, version.TemplateID)
	if err != nil {
		return err
	}
	if err := Approve(ctx, &template, &version, nil); err != nil {
		return err
	}
	sender, reason, err := campaignReady(ctx, campaign)
	if err != nil {
		return err
	}
	if reason != "" {
		return askForReview(ctx, feed, campaign, reason)
	}
	if err := model.Update(ctx, campaign, db.Values{"sends_broken_links": true}); err != nil {
		return err
	}

	return LaunchCampaign(ctx, campaign, &sender)
}

func askForReview(ctx context.Context, feed *models.Feed, campaign *models.Campaign, reason string) error {
	notice := notifications.Notice{
		Subject: "Ready to send: “" + campaign.Name + "”",
		Title:   "A new issue is waiting for you",
		Body:    []string{"Sesame made “" + campaign.Name + "” from " + feed.Title + ". It goes to " + feed.List.Name + " once you send it."},
		Action:  "Look at it",
	}
	if reason != "" {
		notice.Subject, notice.Title = "Not sent: “"+campaign.Name+"”", "An issue couldn’t go out"
		notice.Body = []string{reason, "“" + campaign.Name + "” waits as a draft. Send it once that’s fixed."}
	}

	return tellAboutFeed(ctx, feed, notice, campaign)
}

func tellAboutFeed(ctx context.Context, feed *models.Feed, notice notifications.Notice, campaign *models.Campaign) (err error) {
	if campaign != nil {
		notice.URL, err = urls.Route(ctx, "campaigns.show", "workspace", feed.Workspace.Slug, "campaign", campaign.ID)
	} else {
		notice.URL, err = urls.Route(ctx, "contact-lists.show", "workspace", feed.Workspace.Slug, "contact_list", feed.ListID)
	}
	if err != nil {
		return err
	}

	return notifications.TellOwners(ctx, feed.Workspace, notice)
}

// writeIssue saves the posts as the next version of the feed's own email.
func writeIssue(ctx context.Context, feed *models.Feed, items []feeds.Item) (models.TemplateVersion, error) {
	draft := Draft{Subject: withoutJinja(clip(issueTitle(items), 200)), Markdown: new(issueText(items)), Note: new("From " + feed.Title)}
	if feed.TemplateID != nil {
		template, err := model.Find[models.Template](ctx, *feed.TemplateID)
		if err != nil {
			return models.TemplateVersion{}, err
		}

		return SaveVersion(ctx, &template, draft, Author{})
	}
	template, version, err := CreateTemplate(ctx, feed.Workspace, Author{}, NewTemplate{
		Name: feed.Title, Kind: models.TemplateMarketing, Format: models.FormatMarkdown, Draft: draft,
	})
	if err != nil {
		return version, err
	}

	return version, model.Update(ctx, feed, db.Values{"template_id": template.ID})
}

func issueTitle(items []feeds.Item) string {
	if len(items) == 1 {
		return items[0].Title
	}

	return fmt.Sprintf("%s, and %d more", items[0].Title, len(items)-1)
}

func issueText(items []feeds.Item) string {
	var out strings.Builder
	for i, item := range items {
		if i > 0 {
			out.WriteString("---\n\n")
		}
		link := markdownURL(item.Link)
		heading := "##"
		if len(items) == 1 {
			heading = "#"
		}
		fmt.Fprintf(&out, "%s [%s](%s)\n\n", heading, markdown.Escape(item.Title), link)
		if item.Image != "" {
			fmt.Fprintf(&out, "![](%s)\n\n", markdownURL(item.Image))
		}
		if item.Excerpt != "" {
			out.WriteString(markdown.Escape(item.Excerpt) + "\n\n")
		}
		if len(items) == 1 {
			fmt.Fprintf(&out, "[Read more]{.button}(%s)\n\n", link)
		} else {
			fmt.Fprintf(&out, "[Read more](%s)\n\n", link)
		}
	}

	return out.String()
}

// markdownURL encodes what would end a Markdown link early or start a Jinja tag.
func markdownURL(address string) string {
	return strings.NewReplacer("(", "%28", ")", "%29", "<", "%3C", ">", "%3E", "{", "%7B", "}", "%7D", "\\", "%5C", " ", "%20", "\n", "").Replace(address)
}

// withoutJinja keeps somebody else's braces from being read as a template's.
func withoutJinja(text string) string {
	return strings.NewReplacer("{", "(", "}", ")").Replace(text)
}

func clip(text string, most int) string {
	runes := []rune(text)

	return string(runes[:min(len(runes), most)])
}
