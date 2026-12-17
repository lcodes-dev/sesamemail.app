package commands

import laravel "go.laravel.com"

var All = []laravel.Command{
	&AwsPublishTemplate{},
	&AwsSyncWebhooks{},
	&Setup{},
	&SetupLink{},
	&UserResetLink{},
}
