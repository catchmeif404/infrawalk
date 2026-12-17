# Names, groups and notes for synced resources. Each block links to the
# observed resource with the same id, so `infrawalk sync` never
# overwrites what is written here.

vpc "main" {
  id = "vpc-0a1b2c3d4e5f60718"
  title  = "Main VPC"
  system = system.platform
}

cluster "core" {
  id = "arn:aws:ecs:ap-northeast-2:111122223333:cluster/demo-core"
  title  = "Core cluster"
  system = system.platform
}

service "api" {
  id = "arn:aws:ecs:ap-northeast-2:111122223333:service/demo-core/demo-api"
  title  = "Store API"
  system = system.store
}

service "web" {
  id = "arn:aws:ecs:ap-northeast-2:111122223333:service/demo-core/demo-web"
  title  = "Store web"
  system = system.store
}

service "worker" {
  id = "arn:aws:ecs:ap-northeast-2:111122223333:service/demo-core/demo-worker"
  title  = "Order worker"
  system = system.store
}

database "main" {
  id = "arn:aws:rds:ap-northeast-2:111122223333:db:demo-main"
  title  = "Orders DB"
  system = system.store
}

cache "sessions" {
  id = "arn:aws:elasticache:ap-northeast-2:111122223333:replicationgroup:demo-sessions"
  title  = "Session cache"
  system = system.store
}

bucket "assets" {
  id = "arn:aws:s3:::demo-assets-111122223333"
  title  = "Product images"
  system = system.store
}

# Sync cannot see S3 access from security groups, so this one is written by hand.
connection "api-to-assets" {
  from = service.api
  to   = bucket.assets
  kind = "s3"
  via  = "manual"
  note = "Uploads use pre-signed URLs issued by the API."
}

note "api-payments" {
  on   = service.api
  text = "Payment callbacks arrive only on /payments/callback; the provider's IPs are allowed at the ALB."
}

note "db-backups" {
  on   = database.main
  text = "Automated backups are kept 7 days. Restore drills run once a quarter."
}

# Product reviews live in Supabase (from the Supabase plugin).
project "reviews" {
  id = "supabase:project/abcdefghijklmnopqrst"
  title  = "Reviews backend"
  system = system.store
}

connection "api-to-reviews" {
  from = service.api
  to   = "supabase:project/abcdefghijklmnopqrst/database"
  kind = "sql"
  via  = "manual"
  note = "Reads approved reviews through a read-only database role."
}

# Product search runs on Railway (from the Railway plugin).
connection "api-to-search" {
  from = service.api
  to   = "railway:project/prj-0001/service/svc-search"
  kind = "http"
  via  = "manual"
  note = "Calls search-api over HTTPS with a shared key."
}

# Sync found where the Lambda runs and most connections from AWS
# configuration (environment variables, the API Gateway integration, the
# CloudFront origins). What it cannot know, names and the worker reading the
# queue, is written here: by a person, or by an AI through the MCP prompt
# complete_map (`examples/demo/app` is what it reads).

function "thumbs" {
  id     = "arn:aws:lambda:ap-northeast-2:111122223333:function:demo-thumbs"
  title  = "Thumbnail maker"
  system = system.store
}

queue "orders" {
  id     = "arn:aws:sqs:ap-northeast-2:111122223333:demo-orders"
  title  = "Order queue"
  system = system.store
}

connection "worker_reads_orders" {
  from = queue.orders
  to   = service.worker
  kind = "queue"
  via  = "manual"
  note = "The worker polls the queue (store-worker README); its task definition has no queue variable."
}
