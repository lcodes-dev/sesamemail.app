package routes

import (
	"go.laravel.com/routing"

	"app/handlers/conversationattachments"
	"app/handlers/conversationnotes"
	"app/handlers/conversationreplies"
	"app/handlers/conversations"
	"app/handlers/inboxes"
	"app/handlers/inboxforwardconfirmations"
	"app/handlers/inboxforwards"
	"app/handlers/savedreplies"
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
		route.Singleton("forward", routing.Singleton{Store: inboxforwards.Store, Destroy: inboxforwards.Destroy})
		route.Singleton("forward-confirmation", routing.Singleton{Store: inboxforwardconfirmations.Store})
	})
	route.Resource("conversations", routing.Resource{Show: conversations.Show, Update: conversations.Update})
	route.Prefix("/conversations/{conversation}").Name("conversations.").Group(func(route *routing.Router) {
		route.Resource("replies", routing.Resource{Store: conversationreplies.Store})
		route.Resource("notes", routing.Resource{Store: conversationnotes.Store})
		route.Singleton("attachment", routing.Singleton{Show: conversationattachments.Show})
	})
	route.Resource("saved-replies", routing.Resource{
		Index:   savedreplies.Index,
		Store:   savedreplies.Store,
		Update:  savedreplies.Update,
		Destroy: savedreplies.Destroy,
	})
}
