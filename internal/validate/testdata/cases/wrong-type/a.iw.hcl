vpc "main" {}
subnet "a" {
  vpc      = vpc.main
  internet = "yes"
}
