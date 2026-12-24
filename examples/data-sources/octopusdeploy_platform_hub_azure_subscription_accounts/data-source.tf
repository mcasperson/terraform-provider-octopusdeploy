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

locals {
  # Throwaway passwordless PFX with a private key; safe to publish as an example.
  management_certificate = "MIIELAIBAzCCA+IGCSqGSIb3DQEHAaCCA9MEggPPMIIDyzCCAoIGCSqGSIb3DQEHBqCCAnMwggJvAgEAMIICaAYJKoZIhvcNAQcBMFcGCSqGSIb3DQEFDTBKMCkGCSqGSIb3DQEFDDAcBAg7t9yWp6BN0gICCAAwDAYIKoZIhvcNAgkFADAdBglghkgBZQMEASoEEBSfDGnI8mm5im+x6iA1cNSAggIAQslOIRGeKSUTPNgCVi8zX5RP1qr0rZdZhkV472Rind/8wVR4g5oH+4XKk0OSJXhuxMkRvhw6VyHskpGAvyAUVCeMgkHm/n3+5uwEUVSSwx06j3noqtbDiaGGk1RgEfJpPB3C+6v7ZDtnsmAQnZ6HZHKwJVppbWZmMCtSxqHRKxuojm4bm1GsYLmHkKTcZttHMzy+39IF92aJ7yxDXg/C4f91M2AnDl1ypBRBvNERCtcMCXkam1+Z3Ije2K8DCa150cXDqkhdHP3mIh3ulUtny3MA12svpvLbWVJJsYsWuZuJC94B9QjX2VeJjpV6RH6nfEDN26WlCRkCBrH77BYt+xJFn4BzCb3eYuAxCKJn8y43xaIVNj2V+D+XLail1ceS/GKtbV3GMjvBEwsHkgtE0SyILKFUkU5k6+VNDVhVr1bWosrrtlLSI5LJq1z9VEN7MRkAvwn0c1Pn5b4NUhIQrbLnNSbe3bNR0/Zxu2YL7nRB7hOlChwIIFZEVGV+7jqYHEfzNUTOVk9pjZyRIQcCg5a0ZC+T0gibJuqIZM2HTAEtufIRDe7Sry2NtsVOViYUocfsdsj3psOViT6uRoARGLjqArjL7LqxY9igeLwX1uUL9luYg8HR/nc+M2HMmuPGKznXPg+8iHfzpydLNMAYgzflSbsfxR3kMb1UmSHlg/UwggFBBgkqhkiG9w0BBwGgggEyBIIBLjCCASowggEmBgsqhkiG9w0BDAoBAqCB7zCB7DBXBgkqhkiG9w0BBQ0wSjApBgkqhkiG9w0BBQwwHAQIGcZ5fm+0DSMCAggAMAwGCCqGSIb3DQIJBQAwHQYJYIZIAWUDBAEqBBBG4b+9Ts0m9nu9c3jI+2NxBIGQA3bnLr70FqVUYJ3Nduz3C56DP5/MZ27L+1BYYqABvtvNRl8NBTWRNK2lLyZ7g0c5FcFV70z3swQG8xfd/u8xNhPrL3Q37BSWHdwtKLGNCCEfyQZkiL7A7sZV3FP9YxtlLzZXgiRHQrRjW8nO8i5Lu1gdQn9Gzlkg0oBwUKd8rH1lyczOJuyJPTdyaNux3/WFMSUwIwYJKoZIhvcNAQkVMRYEFP47lFAsgtAwzm59yaoaauHmQe2vMEEwMTANBglghkgBZQMEAgEFAAQgx1KTDToLU0HJxUeg1Q/zZdRV8t6pX9JLD38nbYnbvoYECKPROuTAqy1MAgIIAA=="
}

# A Platform Hub Azure Subscription account for the data sources to find. Platform Hub
# accounts belong to the whole instance, so the space does not narrow them.
resource "octopusdeploy_platform_hub_azure_subscription_account" "example" {
  name            = "Example Azure management certificate"
  description     = "Managed by Terraform"
  subscription_id = "00000000-0000-0000-0000-000000000000"
  certificate     = local.management_certificate
}

# every Platform Hub Azure Subscription account; Platform Hub accounts belong to
# the whole instance, so the space does not narrow them
data "octopusdeploy_platform_hub_azure_subscription_accounts" "all" {
  depends_on = [octopusdeploy_platform_hub_azure_subscription_account.example]
}

# the account with exactly this name
data "octopusdeploy_platform_hub_azure_subscription_accounts" "management" {
  name       = octopusdeploy_platform_hub_azure_subscription_account.example.name
  depends_on = [octopusdeploy_platform_hub_azure_subscription_account.example]
}

# every account whose name contains "example azure", matched without regard to case
data "octopusdeploy_platform_hub_azure_subscription_accounts" "partial" {
  partial_name = "example azure"
  depends_on   = [octopusdeploy_platform_hub_azure_subscription_account.example]
}

output "certificate_thumbprints" {
  value = {
    for account in data.octopusdeploy_platform_hub_azure_subscription_accounts.all.platform_hub_azure_subscription_accounts :
    account.name => account.certificate_thumbprint
  }
}
