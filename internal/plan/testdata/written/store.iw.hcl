bucket "assets" {
  aws_id = "arn:aws:s3:::demo-assets-111122223333"
}

# Deleted from AWS since it was named.
bucket "old-exports" {
  aws_id = "arn:aws:s3:::demo-exports-111122223333"
}

note "exports" {
  on   = bucket.old-exports
  text = "Kept for the auditors until the end of the year."
}

external "partner" {}

connection "partner-reads-exports" {
  from = external.partner
  to   = bucket.old-exports
  kind = "s3"
}

connection "partner-reads-backups" {
  from = external.partner
  to   = "arn:aws:s3:::demo-backups-111122223333"
  kind = "s3"
}
