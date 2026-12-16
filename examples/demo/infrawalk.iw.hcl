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

system "store" {
  title = "Store"
  color = "#2F6BEB"
}

system "platform" {
  title = "Platform"
  color = "#1B2430"
}
