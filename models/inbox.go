package models

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base32"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"uuid"
)

// InboxKind is how much workflow an inbox has. A shared inbox, such as one for campaign replies, keeps
// conversations open or archived; a support inbox adds statuses, priority, assignees, numbers and automatic emails.
type InboxKind string

const (
	SharedInbox  InboxKind = "shared"
	SupportInbox InboxKind = "support"
)

// Inbox is an address people write to, such as support@acme.io, whose email lands in the app for the whole team.
type Inbox struct {
	ID          uuid.UUID `json:"id"`
	WorkspaceID uuid.UUID `json:"workspace_id"`
	// IdentityID is the domain the address is at; Sesame receives it at the domain's in. sub-domain.
	IdentityID uuid.UUID `json:"identity_id"`
	Name       string    `json:"name"`
	LocalPart  string    `json:"local_part"`
	Kind       InboxKind `json:"kind" db:",default"`
	// Forwarded addresses already get email elsewhere, which forwards a copy to Sesame.
	Forwarded     bool    `json:"forwarded"`
	Signature     *string `json:"signature"`
	AutoReply     bool    `json:"auto_reply" db:",default"`
	AutoReplyText *string `json:"auto_reply_text"`
	// CloseEmail tells the customer when their conversation is closed.
	CloseEmail     bool    `json:"close_email"`
	CloseEmailText *string `json:"close_email_text"`
	// ForwardCode and ForwardLink are what the forwarding provider sent to confirm the forward, so the owner can
	// finish it here.
	ForwardCode *string `json:"forward_code"`
	ForwardLink *string `json:"forward_link"`
	// ForwardSetUpAt is when someone said they'd set up the forward in their current email.
	ForwardSetUpAt     *time.Time `json:"forward_set_up_at"`
	ForwardConfirmedAt *time.Time `json:"forward_confirmed_at"`
	LastEmailAt        *time.Time `json:"last_email_at"`
	CreatedAt          time.Time  `json:"created_at"`
	UpdatedAt          time.Time  `json:"updated_at"`

	Workspace     *Workspace     `json:"workspace,omitzero" model:"belongs_to"`
	Identity      *Identity      `json:"identity,omitzero" model:"belongs_to"`
	Conversations []Conversation `json:"conversations,omitzero" model:"has_many"`
}

func (i *Inbox) Address(domain string) string {
	return i.LocalPart + "@" + domain
}

// ForSupport says whether the inbox has the support workflow: statuses, priority, assignees and automatic emails.
func (i *Inbox) ForSupport() bool {
	return i.Kind == SupportInbox
}

// ReceivingAddress is where SES receives the inbox's email.
func (i *Inbox) ReceivingAddress(domain *Identity) string {
	return i.LocalPart + "@" + domain.InboundDomain()
}

type Conversation struct {
	ID          uuid.UUID          `json:"id"`
	WorkspaceID uuid.UUID          `json:"workspace_id"`
	InboxID     uuid.UUID          `json:"inbox_id"`
	Number      int32              `json:"number"`
	Subject     string             `json:"subject"`
	Status      ConversationStatus `json:"status" db:",default"`
	Priority    Priority           `json:"priority" db:",default"`
	AssigneeID  *uuid.UUID         `json:"assignee_id"`
	ContactID   *uuid.UUID         `json:"contact_id"`
	// CampaignID is set when the conversation started as a reply to a campaign.
	CampaignID    *uuid.UUID `json:"campaign_id"`
	CustomerEmail string     `json:"customer_email"`
	CustomerName  *string    `json:"customer_name"`
	// Preview is the start of the latest message, for the list.
	Preview string `json:"preview" db:",default"`
	// LastFromUs means the latest message was ours, so the customer has the next word.
	LastFromUs bool `json:"last_from_us" db:",default"`
	// Unread is a conversation with news nobody on the team has opened yet.
	Unread        bool      `json:"unread" db:",default"`
	LastMessageAt time.Time `json:"last_message_at"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`

	Workspace *Workspace            `json:"workspace,omitzero" model:"belongs_to"`
	Inbox     *Inbox                `json:"inbox,omitzero" model:"belongs_to"`
	Assignee  *User                 `json:"assignee,omitzero" model:"belongs_to,foreign_key=assignee_id"`
	Contact   *Contact              `json:"contact,omitzero" model:"belongs_to"`
	Campaign  *Campaign             `json:"campaign,omitzero" model:"belongs_to"`
	Messages  []ConversationMessage `json:"messages,omitzero" model:"has_many"`
}

