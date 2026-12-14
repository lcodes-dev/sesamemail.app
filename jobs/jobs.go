// Package jobs holds the application's queued jobs. Every job is registered in bootstrap via jobs.All:
//
//	Job                    Queue    Tries                          Timeout  Failed hook
//	jobs.SendMessage       sends    retried for 24 h, 3 errors     1 min    rejects or marks the message uncertain
//	jobs.SendConfirmation  default  3, backoff 10 s, 1 min         1 min    none: the member stays pending
//	jobs.ImportContacts    imports  3, backoff 1 min               30 min   marks the import failed, drops the file
//
// Releases (a throttle, a send slot not reached yet) don't count against SendMessage's errors.
package jobs

// All lists every queued job registered with the application.
var All = []any{SendMessage{}, SendConfirmation{}, ImportContacts{}}
