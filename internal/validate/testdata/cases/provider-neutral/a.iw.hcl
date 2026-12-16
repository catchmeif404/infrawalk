account "edge" {
  provider = "cloudflare"
  title    = "Demo Cloudflare"
}

account "data" {
  provider = "supabase"
}

project "app" {
  account  = account.data
  platform = "supabase"
  region   = "ap-northeast-2"
}

database "app-db" {
  project = project.app
  engine  = "postgres"
}

database "edge-db" {
  account  = account.edge
  platform = "d1"
}

function "api" {
  account  = account.edge
  platform = "cloudflare-workers"
  routes   = ["api.demo.example/*"]
  secrets  = ["PAYMENT_KEY"]
}

kv "sessions" {
  account = account.edge
}

connection "api-db" {
  from = function.api
  to   = database.edge-db
  kind = "sql"
  via  = "binding"
}

connection "api-kv" {
  from = function.api
  to   = kv.sessions
  kind = "kv"
  via  = "binding"
}
