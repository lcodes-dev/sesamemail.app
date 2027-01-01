package routes

import (
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/actions"
	"app/handlers/conversations"
	"app/handlers/inboxes"
)

func mailboxRoutes(route *routing.Router) {
	route.Resource("inboxes", routing.Resource{
		Index:   inboxes.Index,
		Show:    inboxes.Show,
		Store:   inboxes.Store,
		Edit:    inboxes.Edit,
		Update:  inboxes.Update,
		Destroy: inboxes.Destroy,
	})
	route.Prefix("/inboxes/{inbox}").Name("inboxes.").Group(func(route *routing.Router) {
		route.Singleton("forward", routing.Singleton{Store: inboxes.Forward{}.Store, Destroy: inboxes.Forward{}.Destroy})
		route.Singleton("forward-confirmation", routing.Singleton{Store: inboxes.ForwardConfirmation{}.Store})
		route.Singleton("receiving", routing.Singleton{Store: inboxes.Receiving{}.Store})
		route.Singleton("delivery", routing.Singleton{Update: inboxes.Delivery{}.Update})
	})
	route.Limits(web.Limits{Uploads: actions.MaxAttachmentBytes + 1<<20}).
		Resource("conversations", routing.Resource{Show: conversations.Show, Store: conversations.Store, Update: conversations.Update})
	route.Resource("conversation-batches", routing.Resource{Store: inboxes.Batches{}.Store})
	route.Prefix("/conversations/{conversation}").Name("conversations.").Group(func(route *routing.Router) {
		route.Limits(web.Limits{Uploads: actions.MaxAttachmentBytes + 1<<20}).
			Resource("replies", routing.Resource{Store: conversations.Replies{}.Store})
		route.Resource("retries", routing.Resource{Store: conversations.Retries{}.Store})
		route.Resource("notes", routing.Resource{Store: conversations.Notes{}.Store})
		route.Singleton("attachment", routing.Singleton{Show: conversations.Attachment{}.Show})
		route.Singleton("draft", routing.Singleton{Update: conversations.Drafts{}.Update, Destroy: conversations.Drafts{}.Destroy})
	})
	route.Resource("saved-replies", routing.Resource{
		Index:   inboxes.SavedReplies{}.Index,
		Store:   inboxes.SavedReplies{}.Store,
		Update:  inboxes.SavedReplies{}.Update,
		Destroy: inboxes.SavedReplies{}.Destroy,
	})
	route.Resource("sender-rules", routing.Resource{
		Index:   inboxes.SenderRules{}.Index,
		Store:   inboxes.SenderRules{}.Store,
		Destroy: inboxes.SenderRules{}.Destroy,
	})
}
