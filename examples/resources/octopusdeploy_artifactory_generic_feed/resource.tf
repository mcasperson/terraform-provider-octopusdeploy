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

# An Artifactory Generic feed indexes the artifacts of a JFrog Artifactory generic
# repository so they can be used as packages. Octopus requires the repository key,
# and the feed URI must be a valid URI written without a trailing slash - Octopus
# trims a trailing slash off the value, which is not the value the provider was
# given, so the apply fails.
resource "octopusdeploy_artifactory_generic_feed" "artifacts" {
  name       = "Example Artifactory feed (OK to Delete)"
  feed_uri   = "https://artifactory.example.org/artifactory"
  repository = "generic"
  username   = "artifactory-readonly"
  password   = "ArtifactoryReadOnly01!"
}

# The layout expression is how Octopus reads a package name, version and extension
# out of an artifact path, so it must define the named groups orgPath, module,
# baseRev and ext. Octopus compiles the expression when the feed is saved and
# refuses a malformed one with "The Artifactory feed layout regex is not a valid
# regular expression". Leaving it out makes Octopus match paths with its own
# Maven-style layout.
resource "octopusdeploy_artifactory_generic_feed" "versioned_artifacts" {
  name         = "Example Artifactory versioned (OK to Delete)"
  feed_uri     = "https://artifactory.example.org/artifactory"
  repository   = "release-artifacts"
  layout_regex = "(?<orgPath>.+?)/(?<module>[^/]+)/(?<baseRev>[^/]+)\\.(?<ext>[^/]+)"
}

# Octopus fixes the package acquisition locations of this feed type to Server and
# ExecutionTarget, so package_acquisition_location_options is left out here: a
# configuration naming anything else is written, then answered with the fixed pair,
# and the apply fails. An anonymous repository needs neither username nor password,
# and the password is never read back, so an imported feed starts without one.
resource "octopusdeploy_artifactory_generic_feed" "anonymous_artifacts" {
  name       = "Example Artifactory anonymous (OK to Delete)"
  feed_uri   = "https://artifactory.example.org/artifactory"
  repository = "public-artifacts"
}

# The feed id is what a deployment process step names in its package selection.
output "artifacts_feed_id" {
  value = octopusdeploy_artifactory_generic_feed.artifacts.id
}
