output "big" {
  value = 12345678901234567890123
}

output "million" {
  value = 1000000
}

output "fraction" {
  value = 0.1234567890123456789012345
}

output "nested" {
  value = {
    b = 9007199254740993
    a = ["<x> & y", null]
  }
}

output "ids" {
  value = ["a b"]
}

output "note" {
  value = "line1\nline2"
}

output "secret" {
  value     = { p = "hunter2" }
  sensitive = true
}
