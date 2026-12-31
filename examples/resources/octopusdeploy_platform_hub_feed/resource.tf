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

# A Platform Hub feed is the registry an Octopus Cloud Platform Hub project
# pulls from, so it belongs to the Platform Hub rather than to a space, and every
# space sees the same set of them. They are separate from the space-scoped feed
# resources such as octopusdeploy_docker_container_registry.
#
# The URI of a feed has to name a scheme, because Octopus reads it as a URI. An S3
# bucket names its bucket instead, and an elastic container registry is addressed
# by its region.
resource "octopusdeploy_platform_hub_feed" "registry" {
  name      = "Container registry"
  feed_type = "Docker"
  feed_uri  = "https://registry.example.com/images"
  username  = "octopus-deploy"
  password  = local.registry_password
}

# Octopus answers a feed without its password, so the password is only ever
# written, and leaving it out of the configuration clears it from the feed.
resource "octopusdeploy_platform_hub_feed" "packages" {
  name                           = "Internal package feed"
  feed_type                      = "NuGet"
  feed_uri                       = "https://packages.example.com/api/v3/index.json"
  download_attempts              = 3
  download_retry_backoff_seconds = 4
  enhanced_mode                  = true
}

# Octopus reports the places a package is acquired in for the type of the feed
# rather than reading them from the configuration, so a Helm chart repository
# answers with ExecutionTarget, Server and NotAcquired while a container registry
# answers without the server.
resource "octopusdeploy_platform_hub_feed" "charts" {
  name      = "Chart repository"
  feed_type = "Helm"
  feed_uri  = "https://charts.example.com"
}

# An Amazon Elastic Container Registry feed has no URI, because Octopus builds it
# from the region. It authenticates with either a key pair or OIDC.
resource "octopusdeploy_platform_hub_feed" "elastic_container_registry" {
  name       = "Elastic Container Registry"
  feed_type  = "AwsElasticContainerRegistry"
  region     = "ap-southeast-2"
  access_key = local.registry_access_key
  secret_key = local.registry_secret_key
}

resource "octopusdeploy_platform_hub_feed" "oidc_registry" {
  name      = "OIDC Elastic Container Registry"
  feed_type = "AwsElasticContainerRegistry"
  region    = "ap-southeast-2"

  oidc_authentication = {
    role_arn         = "arn:aws:iam::123456789012:role/octopus-registry"
    audience         = "octopus-registry"
    session_duration = "01:00:00"
    subject_keys     = ["space", "project"]
  }
}

# An S3 feed names its bucket rather than a URL, and reads either its own
# credentials or those of the machine that acquires the package.
resource "octopusdeploy_platform_hub_feed" "artifacts" {
  name                    = "Artifact bucket"
  feed_type               = "S3"
  feed_uri                = "example-artifacts"
  access_key              = local.artifact_access_key
  secret_key              = local.artifact_secret_key
  region                  = "ap-southeast-2"
  use_machine_credentials = false
}

# A Google Cloud Storage feed names its project and holds the JSON key of the
# service account that reads it.
resource "octopusdeploy_platform_hub_feed" "buckets" {
  name                     = "Build buckets"
  feed_type                = "GcsStorage"
  project                  = "example-project"
  use_service_account_key  = true
  service_account_json_key = local.service_account_json_key
}

# An Azure Container Registry feed authenticates with OIDC, and Octopus reports
# the client and tenant it derives the address from.
resource "octopusdeploy_platform_hub_feed" "container_registry" {
  name      = "Azure container registry"
  feed_type = "AzureContainerRegistry"
  feed_uri  = "https://example-registry.azurecr.io"

  oidc_authentication = {
    audience = "api://AzureADTokenExchange"
  }
}

# Octopus derives the slug from the name when none is given, and refuses the feed
# when another feed already holds that slug rather than adjusting it. Naming the
# slug keeps the address of the feed stable while its name changes. The name of a
# feed is at most 44 characters and has to differ from every other feed in the
# Platform Hub.
resource "octopusdeploy_platform_hub_feed" "renamed" {
  name      = "Registry of the payment service"
  slug      = "payment-service-registry"
  feed_type = "Docker"
  feed_uri  = "https://registry.example.com/payments"
}

# The type of a feed cannot change once Octopus has created it, so changing
# feed_type replaces the feed, which gives the replacement a new ID.
resource "octopusdeploy_platform_hub_feed" "proxy" {
  name      = "Upstream proxy"
  feed_type = "GitHub"
  feed_uri  = "https://pkg.github.com/example"
  username  = "octopus-deploy"
  password  = local.github_token
}

locals {
  # The credentials of the example feeds. Octopus never returns them, so
  # this configuration is the only place they are held; a real deployment
  # reads them from a secret store rather than from the configuration.
  # The password or access token that logs in to the container registry.
  registry_password = "an-example-access-token"

  # The access key of the key pair used to read the Elastic Container Registry.
  registry_access_key = "AKIAIOSFODNN7REGISTRY"

  # The secret key of the key pair used to read the Elastic Container Registry.
  registry_secret_key = "registryEXAMPLESECRETKEY"

  # The access key of the key pair used to read the artifact bucket.
  artifact_access_key = "AKIAIOSFODNN7ARTIFACT"

  # The secret key of the key pair used to read the artifact bucket.
  artifact_secret_key = "artifactEXAMPLESECRETKEY"

  # The JSON key of the service account that reads the Google Cloud Storage buckets.
  service_account_json_key = jsonencode({
    type         = "service_account",
    project_id   = "example-project",
    private_key  = "-----BEGIN PRIVATE KEY-----\\nMIIB_placeholder\\n-----END PRIVATE KEY-----\\n",
    client_email = "octopus@example-project.iam.gserviceaccount.com",
    token_uri    = "https://oauth2.googleapis.com/token",
  })

  # The personal access token used to read the GitHub feed.
  github_token = "ghp_000000000000000000000000000000000000"
}
