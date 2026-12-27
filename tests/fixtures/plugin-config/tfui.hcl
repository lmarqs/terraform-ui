terraform {
  bin = "terraform"
}

member "envs/demo" {}

defaults {
  plugin "state" {
    enabled = false
  }
}
