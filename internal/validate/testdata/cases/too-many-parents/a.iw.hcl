account "data" {}

project "app" {
  account = account.data
}

database "db" {
  project = project.app
  account = account.data
}

cache "orphan" {}
