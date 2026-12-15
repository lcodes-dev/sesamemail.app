# Improvements

Things we want to build later. Notes only: nothing here is started.

## Check that every received email was imported

A scheduled job, for example daily, that lists each receiving region's inbound objects in S3 (within the bucket's
30-day lifecycle window) and checks that each one reached the app: as a conversation message (`raw_key`), a
`held_emails` row (`object_key`), or a counted drop. Anything missing is re-imported, or reported when it can't be.

Why: received mail reaches the app through an SNS notification on an SQS queue, and a notification can be lost or
end up in the dead-letter queue, leaving the email in the bucket but never in an inbox.
