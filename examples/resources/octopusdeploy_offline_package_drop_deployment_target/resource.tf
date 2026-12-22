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

resource "octopusdeploy_environment" "offline_package_drop_example" {
  name        = "Offline package drop env (OK to delete)"
  description = "Environment used by the offline package drop deployment target example"
}

resource "octopusdeploy_machine_policy" "offline_package_drop_example" {
  name = "Offline package drop target machine policy (OK to delete)"
}

resource "octopusdeploy_offline_package_drop_deployment_target" "example" {
  applications_directory            = "/tmp/applications"
  environments                      = [octopusdeploy_environment.offline_package_drop_example.id]
  is_disabled                       = true
  machine_policy_id                 = octopusdeploy_machine_policy.offline_package_drop_example.id
  name                              = "Offline Package Drop Deployment Target (OK to Delete)"
  roles                             = ["Development Team", "System Administrators"]
  tenanted_deployment_participation = "Untenanted"

  # the X509 thumbprint of the Tentacle installed in offline mode; hex digits only
  thumbprint = "00112233445566778899AABBCCDDEEFF00112233"

  working_directory = "/tmp/working"

  # write-only: Octopus Server uses this to encrypt sensitive variables in the
  # dropped package and never returns it
  sensitive_variables_encryption_password = "Password01!"

  destination {
    destination_type = "FileSystem"
    drop_folder_path = "/tmp/packages"
  }
}
