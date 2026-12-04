package routes

import (
	"go.laravel.com/config"
	"go.laravel.com/routing"

	"app/handlers/awstemplates"
)

// Bare routes skip sessions and CSRF: the templates are plain public downloads.
func Bare(route *routing.Router, cfg *config.Config) {
	route.Get("/aws/iam-policy.json", awstemplates.IAMPolicy)
	route.Get("/aws/cloudformation.yaml", awstemplates.CloudFormation)
}
