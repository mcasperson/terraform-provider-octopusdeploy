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

# The library variable set the data source looks up. The data source is read
# after this resource is created, so it finds the library variable set rather
# than an empty result.
resource "octopusdeploy_library_variable_set" "example" {
  name        = "Example shared settings"
  description = "Settings shared by every project that includes this variable set."

  template {
    default_value = "support@example.com"
    help_text     = "The address support requests are sent to."
    label         = "Support email"
    name          = "SupportEmail"
  }
}

data "octopusdeploy_library_variable_sets" "example" {
  partial_name = "Example shared settings"
  skip         = 0
  take         = 10

  depends_on = [octopusdeploy_library_variable_set.example]
}

output "library_variable_sets" {
  value = data.octopusdeploy_library_variable_sets.example.library_variable_sets
}
