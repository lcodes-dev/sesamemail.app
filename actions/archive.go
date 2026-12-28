package actions

import (
	"context"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/str"
	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"app/models"
)

// nobodysLink stands in for the links that are only one reader's, so they can be found and taken out.
const nobodysLink = "https://sesame.invalid/reader"

// OpenArchive makes the list's campaigns readable online, at an address it keeps.
func OpenArchive(ctx context.Context, workspace *models.Workspace, list *models.ContactList, indexable bool) error {
	values := db.Values{"archive_enabled": true, "archive_indexable": indexable}
	if list.ArchiveSlug == nil {
		slug := str.Slug(workspace.Name + " " + list.Name)
		taken, err := model.Query[models.ContactList]().WhereEq("archive_slug", slug).Exists(ctx)
		if err != nil {
			return err
		}
		if taken || slug == "" {
			slug = strings.Trim(slug+"-"+list.ID.String()[24:], "-")
		}
		values["archive_slug"] = slug
	}

	return model.Update(ctx, list, values)
}

// RenderForWeb is the campaign's email for somebody reading it online: no name, and no links to leave the list or change
// preferences, since those are one reader's own.
func RenderForWeb(ctx context.Context, campaign *models.Campaign) (Rendered, error) {
	version, err := model.Find[models.TemplateVersion](ctx, *campaign.TemplateVersionID)
	if err != nil {
		return Rendered{}, err
	}
	if campaign.SubjectOverride != nil {
		version.Subject = *campaign.SubjectOverride
	}
	if campaign.WinnerVariantID != nil {
		winner, err := model.Find[models.CampaignVariant](ctx, *campaign.WinnerVariantID)
		if err != nil {
			return Rendered{}, err
		}
		version.Subject = winner.Subject
	}
	rendered, err := RenderVersion(&version, ContactVars("", nil, nil, nobodysLink, nobodysLink))
	if err != nil {
		return rendered, err
	}
	rendered.HTML, err = withoutReaderLinks(rendered.HTML)

	return rendered, err
}

func withoutReaderLinks(source string) (string, error) {
	page, err := html.Parse(strings.NewReader(source))
	if err != nil {
		return "", err
	}
	readers := []*html.Node{}
	for node := range page.Descendants() {
		if node.Type != html.ElementNode || node.DataAtom != atom.A {
			continue
		}
		for _, attribute := range node.Attr {
			if attribute.Key == "href" && strings.HasPrefix(strings.TrimSpace(attribute.Val), nobodysLink) {
				readers = append(readers, node)
			}
		}
	}
	for _, node := range readers {
		tidyAround(node)
		node.Parent.RemoveChild(node)
	}
	var out strings.Builder
	if err := html.Render(&out, page); err != nil {
		return "", err
	}

	return strings.ReplaceAll(out.String(), nobodysLink, ""), nil
}

// separators are what footers put between links.
const separators = " \t\r\n\u00a0·•|–—-"

// tidyAround takes out the separators next to a link that would have nothing left to separate.
func tidyAround(link *html.Node) {
	before, after := textOf(link.PrevSibling), textOf(link.NextSibling)
	starts := link.PrevSibling == nil
	if before != nil {
		text := strings.TrimSpace(before.Data)
		starts = text == "" || strings.TrimRight(text, separators) != text
	}
	if after != nil && starts {
		after.Data = strings.TrimLeft(after.Data, separators)
	}
	if before != nil && (link.NextSibling == nil || after != nil && strings.TrimSpace(after.Data) == "" && after.NextSibling == nil) {
		before.Data = strings.TrimRight(before.Data, separators)
	}
}

func textOf(node *html.Node) *html.Node {
	if node == nil || node.Type != html.TextNode {
		return nil
	}

	return node
}
