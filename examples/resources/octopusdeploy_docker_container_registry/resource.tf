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

# Docker Hub with the credentials of a user. A deployment pulls
# `<registry>/<package>:<version>`, so the package of a step is the name of the
# image inside the registry, such as `library/nginx`. Octopus caps a feed name at
# 44 characters. Nothing contacts the registry while the feed is saved, so a wrong
# address or password only fails when the feed is used.
resource "octopusdeploy_docker_container_registry" "authenticated" {
  name                           = "Docker Container Registry with user"
  feed_uri                       = "https://index.docker.io"
  username                       = "example-docker-user"
  password                       = "example-docker-password"
  download_attempts              = 3
  download_retry_backoff_seconds = 15
}

# A registry whose images are pulled anonymously has neither a username nor a
# password.
resource "octopusdeploy_docker_container_registry" "anonymous" {
  name     = "Docker Container Registry anonymous"
  feed_uri = "https://mcr.microsoft.com"
}

# A repository in Artifactory, whose API has another address than its images.
# `registry_path` is what stands in front of the image in `docker pull`. It has to
# start with a host name: Docker would look for `docker-local/example-image` on
# Docker Hub. Leave it out for a registry that uses one address for both.
resource "octopusdeploy_docker_container_registry" "artifactory" {
  name          = "Docker Container Registry in Artifactory"
  feed_uri      = "https://example.jfrog.io/artifactory/api/docker/docker-local"
  registry_path = "example.jfrog.io/docker-local"
  username      = "example-artifactory-user"
  password      = "example-artifactory-password"
}
