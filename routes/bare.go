package routes

import (
	"go.laravel.com/config"
	"go.laravel.com/middleware"
	"go.laravel.com/routing"

	"app/handlers/awstemplates"
	"app/handlers/unsubscribes"
)

// Bare routes skip sessions and CSRF: the templates are plain public downloads, and one-click unsubscribes come from
// mailbox providers.
func Bare(route *routing.Router, cfg *config.Config) {
	route.Get("/aws/iam-policy.json", awstemplates.IAMPolicy)
	route.Get("/aws/cloudformation.yaml", awstemplates.CloudFormation)
	route.Middleware(middleware.ValidateSignature{}).Post("/u/{contact}/{contact_list}", unsubscribes.Store)
}
