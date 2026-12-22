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

# An Azure management certificate account in the Platform Hub, available to every
# space. The certificate is a base64 encoded PFX file that includes the private
# key and has no password.
resource "octopusdeploy_platform_hub_azure_subscription_account" "example" {
  name            = "Azure management certificate"
  description     = "Managed by Terraform"
  subscription_id = "00000000-0000-0000-0000-000000000000"
  certificate     = filebase64("path/to/management-certificate.pfx")
}

# Without a certificate, Octopus generates one when the account is created.
# Upload its public key to the Azure subscription.
resource "octopusdeploy_platform_hub_azure_subscription_account" "generated" {
  name            = "Azure management certificate (generated)"
  subscription_id = "00000000-0000-0000-0000-000000000000"
}

# An account for an isolated Azure environment, which needs its endpoints.
resource "octopusdeploy_platform_hub_azure_subscription_account" "china" {
  name                    = "Azure China"
  subscription_id         = "00000000-0000-0000-0000-000000000000"
  certificate             = filebase64("path/to/management-certificate.pfx")
  azure_environment       = "AzureChinaCloud"
  management_endpoint     = "https://management.core.chinacloudapi.cn/"
  storage_endpoint_suffix = "core.chinacloudapi.cn"
}

output "generated_certificate_thumbprint" {
  value = octopusdeploy_platform_hub_azure_subscription_account.generated.certificate_thumbprint
}
