variable "word" {
  type = string
}

data "local_file" "config" {
  filename = "${path.module}/main.tf"
}

resource "terraform_data" "keyed" {
  for_each = toset(["back\\slash", "dollar$${x}", "ünï"])
  input    = tomap({ key = each.key, word = var.word })
}
