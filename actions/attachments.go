package actions

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"slices"
	"strconv"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/storage"
	"go.laravel.com/web"
	"uuid"

	"app/aws"
	"app/email"
	"app/models"
	"app/services"
)

// MaxAttachmentBytes is how much the files of one reply can add up to: most providers refuse bigger emails.
const MaxAttachmentBytes = 25 << 20

// attachmentsFolder holds the files a workspace sent.
func attachmentsFolder(workspaceID uuid.UUID) string {
	return "attachments/" + workspaceID.String()
}

// StoreAttachments puts the files of a reply on the storage disk, after checking that email providers take them.
func StoreAttachments(ctx context.Context, workspaceID uuid.UUID, uploads []*web.Upload) ([]models.Attachment, error) {
	var total int64
	for _, upload := range uploads {
		if refused := email.RefusedType(upload.Name); refused != "" {
			return nil, Invalid("attachments", "Email providers refuse ."+refused+" files. Remove it, or send a link instead.")
		}
		total += upload.Size
	}
	if total > MaxAttachmentBytes {
		return nil, Invalid("attachments", fmt.Sprintf("Files can add up to %d MB per reply. Remove one, or send a link instead.", MaxAttachmentBytes>>20))
	}

	attachments := []models.Attachment{}
	folder := attachmentsFolder(workspaceID) + "/" + uuid.NewV7().String()
	for i, upload := range uploads {
		path, err := upload.StoreAs(ctx, storage.From(ctx), folder, strconv.Itoa(i))
		if err != nil {
			DeleteAttachments(ctx, attachments)
			return nil, err
		}
		attachments = append(attachments, models.Attachment{
			Filename: upload.Name, ContentType: upload.ContentType(), Size: upload.Size, Path: path,
		})
	}

	return attachments, nil
}

// DeleteAttachments deletes the files of replies that are gone, or never went out. One that can't be deleted is only
// logged.
func DeleteAttachments(ctx context.Context, attachments []models.Attachment) {
	var paths []string
	for _, attachment := range attachments {
		if attachment.Path != "" {
			paths = append(paths, attachment.Path)
		}
	}
	if len(paths) == 0 {
		return
	}
	if err := storage.DeleteMany(ctx, paths); err != nil {
		slog.WarnContext(ctx, "couldn't delete the files of a reply", "error", err)
	}
}

type ConversationAttachment struct {
	models.Attachment
	Body []byte
}

// ErrAttachmentGone means the file isn't kept any more.
var ErrAttachmentGone = errors.New("the file is no longer available")

// FetchConversationAttachment reads a file of the message: one we sent from the storage disk, one we received back out
// of the original email in S3.
func FetchConversationAttachment(ctx context.Context, conversation *models.Conversation, messageID uuid.UUID, index int) (*ConversationAttachment, error) {
	message, err := model.Related[models.ConversationMessage](conversation, "messages").WhereEq("id", messageID).First(ctx)
	if err != nil {
		return nil, err
	}
	if index < 0 || index >= len(message.Attachments.V) {
		return nil, &web.Error{Status: http.StatusNotFound}
	}
	wanted := message.Attachments.V[index]
	if wanted.Path != "" {
		body, err := storage.Get(ctx, wanted.Path)
		if errors.Is(err, fs.ErrNotExist) {
			err = ErrAttachmentGone
		}
		return &ConversationAttachment{wanted, body}, err
	}

	parsed, err := originalEmail(ctx, conversation, &message)
	if err != nil {
		return nil, err
	}
	part := partOf(parsed, wanted, index)
	if part == nil {
		return nil, &web.Error{Status: http.StatusNotFound}
	}

	return &ConversationAttachment{wanted, part.Body}, nil
}

func originalEmail(ctx context.Context, conversation *models.Conversation, message *models.ConversationMessage) (*email.Parsed, error) {
	loaded := *conversation
	if err := model.Load(ctx, &loaded, "inbox.identity.connection_region"); err != nil {
		return nil, err
	}
	region := loaded.Inbox.Identity.ConnectionRegion
	if message.RawKey == nil || region.InboundBucket == nil {
		return nil, ErrAttachmentGone
	}
	driver, err := services.From(ctx).AWS()
	if err != nil {
		return nil, err
	}
	raw, err := driver.InboundObject(ctx, region.Target(), *region.InboundBucket, *message.RawKey)
	if errors.Is(err, aws.ErrObjectGone) {
		if err := model.Update(ctx, message, db.Values{"files_gone": true}); err != nil {
			return nil, err
		}
		return nil, ErrAttachmentGone
	}
	if err != nil {
		return nil, err
	}
	parsed, ok := email.Parse(raw)
	if !ok {
		return nil, ErrAttachmentGone
	}

	return parsed, nil
}

// partOf finds the wanted file in the original email. Emails received before Sesame kept each file's place are
// matched by name and size, since the list they were numbered by can have changed.
func partOf(parsed *email.Parsed, wanted models.Attachment, index int) *email.Part {
	find := func(match func(part email.Part) bool) *email.Part {
		if i := slices.IndexFunc(parsed.Attachments, match); i >= 0 {
			return &parsed.Attachments[i]
		}
		return nil
	}
	if wanted.Part != nil {
		return find(func(part email.Part) bool { return part.Number == *wanted.Part })
	}
	sameSize := func(part email.Part) bool { return int64(len(part.Body)) == wanted.Size }
	if index < len(parsed.Attachments) && parsed.Attachments[index].Filename == wanted.Filename && sameSize(parsed.Attachments[index]) {
		return &parsed.Attachments[index]
	}
	if named := find(func(part email.Part) bool { return part.Filename == wanted.Filename && sameSize(part) }); named != nil {
		return named
	}

	return find(sameSize)
}
