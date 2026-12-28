package feature_test

import (
	"encoding/base64"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/storage"
	"go.laravel.com/webtest"

	"app/aws/iam"
	"app/models"
	"app/ses/inbound"
	"app/tests"
)

// receive has a customer email the Support inbox, and returns the message Sesame stored.
func receive(client *laraveltest.Client, headers, body string) models.ConversationMessage {
	raw := "From: Jane Doe <jane@example.com>\nTo: support@acme.io\n" + headers + "\n" + body
	if !tests.FakeAWS(client).ReceiveEmail("eu-west-1", "support@in.acme.io", strings.ReplaceAll(raw, "\n", "\r\n")) {
		panic("no receipt rule for the inbox")
	}
	deliverInbound(client)

	return must(model.Query[models.ConversationMessage]().WhereEq("kind", models.InboundMessage).OrderByDesc("created_at").OrderByDesc("id").First(client.Context()))
}

func attachmentPath(workspace *models.Workspace, message *models.ConversationMessage, index int) string {
	return "/w/" + workspace.Slug + "/conversations/" + message.ConversationID.String() + "/attachment?message=" + message.ID.String() + "&index=" + strconv.Itoa(index)
}

var pdf = "%PDF-1.4 a small file"

const invoice = `--b
Content-Type: text/plain

Here is the invoice.
--b
Content-Type: application/pdf; name="invoice.pdf"
Content-Disposition: attachment; filename="invoice.pdf"
Content-Transfer-Encoding: base64

JVBERi0xLjQgYSBzbWFsbCBmaWxl
--b--
`

func TestReceivedEmailReadsInAnyShape(t *testing.T) {
	client := tests.New(t)
	_, workspace := tests.Member(client, models.Owner)
	receivingInbox(client, &workspace)

	for name, test := range map[string]struct {
		headers, body string
		text          string
		html          string
		files         []string
	}{
		"latin-1 text": {
			"Subject: =?iso-8859-1?Q?Perch=E9?=\nContent-Type: text/plain; charset=iso-8859-1\n", "Perch\xe9 no?\n",
			"Perché no?", "", nil,
		},
		"windows-1252 HTML": {
			"Subject: Hi\nContent-Type: text/html; charset=windows-1252\n", "<p>\x93Quoted\x94 for 5 \x80</p>\n",
			"", "“Quoted” for 5 €", nil,
		},
		"undeclared bytes and a null": {
			"Subject: Hi\nContent-Type: text/plain\n", "Caff\xe8\x00 nero\n",
			"Caffè nero", "", nil,
		},
		"a PDF": {
			"Subject: Invoice\nContent-Type: multipart/mixed; boundary=b\n", invoice,
			"Here is the invoice.", "", []string{"invoice.pdf"},
		},
		"a filename in another alphabet": {
			"Subject: Hi\nContent-Type: multipart/mixed; boundary=b\n",
			"--b\nContent-Type: text/plain\n\nHi\n--b\nContent-Type: application/pdf\nContent-Disposition: attachment; filename*=UTF-8''%E8%AF%B7%E6%B1%82.pdf\n\nx\n--b--\n",
			"Hi", "", []string{"请求.pdf"},
		},
		"a forwarded email": {
			"Subject: Fwd\nContent-Type: multipart/mixed; boundary=b\n",
			"--b\nContent-Type: text/plain\n\nSee below\n--b\nContent-Type: message/rfc822\n\nSubject: Inner\n\nInner text\n--b--\n",
			"See below", "", []string{"forwarded.eml"},
		},
		"a calendar invite": {
			"Subject: Meet\nContent-Type: multipart/alternative; boundary=b\n",
			"--b\nContent-Type: text/plain\n\nMeeting\n--b\nContent-Type: text/calendar\n\nBEGIN:VCALENDAR\n--b--\n",
			"Meeting", "", []string{"invite.ics"},
		},
		"text split around a file": {
			"Subject: Hi\nContent-Type: multipart/mixed; boundary=b\n",
			"--b\nContent-Type: text/plain\n\nBefore\n--b\nContent-Type: application/pdf; name=a.pdf\n\nx\n--b\nContent-Type: text/plain\n\nAfter\n--b--\n",
			"After", "", []string{"a.pdf"},
		},
	} {
		message := receive(client, test.headers, test.body)
		if !strings.Contains(message.Text, test.text) {
			t.Errorf("%s: text = %q; want %q", name, message.Text, test.text)
		}
		if test.html != "" && (message.HTML == nil || !strings.Contains(*message.HTML, test.html)) {
			t.Errorf("%s: html = %v; want %q", name, message.HTML, test.html)
		}
		var files []string
		for _, attachment := range message.Attachments.V {
			files = append(files, attachment.Filename)
		}
		if !slices.Equal(files, test.files) {
			t.Errorf("%s: files = %q; want %q", name, files, test.files)
		}
	}
}

