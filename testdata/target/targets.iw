# A planned state on top of the current one. Switch to it in the viewer
# to see what goes away, what moves and what is new.

target "split-batch" {
  title = "Move batch work to its own cluster (2027 Q1)"

  remove = [cache.sessions]

  cluster "batch" {
    vpc    = vpc.main
    title  = "Batch cluster"
    engine = "ecs"
  }

  move {
    resource = service.worker
    to       = cluster.batch
  }

  cache "sessions-v2" {
    vpc       = vpc.main
    title     = "Session cache (Valkey)"
    engine    = "valkey"
    node_type = "cache.t4g.small"
  }

  connection "api-to-sessions-v2" {
    from = service.api
    to   = cache.sessions-v2
    kind = "cache"
  }
}
