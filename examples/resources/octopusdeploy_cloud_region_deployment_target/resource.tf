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

resource "octopusdeploy_environment" "cloud_region_example" {
  name        = "Cloud region target environment (OK to delete)"
  description = "Environment used by the cloud region deployment target example"
}

# A cloud region target is a virtual target standing for a region rather than a
# machine: Octopus never health-checks it (health_status stays Healthy and
# is_in_process and has_latest_calamari are true although nothing connects), it
# contributes no variables, and package steps are skipped against it. Its steps
# run on a worker, so the worker pool below is what actually executes them.
resource "octopusdeploy_static_worker_pool" "cloud_region_example" {
  name        = "Cloud region target worker pool (OK to delete)"
  description = "Worker pool that runs steps against the cloud region deployment target"
}

# machine_policy_id must name a policy that exists in the space - an unknown id
# is refused with "Resource is not found or it doesn't exist in the current
# space context." - but Octopus keeps the stored policy for a later write that
# names none, so removing the attribute does not clear it. Removing
# default_worker_pool_id does clear the pool.
resource "octopusdeploy_machine_policy" "cloud_region_example" {
  name = "Cloud region target machine policy (OK to delete)"
}

# A target name is unique in the space, capped at 200 characters, never "all",
# and is trimmed as Octopus stores it, so do not pad it. Octopus keeps roles in a
# relational table and answers them alphabetically ignoring case, so list them
# the way Octopus reports them; any other order leaves roles in every plan.
# The endpoint block cannot be used here: it rejects communication_style
# "CloudRegion" (Octopus stores these targets with communication style "None"),
# and a block naming "None" is never sent, which leaves it in every later plan.
# No account can be attached either - Octopus drops any account named on the
# endpoint - and naming tenants or tenant tags while asking for "Untenanted" is
# answered with "Tenanted", which never converges.
resource "octopusdeploy_cloud_region_deployment_target" "example" {
  default_worker_pool_id            = octopusdeploy_static_worker_pool.cloud_region_example.id
  environments                      = [octopusdeploy_environment.cloud_region_example.id]
  machine_policy_id                 = octopusdeploy_machine_policy.cloud_region_example.id
  name                              = "Cloud Region Deployment Target (OK to Delete)"
  roles                             = ["Development Team", "System Administrators"]
  tenanted_deployment_participation = "Untenanted"
}
