vpc "main" {}
subnet "a" {
  vpc = vpc.main
}
cluster "core" {
  vpc = subnet.a
}
