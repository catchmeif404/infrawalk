# The store's CDN. terraform output cdn_id = "E2DEMO0000000"

resource "aws_cloudfront_distribution" "store" {
  enabled = true

  origin {
    origin_id   = "web"
    domain_name = "demo-alb-123456789.ap-northeast-2.elb.amazonaws.com"
  }

  origin {
    origin_id   = "images"
    domain_name = "demo-assets-111122223333.s3.ap-northeast-2.amazonaws.com"
  }

  default_cache_behavior {
    target_origin_id       = "web"
    viewer_protocol_policy = "redirect-to-https"
    allowed_methods        = ["GET", "HEAD"]
    cached_methods         = ["GET", "HEAD"]
  }

  ordered_cache_behavior {
    path_pattern           = "/images/*"
    target_origin_id       = "images"
    viewer_protocol_policy = "redirect-to-https"
    allowed_methods        = ["GET", "HEAD"]
    cached_methods         = ["GET", "HEAD"]
  }
}