type ConversationStatus string

const (
	ConversationOpen ConversationStatus = "open"
	// ConversationWaiting is answered, until the customer writes back.
	ConversationWaiting ConversationStatus = "waiting"
	ConversationClosed  ConversationStatus = "closed"
	ConversationSpam    ConversationStatus = "spam"
)

type Priority string

const (
	NoPriority     Priority = "none"
	LowPriority    Priority = "low"
	MediumPriority Priority = "medium"
	HighPriority   Priority = "high"
	Urgent         Priority = "urgent"
)

type ConversationMessage struct {
	ID             uuid.UUID   `json:"id"`
	ConversationID uuid.UUID   `json:"conversation_id"`
	WorkspaceID    uuid.UUID   `json:"workspace_id"`
	Kind           MessageKind `json:"kind"`
	AuthorID       *uuid.UUID  `json:"author_id"`
	// AuthorLabel is who wrote a note or draft that no member did, such as Claude.
	AuthorLabel     *string               `json:"author_label"`
	FromEmail       string                `json:"from_email"`
	FromName        *string               `json:"from_name"`
	ToAddresses     db.JSON[[]string]     `json:"to_addresses"`
	CcAddresses     db.JSON[[]string]     `json:"cc_addresses"`
	Subject         string                `json:"subject"`
	Text            string                `json:"text"`
	HTML            *string               `json:"html" db:"html"`
	MessageIDHeader *string               `json:"-" db:"message_id_header"`
	InReplyTo       *string               `json:"-"`
	References      *string               `json:"-"`
	Verdicts        db.JSON[Verdicts]     `json:"verdicts"`
	Attachments     db.JSON[[]Attachment] `json:"attachments"`
	RawKey          *string               `json:"-"`
	MessageID       *uuid.UUID            `json:"message_id"`
	CreatedAt       time.Time             `json:"created_at"`
	UpdatedAt       time.Time             `json:"updated_at"`

	Conversation *Conversation `json:"conversation,omitzero" model:"belongs_to"`
	Author       *User         `json:"author,omitzero" model:"belongs_to,foreign_key=author_id"`
}

type MessageKind string

const (
	InboundMessage  MessageKind = "inbound"
	OutboundMessage MessageKind = "outbound"
	NoteMessage     MessageKind = "note"
	// DraftMessage is a reply an AI app wrote, waiting for a person to send it.
	DraftMessage MessageKind = "draft"
)

// Verdicts are the checks SES ran on a received email: only failures are worth showing.
type Verdicts struct {
	Spf   bool `json:"spf"`
	Dkim  bool `json:"dkim"`
	Dmarc bool `json:"dmarc"`
	Spam  bool `json:"spam"`
	Virus bool `json:"virus"`
}

type Attachment struct {
	Filename    string `json:"filename"`
	ContentType string `json:"content_type"`
	Size        int64  `json:"size"`
}

type SavedReply struct {
	ID          uuid.UUID `json:"id"`
	WorkspaceID uuid.UUID `json:"workspace_id"`
	Name        string    `json:"name"`
	Body        string    `json:"body"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`

	Workspace *Workspace `json:"workspace,omitzero" model:"belongs_to"`
}

func (SavedReply) TableName() string { return "saved_replies" }

// PreviewOf is the start of a message, on one line.
func PreviewOf(text string) string {
	preview := []rune(strings.Join(strings.Fields(text), " "))

	return string(preview[:min(len(preview), 200)])
}

// NextConversationNumber counts conversations per workspace, like #1042.
func NextConversationNumber(ctx context.Context, workspaceID uuid.UUID) (int32, error) {
	workspace := Workspace{ID: workspaceID}
	if err := model.Increment(ctx, &workspace, "conversation_count", 1); err != nil {
		return 0, err
	}

	return workspace.ConversationCount, nil
}

// Unanswered is the workspace's open conversations whose customer still waits for a word back, longest waiting
// first.
func Unanswered(workspace *Workspace) *model.Builder[Conversation] {
	return model.Related[Conversation](workspace, "conversations").
		WhereEq("status", ConversationOpen).
		WhereEq("last_from_us", false).
		OrderBy("last_message_at")
}

