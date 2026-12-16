// Package jobs holds the application's queued jobs. Every job is registered in bootstrap via jobs.All:
//
//	Job                              Queue    Tries                          Timeout  Failed hook
//	jobs.SendMessage                 default  retried for 24 h, 3 errors     1 min    rejects or marks the message uncertain
//	jobs.SendConfirmation            default  3, backoff 10 s, 1 min         1 min    none: the member stays pending
//	jobs.ImportContacts              default  3, backoff 1 min               1 min    marks the import failed, drops the file
//	campaigns.FeedCampaign           default  3, backoff 5 s                 1 min    none
//	actions.LaunchScheduledCampaign  default  3, backoff 10 s                1 min    none
//	onboarding.RetryCallback         default  3, backoff 10 s                1 min    none
//
// All jobs use the default queue and finish well under 60 seconds so they work cleanly on a single Laravel Cloud
// Managed Queue (Flex 90 s cap) as well as local database workers.
package jobs

// All lists the jobs in package jobs. Domain-package jobs (campaigns, actions, onboarding) are registered alongside
// jobs.All in bootstrap/app.go.
var All = []any{SendMessage{}, SendConfirmation{}, ImportContacts{}}
