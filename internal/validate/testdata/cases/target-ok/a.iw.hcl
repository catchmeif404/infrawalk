vpc "main" {}
cluster "core" {
  vpc = vpc.main
}
service "worker" {
  cluster = cluster.core
}
target "next" {
  title  = "Batch cluster"
  remove = [service.worker]
  cluster "batch" {
    vpc = vpc.main
  }
  service "worker-v2" {
    cluster = cluster.batch
  }
  move {
    resource = service.worker
    to       = cluster.batch
  }
}
