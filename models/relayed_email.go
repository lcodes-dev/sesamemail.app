package models

import (
	"strings"
	"time"

	"go.laravel.com/db"
	"uuid"
)

// RelayedEmail is a bulk email another app wrote and sends through Sesame. Its campaign has no list or template: the
// app names the people, each with values of their own.
type RelayedEmail struct {
	ID         uuid.UUID               `json:"id"`
	CampaignID uuid.UUID               `json:"campaign_id"`
	Digest     string                  `json:"digest"`
	Content    db.JSON[RelayedContent] `json:"content"`
	CreatedAt  time.Time               `json:"created_at"`
}

type RelayedContent struct {
	Relayed
	From    string      `json:"from"`
	ReplyTo []string    `json:"reply_to"`
	Subject string      `json:"subject"`
	HTML    *string     `json:"html"`
	Text    *string     `json:"text"`
	Headers [][2]string `json:"headers"`
	Files   []File      `json:"files"`
	// Opens and Clicks say what the app wants tracked.
	Opens  bool `json:"opens"`
	Clicks bool `json:"clicks"`
}

// Relayed is what an app attached to an email to recognise it by in events.
type Relayed struct {
	// ID is the Message-Id the app was given, or gave.
	ID        string            `json:"id"`
	Domain    string            `json:"domain"`
	Tags      []string          `json:"tags"`
	Variables map[string]string `json:"variables"`
}

// Compose is the email with fill applied to what it says and header to its headers.
func (c RelayedContent) Compose(fill, header func(string) string) Payload {
	payload := Payload{
		From: c.From, ReplyTo: c.ReplyTo, Subject: strings.Join(strings.Fields(fill(c.Subject)), " "),
		Files: c.Files, Marketing: true, Untracked: !c.Opens,
	}
	if c.HTML != nil {
		payload.HTML = new(fill(*c.HTML))
	}
	if c.Text != nil {
		payload.Text = new(fill(*c.Text))
	}
	for _, line := range c.Headers {
		if value := header(line[1]); value != "" {
			payload.Headers = append(payload.Headers, [2]string{line[0], value})
		}
	}

	return payload
}

// RelayOptOut is somebody who asked, on Sesame's own page, not to get what other apps send in bulk any more.
type RelayOptOut struct {
	ID          uuid.UUID `json:"id"`
	WorkspaceID uuid.UUID `json:"workspace_id"`
	Email       string    `json:"email"`
	// CampaignRecipientID is the email they left from.
	CampaignRecipientID *uuid.UUID `json:"campaign_recipient_id"`
	CreatedAt           time.Time  `json:"created_at"`
}

// Relayed says whether another app wrote the campaign and picked its people.
func (c *Campaign) Relayed() bool { return c.RelayKey != nil }
