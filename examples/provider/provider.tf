terraform {
  required_providers {
    octopusdeploy = {
      source  = "mcasperson/octopusdeploy"
      version = "~> 2.0"
    }
  }
}

provider "octopusdeploy" {
  address  = "https://octopus.example.com"
  api_key  = "API-XXXXXXXXXXXXX"
  space_id = "Spaces-321" # the ID of the space
}
