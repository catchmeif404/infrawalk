external "a" {}
external "b" {}
connection "x" {
  from = external.a
  to   = external.b
  kind = "htp"
}