func TestAnImageInTheMessageShowsInPlace(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.Owner)
	receivingInbox(client, &workspace)
	message := receive(client, "Subject: Logo\nContent-Type: multipart/related; boundary=b\n",
		"--b\nContent-Type: text/html\n\n<p>Hi <img src=\"cid:logo@x\"></p>\n--b\nContent-Type: image/png\nContent-ID: <logo@x>\nContent-Disposition: inline; filename=logo.png\n\nPNG\n--b--\n")

	if image := message.Attachments.V[0]; !image.Inline || image.ContentID != "logo@x" {
		t.Fatalf("image = %+v", image)
	}
	client.ActingAs(&user).Get(attachmentPath(&workspace, &message, 0)).AssertOK().
		AssertHeader("Content-Type", "image/png").AssertHeader("X-Content-Type-Options", "nosniff").
		AssertHeaderMissing("Content-Disposition")
}

func TestFilesDownloadUntilTheBucketDeletesThem(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.Owner)
	receivingInbox(client, &workspace)
	as := client.ActingAs(&user)
	message := receive(client, "Subject: Invoice\nContent-Type: multipart/mixed; boundary=b\n", invoice)
	as.Get(attachmentPath(&workspace, &message, 0)).AssertOK().AssertSee(pdf)

	// Emails received before Sesame kept each file's place still find theirs.
	attachments := message.Attachments.V
	attachments[0].Part = nil
	check(model.Update(client.Context(), &message, db.Values{"attachments": db.NewJSON(attachments)}))
	as.Get(attachmentPath(&workspace, &message, 0)).AssertOK().AssertSee(pdf)
	as.GetJSON(attachmentPath(&workspace, &message, 1)).AssertNotFound()

	tests.FakeAWS(client).ExpireInboundMail()
	as.WithHeader("Referer", "/w/"+workspace.Slug+"/inboxes").Get(attachmentPath(&workspace, &message, 0)).AssertRedirect("/w/" + workspace.Slug + "/inboxes")
	if !must(model.Find[models.ConversationMessage](client.Context(), message.ID)).FilesGone {
		t.Error("the message still offers a file that's gone")
	}
}

func TestReceivedEmailIsKeptForTheConfiguredTime(t *testing.T) {
	client := tests.New(t)
	_, workspace := tests.Member(client, models.Owner)
	receivingInbox(client, &workspace)
	region := must(model.Query[models.ConnectionRegion]().First(client.Context()))
	message := receive(client, "Subject: Invoice\nContent-Type: multipart/mixed; boundary=b\n", invoice)
	check(model.Update(client.Context(), &message, db.Values{"created_at": date.Now(client.Context()).AddDate(-1, 0, -1)}))

	check(inbound.KeepMail(client.Context()))

	if days := tests.FakeAWS(client).KeepsInboundMail(*region.InboundBucket); days != 365 {
		t.Errorf("the bucket keeps email %d days; want 365", days)
	}
	if !must(model.Find[models.ConversationMessage](client.Context(), message.ID)).FilesGone {
		t.Error("a message older than the bucket keeps still offers its files")
	}
}

