vpc "main" {}
cluster "core" {
  vpc = vpc.main
}
service "api" {
  cluster = cluster.core
}
target "next" {
  cluster "core" {
    vpc = vpc.main
  }
  move {
    resource = service.api
    to       = vpc.main
  }
  move {
    resource = vpc.main
    to       = cluster.core
  }
}
