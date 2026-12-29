terraform {
  required_providers {
    local = {
      source  = "hashicorp/local"
      version = "~> 2.5"
    }
  }
}

variable "secret" {
  type      = string
  sensitive = true
  default   = "madeupword"
}

provider "local" {
  alias = "other"
}

data "local_file" "config" {
  filename = "${path.module}/main.tf"
}

data "local_file" "aliased" {
  provider = local.other
  filename = "${path.module}/main.tf"
}

resource "terraform_data" "counted" {
  count = 11
  input = count.index
}

resource "terraform_data" "numbers" {
  input = { big = 12345678901234567890, million = 1000000, tiny = 0.0000001 }
}

resource "terraform_data" "object" {
  input            = { open = "openword", hidden = var.secret, list = ["first", var.secret] }
  triggers_replace = { type = "string", value = "openword" }
}

resource "local_sensitive_file" "secret" {
  filename = "${path.module}/secret.txt"
  content  = var.secret
}

module "child" {
  source   = "./child"
  for_each = toset(["a.b", "q\"uote"])
  word     = var.secret
}
