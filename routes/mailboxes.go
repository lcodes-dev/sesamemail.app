package routes

import (
	"go.laravel.com/routing"

	"app/handlers/conversations"
	"app/handlers/conversations/attachments"
	"app/handlers/conversations/notes"
	"app/handlers/conversations/replies"
	"app/handlers/inboxes"
	"app/handlers/inboxes/forwardconfirmations"
	"app/handlers/inboxes/forwards"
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
		route.Singleton("forward", routing.Singleton{Store: forwards.Store, Destroy: forwards.Destroy})
		route.Singleton("forward-confirmation", routing.Singleton{Store: forwardconfirmations.Store})
	})
	route.Resource("conversations", routing.Resource{Show: conversations.Show, Update: conversations.Update})
	route.Prefix("/conversations/{conversation}").Name("conversations.").Group(func(route *routing.Router) {
		route.Resource("replies", routing.Resource{Store: replies.Store})
		route.Resource("notes", routing.Resource{Store: notes.Store})
		route.Singleton("attachment", routing.Singleton{Show: attachments.Show})
	})
	route.Resource("saved-replies", routing.Resource{
		Index:   savedreplies.Index,
		Store:   savedreplies.Store,
		Update:  savedreplies.Update,
		Destroy: savedreplies.Destroy,
	})
}
