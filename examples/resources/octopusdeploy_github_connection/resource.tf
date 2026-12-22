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

# The user who owns the API key must have authorized the Octopus GitHub App in
# the Octopus portal and administer every listed repository. The installation
# ID is in the URL of the installation's settings page on GitHub, and a
# repository's numeric ID is returned by GET https://api.github.com/repos/<owner>/<repo>.
resource "octopusdeploy_github_connection" "octo_org" {
  installation_id = "12345678"
  repository_ids  = ["123456789", "234567890"]
}

output "connected_repositories" {
  value = [for repository in octopusdeploy_github_connection.octo_org.repositories : repository.git_url]
}