func TestMissedEmailIsFiledFromTheBucket(t *testing.T) {
	client := tests.New(t)
	_, workspace := tests.Member(client, models.Owner)
	inbox := receivingInbox(client, &workspace)
	ctx := client.Context()
	check(model.Update(ctx, &inbox, db.Values{"created_at": date.Now(ctx).AddDate(0, 0, -30), "auto_reply": true, "auto_reply_text": "Hi"}))
	fake := tests.FakeAWS(client)
	received := "Received: from mx.example.com by inbound-smtp.eu-west-1.amazonaws.com with SMTP id x\r\n for support@in.acme.io;\r\n Mon, 1 Dec 2025 10:00:00 +0000 (UTC)\r\n"
	store := func(raw string, at time.Time) {
		if _, ok := fake.StoreEmail("eu-west-1", "support@in.acme.io", raw, at); !ok {
			t.Fatal("no receipt rule for the inbox")
		}
	}
	twoDaysAgo := date.Now(ctx).AddDate(0, 0, -2)
	fake.ReceiveEmail("eu-west-1", "support@in.acme.io", rawEmail("known@example.com", "known", ""))
	deliverInbound(client)
	store(received+rawEmail("missed@example.com", "missed", ""), twoDaysAgo)
	store("X-SES-Virus-Verdict: FAIL\r\n"+received+rawEmail("virus@example.com", "virus", ""), twoDaysAgo)
	store(received+rawEmail("early@example.com", "before the inbox", ""), date.Now(ctx).AddDate(0, 0, -40))
	store(received+rawEmail("fresh@example.com", "fresh", ""), date.Now(ctx))

	check(inbound.RecoverMissed(ctx))
	check(inbound.RecoverMissed(ctx))

	found := conversations(client)
	if len(found) != 2 || found[1].CustomerEmail != "missed@example.com" || !found[1].LastMessageAt.Equal(twoDaysAgo.Truncate(time.Microsecond)) {
		t.Fatalf("conversations = %+v", found)
	}
	replies := must(model.Related[models.ConversationMessage](&found[1], "messages").WhereEq("kind", models.OutboundMessage).Count(ctx))
	if replies != 0 {
		t.Errorf("a recovered email got %d automatic replies", replies)
	}
}

func TestMissedEmailWaitsForThePermissionToListTheBucket(t *testing.T) {
	client := tests.New(t)
	_, workspace := tests.Member(client, models.Owner)
	receivingInbox(client, &workspace)
	ctx := client.Context()
	must(model.Query[models.AwsConnection]().Update(ctx, db.Values{"template_version": iam.ListsInboundSince - 1}))
	tests.FakeAWS(client).Deny("s3:ListBucket")

	check(inbound.RecoverMissed(ctx))

	if region := must(model.Query[models.ConnectionRegion]().First(ctx)); region.InboundCheckedAt != nil {
		t.Error("the bucket counts as checked")
	}
	if connection := must(model.Query[models.AwsConnection]().First(ctx)); connection.Status == models.ConnectionDegraded {
		t.Errorf("connection = %s", connection.Status)
	}
}

func file(name, content string) webtest.File {
	return webtest.File{Field: "attachments", Name: name, Content: []byte(content)}
}

