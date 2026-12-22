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

# every Platform Hub Azure Subscription account; Platform Hub accounts belong to
# the whole instance, so the space does not narrow them
data "octopusdeploy_platform_hub_azure_subscription_accounts" "all" {}

# the account with exactly this name
data "octopusdeploy_platform_hub_azure_subscription_accounts" "management" {
  name = "Azure management certificate"
}

# every account whose name contains "azure", matched without regard to case
data "octopusdeploy_platform_hub_azure_subscription_accounts" "partial" {
  partial_name = "azure"
}

output "certificate_thumbprints" {
  value = {
    for account in data.octopusdeploy_platform_hub_azure_subscription_accounts.all.platform_hub_azure_subscription_accounts :
    account.name => account.certificate_thumbprint
  }
}
