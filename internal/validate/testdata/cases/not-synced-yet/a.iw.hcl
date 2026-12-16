subnet "a" {
  aws_id = "subnet-0123456789abcdef0"
}
external "b" {}
connection "x" {
  from = external.b
  to   = "arn:aws:rds:ap-northeast-2:111122223333:db:missing"
  kind = "sql"
}