// Mentioning narrows the conversations to those whose subject, customer email or customer name contains text.
func Mentioning(query *model.Builder[Conversation], text string) *model.Builder[Conversation] {
	like := "%" + text + "%"

	return query.WhereGroup(func(q *model.Builder[Conversation]) *model.Builder[Conversation] {
		return q.WhereLike("subject", like, false).OrWhereLike("customer_email", like, false).OrWhereLike("customer_name", like, false)
	})
}

// UnreadIn counts conversations with news nobody on the team has opened, for the sidebar badge.
func UnreadIn(ctx context.Context, workspace *Workspace) (int, error) {
	return model.Query[Conversation]().
		WhereEq("workspace_id", workspace.ID).
		WhereEq("unread", true).
		WhereNe("status", ConversationSpam).
		Count(ctx)
}

// ManageInboxes covers creating and changing inboxes, for those who run the sending setup.
func ManageInboxes(workspace *Workspace) auth.Ability[User] {
	return roleAbility(workspace, "Only owners, admins and developers can add or change inboxes.", Owner, Admin, Developer)
}

// WorkConversations is for every member.
func WorkConversations(workspace *Workspace) auth.Ability[User] {
	return ViewWorkspace(workspace)
}

// ReplyToken is what a plus address points at: replies carry their conversation, campaign sends their campaign.
// A conversation token is signed (c1042-k3j9x2ab), because conversation numbers are easy to guess.
type ReplyToken struct {
	Conversation int32
	Signature    string
	Campaign     uuid.UUID
}

func ParseReplyToken(value string) (ReplyToken, bool) {
	if number, ok := strings.CutPrefix(value, "c"); ok {
		number, signature, _ := strings.Cut(number, "-")
		parsed, err := strconv.ParseInt(number, 10, 32)
		return ReplyToken{Conversation: int32(parsed), Signature: signature}, err == nil
	}
	if id, ok := strings.CutPrefix(value, "k"); ok {
		parsed, err := uuid.Parse(id)
		return ReplyToken{Campaign: parsed}, err == nil
	}

	return ReplyToken{}, false
}

func (t ReplyToken) Tag() string {
	if t.Conversation != 0 && t.Signature != "" {
		return fmt.Sprintf("c%d-%s", t.Conversation, t.Signature)
	}
	if t.Conversation != 0 {
		return fmt.Sprintf("c%d", t.Conversation)
	}

	return "k" + t.Campaign.String()
}

// SignedConversationToken is the reply token for a conversation in inbox, signed with the app key.
func SignedConversationToken(ctx context.Context, inbox *Inbox, number int32) (ReplyToken, error) {
	encrypter, err := crypt.From(ctx)
	if err != nil {
		return ReplyToken{}, err
	}

	return ReplyToken{Conversation: number, Signature: replySignature(encrypter.Keys()[0], inbox, number)}, nil
}

// SignedFor reports whether Sesame wrote this conversation token for inbox, under the current or a previous app key.
func (t ReplyToken) SignedFor(ctx context.Context, inbox *Inbox) bool {
	encrypter, err := crypt.From(ctx)
	if err != nil || t.Signature == "" {
		return false
	}

	return slices.ContainsFunc(encrypter.Keys(), func(key []byte) bool {
		return hmac.Equal([]byte(t.Signature), []byte(replySignature(key, inbox, t.Conversation)))
	})
}

func replySignature(key []byte, inbox *Inbox, number int32) string {
	mac := hmac.New(sha256.New, key)
	fmt.Fprintf(mac, "reply-token:%s:%d", inbox.ID, number)
	encoded := base32.StdEncoding.EncodeToString(mac.Sum(nil))

	return strings.ToLower(encoded[:8])
}

// ReplyAddress is where an answer to something we sent comes back, and what it belongs to: support+c1042@in.acme.io.
func ReplyAddress(ctx context.Context, inbox *Inbox, domain *Identity, token ReplyToken) (string, error) {
	replyDomain, err := domain.ReplyDomain(ctx)

	return inbox.LocalPart + "+" + token.Tag() + "@" + replyDomain, err
}

// WebhookData is what c.* webhooks carry.
func (c *Conversation) WebhookData() map[string]any {
	return map[string]any{
		"id":             c.ID,
		"number":         c.Number,
		"inbox_id":       c.InboxID,
		"subject":        c.Subject,
		"status":         c.Status,
		"priority":       c.Priority,
		"customer_email": c.CustomerEmail,
		"assignee_id":    c.AssigneeID,
	}
}
