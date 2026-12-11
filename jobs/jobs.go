// Package jobs holds the queued jobs that don't belong to a domain package. Every job is registered in bootstrap:
//
//	Job                         Queue    Tries                          Timeout  Failed hook
//	jobs.SendMessage            sends    retried for 24 h, 3 errors     1 min    rejects or marks the message uncertain
//	webhooks.DeliverWebhook     default  6, backoff 1 min to 6 h        1 min    marks the delivery failed
//	audience.SendConfirmation   default  3, backoff 10 s, 1 min         1 min    none: the member stays pending
//	audience.ImportContacts     imports  3, backoff 1 min               30 min   marks the import failed, drops the file
//
// Releases (a throttle, a send slot not reached yet) don't count against SendMessage's errors.
package jobs
