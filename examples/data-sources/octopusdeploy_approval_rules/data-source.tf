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

# The approval rule collection endpoint exposes only a partial name filter, so
# `name` is matched exactly by the provider and `partial_name` is matched
# case-insensitively as a substring.
data "octopusdeploy_approval_rules" "billing_gate" {
  name = "Billing production gate"
}

output "billing_gate_id" {
  value = data.octopusdeploy_approval_rules.billing_gate.approval_rules[0].id
}

# Every rule whose name contains a word, regardless of case.
data "octopusdeploy_approval_rules" "production" {
  partial_name = "production"
}

# Specific rules by ID.
data "octopusdeploy_approval_rules" "selected" {
  ids = [data.octopusdeploy_approval_rules.billing_gate.approval_rules[0].id]
}

# Rules in another space.
data "octopusdeploy_approval_rules" "other_space" {
  space_id     = "Spaces-2"
  partial_name = "gate"
}
