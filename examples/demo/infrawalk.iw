# Project settings. Example data only: account 111122223333 is the
# placeholder number AWS uses in its own documentation.

infrawalk {
  observed_dir = "observed"
}

# `infrawalk sync` reads this account. Locally it uses the SSO profile;
# in CI, GitHub Actions assumes a read-only role through OIDC instead.
source "aws" "demo" {
  profile = "demo-readonly"
  regions = ["ap-northeast-2"]
}

# Read by the plugin infrawalk-plugin-cloudflare (see docs/PLUGINS.md). The
# token stays in the environment variable; only its name is written here.
source "cloudflare" "edge" {
  token_env = "CLOUDFLARE_API_TOKEN"
}

# Read by infrawalk-plugin-supabase with a scoped, read-only access token.
source "supabase" "data" {
  token_env = "SUPABASE_ACCESS_TOKEN"
}

# Read by infrawalk-plugin-railway (GraphQL queries only).
source "railway" "apps" {
  token_env = "RAILWAY_API_TOKEN"
}

system "store" {
  title = "Store"
  color = "#2F6BEB"
}

system "platform" {
  title = "Platform"
  color = "#94A3B8"
}
