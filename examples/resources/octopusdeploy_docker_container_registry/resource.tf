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

# A registry that needs credentials. Octopus limits a feed name to 44 characters.
resource "octopusdeploy_docker_container_registry" "authenticated" {
  name                           = "Docker Container Registry with user"
  feed_uri                       = "https://index.docker.io"
  registry_path                  = "library/hello-world"
  username                       = "example-docker-user"
  password                       = "example-docker-password"
  download_attempts              = 3
  download_retry_backoff_seconds = 15
}

# A registry whose images are pulled anonymously, which is a feed with no
# credentials at all rather than one with empty ones.
resource "octopusdeploy_docker_container_registry" "anonymous" {
  name                           = "Docker Container Registry anonymous"
  feed_uri                       = "https://registry.hub.docker.com"
  registry_path                  = "library/hello-world"
  download_attempts              = 3
  download_retry_backoff_seconds = 15
}