func TestARepliesFilesGoOutAndStayWithIt(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.Owner)
	conversation := vatConversation(client, &workspace)
	path := conversationPath(&workspace, &conversation)
	as := client.ActingAs(&user).WithHeader("Referer", path)
	ctx := client.Context()

	as.Upload(path+"/replies", url.Values{"body": {"Here it is."}, "close": {"0"}}, file("invoice.pdf", pdf)).AssertRedirect(path)

	reply := must(model.Related[models.ConversationMessage](&conversation, "messages").WhereEq("kind", models.OutboundMessage).First(ctx))
	if len(reply.Attachments.V) != 1 || reply.Attachments.V[0].Filename != "invoice.pdf" || reply.Attachments.V[0].Size != int64(len(pdf)) {
		t.Fatalf("attachments = %+v", reply.Attachments.V)
	}
	as.Get(attachmentPath(&workspace, &reply, 0)).AssertOK().AssertSee(pdf)

	message := firstMessage(client, &workspace)
	eventFor(client, &message, models.BounceEvent, new("Mailbox full"))
	as.PostJSON(path+"/retries", map[string]any{"message_id": reply.ID}).AssertRedirect(path)
	sent := tests.FakeAWS(client).Sent()
	if len(sent) != 2 {
		t.Fatalf("sent = %d emails", len(sent))
	}
	for _, email := range sent {
		if len(email.Attachments) != 1 || email.Attachments[0].Filename != "invoice.pdf" || string(email.Attachments[0].Body) != pdf {
			t.Errorf("attachments = %+v", email.Attachments)
		}
	}

	inbox := must(model.Find[models.Inbox](ctx, conversation.InboxID))
	as.Delete("/w/" + workspace.Slug + "/inboxes/" + inbox.ID.String()).AssertRedirect("/w/" + workspace.Slug + "/inboxes")
	if exists := must(storage.Exists(ctx, reply.Attachments.V[0].Path)); exists {
		t.Error("the file outlived its inbox")
	}
}

func TestARepliesFormGoesOutWithoutFiles(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.Member)
	conversation := vatConversation(client, &workspace)
	path := conversationPath(&workspace, &conversation)

	// The reply box always sends a form, with or without files.
	client.ActingAs(&user).WithHeader("Referer", path).
		Upload(path+"/replies", url.Values{"body": {"Thanks!"}, "close": {"1"}}).AssertRedirect(path).AssertValid()

	if sent := tests.FakeAWS(client).Sent(); len(sent) != 1 || len(sent[0].Attachments) != 0 {
		t.Errorf("sent = %+v", sent)
	}
	client.Refresh(&conversation)
	if conversation.Status != models.ConversationClosed {
		t.Errorf("status = %s", conversation.Status)
	}
}

func TestRepliesRefuseFilesProvidersWontTake(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.Member)
	conversation := vatConversation(client, &workspace)
	path := conversationPath(&workspace, &conversation)
	as := client.ActingAs(&user).WithHeader("Referer", path).WithHeader("Accept", "application/json")

	as.Upload(path+"/replies", url.Values{"body": {"Run this"}}, file("setup.EXE", "MZ")).AssertInvalid("attachments")
	half := strings.Repeat("x", 13<<20)
	as.Upload(path+"/replies", url.Values{"body": {"Big"}}, file("a.txt", half), file("b.txt", half[:12<<20+1])).AssertInvalid("attachments")
	if sent := tests.FakeAWS(client).Sent(); len(sent) != 0 {
		t.Errorf("sent = %d emails", len(sent))
	}
}

func TestTheAPISendsAttachments(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.Owner)
	tests.VerifiedDomain(client, &workspace, "acme.io")
	_, key := issued(client, &workspace, &user)
	api := client.WithToken(key)
	send := func(filename string) map[string]any {
		return map[string]any{
			"from": "hello@acme.io", "to": []string{"jane@example.com"}, "subject": "Receipt", "text": "Attached.",
			"attachments": []map[string]any{{"filename": filename, "content": base64.StdEncoding.EncodeToString([]byte(pdf))}},
		}
	}

	api.PostJSON("/v1/send", send("receipt.pdf")).AssertStatus(202)
	api.PostJSON("/v1/send", send("receipt.js")).AssertStatus(422)

	sent := tests.FakeAWS(client).Sent()
	if len(sent) != 1 || len(sent[0].Attachments) != 1 || sent[0].Attachments[0].ContentType != "application/pdf" || string(sent[0].Attachments[0].Body) != pdf {
		t.Errorf("sent = %+v", sent)
	}
}
