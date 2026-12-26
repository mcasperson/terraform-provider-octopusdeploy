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

# Octopus Server ships exactly three built-in rate limiting policies, so there is one
# resource per slug. The settings are instance-wide: space_id only selects the space the
# provider talks to, and every space shares the same three policies.

# Unauthenticated requests. Octopus defaults to 60 requests per minute and a burst of
# 200, enabled on an instance first installed at 2026.3 or later.
resource "octopusdeploy_built_in_rate_limiting_policy" "unauthenticated" {
  slug                = "anon"
  is_enabled          = true
  requests_per_minute = 60
  burst_limit         = 200
  audit_mode          = false
}

# Requests from everybody who is signed in and is not an AI agent. That includes API keys,
# service accounts and Terraform itself, so a low limit also slows down Terraform. Octopus reports the policy it is applying on every response in the
# Octopus-RateLimit-Policy header as l=<burst_limit>;rpm=<requests_per_minute>, so the
# header is the quickest way to confirm what a running instance is enforcing.
resource "octopusdeploy_built_in_rate_limiting_policy" "authenticated_human" {
  slug                = "user"
  is_enabled          = true
  requests_per_minute = 600
  burst_limit         = 200
  audit_mode          = false
}

# Requests from an authenticated AI agent. Octopus enforces this policy by default on every
# instance. Set audit_mode to true to only record the requests above the limit, which is how
# new limits are observed before they are enforced. The policy then refuses nothing.
resource "octopusdeploy_built_in_rate_limiting_policy" "authenticated_agent" {
  slug                = "agent"
  is_enabled          = true
  requests_per_minute = 120
  burst_limit         = 200
  audit_mode          = false
}

# Destroying these resources only forgets them. The policies cannot be deleted, so their
# last-applied settings stay in force on the server after the configuration is removed.
