source "aws" "prod" {
  profile = "demo-readonly"
}

source "cloudflare" "edge" {
  token_env = "CLOUDFLARE_API_TOKEN"
  config = {
    account_id = "0123456789abcdef0123456789abcdef"
  }
}

source "supabase" "data" {
  token_env = "sbp_0123456789abcdef"
}

source "Bad_Type" "x" {}

external "a" {}
