vpc "vpc-0123456789abcdef0" {
  aws_id = "vpc-0123456789abcdef0"
}
subnet "subnet-0123456789abcdef0" {
  vpc = vpc.main
}
note "n" {
  on   = "vpc-0123456789abcdef0"
  text = "notes belong in hand-written files"
}
