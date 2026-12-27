variable "alpha" {
  type    = string
  default = "old"
}

variable "beta" {
  type    = string
  default = "old"
}

resource "terraform_data" "alpha" {
  input = var.alpha
}

resource "terraform_data" "beta" {
  input = var.beta
}
