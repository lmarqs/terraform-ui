# Broken on purpose, for the validate recording.
resource "terraform_data" "api" {
  input = { name = var.service_name }
}

output "api_id" {
  value = terraform_data.web.id
}
