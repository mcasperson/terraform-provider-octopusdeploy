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

# An Artifactory Generic feed reads the artifacts of a JFrog Artifactory generic
# repository as packages. The feed URI is the address of the server without the
# /artifactory part, because Octopus adds /artifactory/api/search/aql itself.
# Octopus sends the username only together with a password.
resource "octopusdeploy_artifactory_generic_feed" "artifacts" {
  name       = "Example Artifactory feed (OK to Delete)"
  feed_uri   = "https://artifactory.example.org"
  repository = "generic"
  username   = "artifactory-readonly"
  password   = "ArtifactoryReadOnly01!"
}

# The layout expression is how Octopus reads a package out of the path of an
# artifact, here org/acme/lib/lib-1.0.0.zip. The named group module is the name of
# the package and baseRev its version, and without them Octopus finds no version.
# The name of the file has to contain the module. Octopus refuses a malformed
# expression when the feed is saved. Leaving it out makes Octopus match paths with
# its own Maven-style layout.
resource "octopusdeploy_artifactory_generic_feed" "versioned_artifacts" {
  name         = "Example Artifactory versioned (OK to Delete)"
  feed_uri     = "https://artifactory.example.org"
  repository   = "release-artifacts"
  layout_regex = "(?<orgPath>.+)/(?<module>[^/]+)-(?<baseRev>[0-9][^/]*)\\.(?<ext>zip|nupkg|tar\\.gz)$"
}

# An anonymous repository needs neither a username nor a password. Octopus fixes the
# package acquisition locations of this feed type to Server and ExecutionTarget, so
# package_acquisition_location_options is left out.
resource "octopusdeploy_artifactory_generic_feed" "anonymous_artifacts" {
  name       = "Example Artifactory anonymous (OK to Delete)"
  feed_uri   = "https://artifactory.example.org"
  repository = "public-artifacts"
}

# The feed id is what a deployment process step names in its package selection.
output "artifacts_feed_id" {
  value = octopusdeploy_artifactory_generic_feed.artifacts.id
}
