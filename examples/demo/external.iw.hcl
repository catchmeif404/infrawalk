# Things no collector reads, written by hand.

external "github" {
  title    = "GitHub Actions"
  provider = "GitHub"
}

# The edge Worker comes from the Cloudflare plugin (observed/cloudflare.*).
# Hand-written: it forwards API traffic to the AWS load balancer. A reference
# can be an ID string, as here for both ends.
connection "edge-to-origin" {
  from = "cloudflare:0123456789abcdef0123456789abcdef:worker/demo-edge-api"
  to   = "arn:aws:elasticloadbalancing:ap-northeast-2:111122223333:loadbalancer/app/demo-alb/0f1e2d3c4b5a6978"
  kind = "http"
  via  = "manual"
  note = "Signs requests with ORIGIN_SHARED_KEY; the ALB only accepts Cloudflare IPs."
}

connection "deploy-api" {
  from = external.github
  to   = service.api
  kind = "deploy"
  via  = "manual"
  note = "Deploys on v* tags through a role assumed with GitHub OIDC."
}
