terraform {
  required_providers {
    octopusdeploy = {
      source  = "mcasperson/octopusdeploy"
      version = "~> 2.0"
    }
  }
}

provider "octopusdeploy" {
  address  = "https://instance.octopus.app"
  api_key  = "API-APIKEYGOESHERE"
  space_id = "Spaces-1"
}

# The inline key is a throwaway value. Replace it with your repository's deploy key.
resource "octopusdeploy_platform_hub_ssh_key_git_credential" "platform" {
  name        = "Platform Hub repository"
  username    = "git"
  private_key = <<-EOT
    -----BEGIN OPENSSH PRIVATE KEY-----
    b3BlbnNzaC1rZXktdjEAAAAABG5vbmUAAAAEbm9uZQAAAAAAAAABAAAAMwAAAAtzc2gtZW
    DyNTUxOQAAACAQOn+J3d2xQTmbtNOibn9LRIk0652oLLx0iZSjgtGYKQAAAJhaZgTTWmYE
    0wAAAAtzc2gtZWQyNTUxOQAAACAQOn+J3d2xQTmbtNOibn9LRIk0652oLLx0iZSjgtGYKQ
    AAAED5NMdJXAc+qJei9bMrDaQhJ6y2JW4kxlD44ifRAJJOFxA6f4nd3bFBOZu006Juf0tE
    iTTrnagsvHSJlKOC0ZgpAAAAEnRlcnJhZm9ybS1hY2MtdGVzdAECAw==
    -----END OPENSSH PRIVATE KEY-----
  EOT
}

# Only Platform Hub credentials that authenticate with an SSH key are returned.
data "octopusdeploy_platform_hub_ssh_key_git_credentials" "platform" {
  partial_name = "Platform Hub"
  depends_on   = [octopusdeploy_platform_hub_ssh_key_git_credential.platform]
}

output "platform_hub_credential_ids" {
  value = data.octopusdeploy_platform_hub_ssh_key_git_credentials.platform.ssh_key_git_credentials[*].id
}
