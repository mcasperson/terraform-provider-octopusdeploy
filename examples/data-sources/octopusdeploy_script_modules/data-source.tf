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

resource "octopusdeploy_script_module" "example" {
  description = "A script module to use."
  name        = "Hello Octopus Script Module"

  script {
    body   = "function Say-Hello()\r\n{\r\n    Write-Output \"Hello, Octopus!\"\r\n}\r\n"
    syntax = "PowerShell"
  }
}

# The filters are literal, so Terraform would read this data source while planning
# and find nothing. depends_on makes the read wait for the script module above.
data "octopusdeploy_script_modules" "example" {
  ids          = [octopusdeploy_script_module.example.id]
  partial_name = "Hello Octopus"
  skip         = 0
  take         = 100

  depends_on = [octopusdeploy_script_module.example]
}

output "script_module_names" {
  value = [for m in data.octopusdeploy_script_modules.example.script_modules : m.name]
}
