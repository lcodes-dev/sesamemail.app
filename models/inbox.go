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

	"go.laravel.com/crypt"
	"go.laravel.com/date"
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
	Unread bool `json:"unread" db:",default"`
	// DraftPreview and DraftAuthor are the team's unsaved draft, filled in for the list.
	DraftPreview  string    `json:"draft_preview,omitempty" db:"-"`
	DraftAuthor   string    `json:"draft_author,omitempty" db:"-"`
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
	// FilesGone is set once the bucket has deleted the original email, and the files with it.
	FilesGone bool       `json:"files_gone"`
	MessageID *uuid.UUID `json:"message_id"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt time.Time  `json:"updated_at"`

	Conversation *Conversation `json:"conversation,omitzero" model:"belongs_to"`
	Author       *User         `json:"author,omitzero" model:"belongs_to,foreign_key=author_id"`
}

// HeldEmail is mail that arrived while the workspace's plan had no Inbox. It's kept, raw, out of sight, and filed
// into its inboxes once Inbox is back in the plan.
type HeldEmail struct {
	ID                 uuid.UUID         `json:"id"`
	WorkspaceID        uuid.UUID         `json:"workspace_id"`
	ConnectionRegionID uuid.UUID         `json:"connection_region_id"`
	ObjectKey          string            `json:"-"`
	Recipients         db.JSON[[]string] `json:"-"`
	Verdicts           db.JSON[Verdicts] `json:"-"`
	Raw                []byte            `json:"-"`
	CreatedAt          time.Time         `json:"created_at"`
	UpdatedAt          time.Time         `json:"updated_at"`
}

type MessageKind string

const (
	InboundMessage  MessageKind = "inbound"
	OutboundMessage MessageKind = "outbound"
	NoteMessage     MessageKind = "note"
)

// Verdicts are the checks SES ran on a received email: only failures are worth showing.
type Verdicts struct {
	Spf   bool `json:"spf"`
	Dkim  bool `json:"dkim"`
	Dmarc bool `json:"dmarc"`
	Spam  bool `json:"spam"`
	Virus bool `json:"virus"`
}

// Attachment is a file of a message. One we received stays in the original email, in the account's bucket; one we
// sent is on the app's storage disk.
type Attachment struct {
	Filename    string `json:"filename"`
	ContentType string `json:"content_type"`
	Size        int64  `json:"size"`
	// Part is the file's place in the original email. Emails received before Sesame kept it have none.
	Part *int `json:"part,omitempty"`
	// ContentID is what the message's HTML shows the file by, as in <img src="cid:logo">.
	ContentID string `json:"content_id,omitempty"`
	// Inline files show in the message itself, so they aren't listed under it.
	Inline bool `json:"inline,omitempty"`
	// Path is where a file we sent is on the storage disk.
	Path string `json:"path,omitempty"`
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

// ConversationDraft is the shared unsaved reply on a conversation, kept so anyone on the team can pick it up.
type ConversationDraft struct {
	ID             uuid.UUID  `json:"id"`
	ConversationID uuid.UUID  `json:"conversation_id"`
	WorkspaceID    uuid.UUID  `json:"workspace_id"`
	AuthorID       *uuid.UUID `json:"author_id"`
	Source         string     `json:"source" db:",default"`
	Body           string     `json:"body"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`

	Author *User `json:"author,omitzero" model:"belongs_to,foreign_key=author_id"`
}

func UpsertConversationDraft(ctx context.Context, conversationID, workspaceID, authorID uuid.UUID, source, body string) (ConversationDraft, error) {
	now := date.Now(ctx)
	id := uuid.NewV7()
	_, err := db.Exec(ctx, `
		insert into conversation_drafts (id, conversation_id, workspace_id, author_id, source, body, created_at, updated_at)
		values (?, ?, ?, ?, ?, ?, ?, ?)
		on conflict (conversation_id) do update set
			author_id = excluded.author_id,
			source = excluded.source,
			body = excluded.body,
			updated_at = excluded.updated_at`,
		id, conversationID, workspaceID, authorID, source, body, now, now)
	if err != nil {
		return ConversationDraft{}, err
	}

	return ConversationDraft{
		ID: id, ConversationID: conversationID, WorkspaceID: workspaceID, AuthorID: &authorID,
		Source: source, Body: body, CreatedAt: now, UpdatedAt: now,
	}, nil
}

func DeleteConversationDraft(ctx context.Context, conversationID uuid.UUID) error {
	_, err := db.Table("conversation_drafts").WhereEq("conversation_id", conversationID).Delete(ctx)

	return err
}

// DraftPreview is what a conversation's list row shows of its shared draft.
type DraftPreview struct {
	Body       string
	AuthorName string
}

// DraftPreviewsOf loads the shared drafts for a page of conversations in one batch.
func DraftPreviewsOf(ctx context.Context, conversationIDs []uuid.UUID) (map[uuid.UUID]DraftPreview, error) {
	previews := make(map[uuid.UUID]DraftPreview, len(conversationIDs))
	if len(conversationIDs) == 0 {
		return previews, nil
	}
	drafts, err := model.Query[ConversationDraft]().
		With("author").
		WhereIn("conversation_id", conversationIDs).
		Get(ctx)
	if err != nil {
		return nil, err
	}
	for _, draft := range drafts {
		author := ""
		if draft.Author != nil {
			author = firstName(draft.Author.Name)
		}
		previews[draft.ConversationID] = DraftPreview{Body: PreviewOf(draft.Body), AuthorName: author}
	}

	return previews, nil
}

func firstName(name string) string {
	fields := strings.Fields(name)
	if len(fields) == 0 {
		return ""
	}

	return fields[0]
}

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

// UnreadIn counts conversations with news nobody on the team has opened, for the sidebar badge.
func UnreadIn(ctx context.Context, workspace *Workspace) (int, error) {
	return model.Query[Conversation]().
		WhereEq("workspace_id", workspace.ID).
		WhereEq("unread", true).
		WhereNe("status", ConversationSpam).
		Count(ctx)
}

// OldestUnanswered returns the workspace's open conversations that have waited longest for a reply.
func OldestUnanswered(workspace *Workspace) *model.Builder[Conversation] {
	return model.Related[Conversation](workspace, "conversations").
		WhereEq("status", ConversationOpen).
		WhereEq("last_from_us", false).
		OrderBy("last_message_at")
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
