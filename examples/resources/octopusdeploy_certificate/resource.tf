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

resource "octopusdeploy_certificate" "example" {
  certificate_data = "a-base-64-encoded-string-representing-the-certificate-data"
  name             = "Development Certificate"
  password         = "###########" # required; get from secure environment/store
}
