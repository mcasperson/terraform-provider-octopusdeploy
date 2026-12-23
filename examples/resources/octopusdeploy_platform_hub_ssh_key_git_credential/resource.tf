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

# Platform Hub credentials belong to no space. Octopus connects to an SSH remote
# only when it already knows the host's key. The inline key and example.com host
# are throwaway values; replace them with your repository's credentials.
resource "octopusdeploy_ssh_known_host" "git" {
  host       = "git.example.com"
  key_type   = "ssh-ed25519"
  public_key = "AAAAC3NzaC1lZDI1NTE5AAAAIBA6f4nd3bFBOZu006Juf0tEiTTrnagsvHSJlKOC0Zgp"
}

resource "octopusdeploy_platform_hub_ssh_key_git_credential" "platform" {
  name        = "Platform Hub repository"
  description = "Reads the Platform Hub repository over SSH"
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

  repository_restrictions = {
    enabled = true
    allowed_repositories = [
      "git@git.example.com:example/platform-hub.git",
    ]
  }

  depends_on = [octopusdeploy_ssh_known_host.git]
}
