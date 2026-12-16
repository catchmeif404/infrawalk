# Things outside the AWS account, written by hand.

external "cloudflare" {
  title    = "Cloudflare"
  provider = "Cloudflare"
  url      = "https://www.cloudflare.com"
}

external "github" {
  title    = "GitHub Actions"
  provider = "GitHub"
}

# A reference can also be an AWS ID string: this load balancer has no
# hand-written name, so it is pointed at by its ARN.
connection "cdn-to-alb" {
  from = external.cloudflare
  to   = "arn:aws:elasticloadbalancing:ap-northeast-2:111122223333:loadbalancer/app/demo-alb/0f1e2d3c4b5a6978"
  kind = "http"
  via  = "manual"
}

connection "deploy-api" {
  from = external.github
  to   = service.api
  kind = "deploy"
  via  = "manual"
  note = "Deploys on v* tags through a role assumed with GitHub OIDC."
}
