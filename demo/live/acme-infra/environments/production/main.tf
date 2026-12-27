# Only the built-in terraform_data resource, so init, plan and apply need no network and no account.
terraform {
  required_version = ">= 1.4"
}

locals {
  region  = "us-east-1"
  zones   = ["us-east-1a", "us-east-1b", "us-east-1c"]
  subnets = { for i, zone in local.zones : zone => cidrsubnet(var.vpc_cidr, 8, i) }
}

variable "vpc_cidr" {
  type    = string
  default = "10.0.0.0/16"
}

resource "terraform_data" "api" {
  input = { name = "api", replicas = 3 }
}

resource "terraform_data" "database" {
  input = { name = "orders", engine = "postgres" }
}

# Declared but not in the state, for the import recording.
resource "terraform_data" "cache" {}

output "api_url" {
  value = "https://api.example.com"
}

output "database_endpoint" {
  value = "orders.db.example.com:5432"
}

output "database_password" {
  value     = "not-a-real-password"
  sensitive = true
}

output "region" {
  value = local.region
}

output "subnets" {
  value = local.subnets
}
