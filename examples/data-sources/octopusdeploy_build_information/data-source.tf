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

# The records this reads, so the snippet stands on its own. Octopus identifies a
# record by its package ID and version together, so one package with two versions
# is two records.
resource "octopusdeploy_build_information" "shipping_1_0_0" {
  package_id        = "Acme.Shipping"
  version           = "1.0.0"
  branch            = "main"
  vcs_type          = "Git"
  vcs_root          = "https://github.com/acme/shipping"
  vcs_commit_number = "6c1f9a4"

  commits = [
    { id = "b7d2f10", comment = "Add the courier selector" },
    { id = "6c1f9a4", comment = "Fix the shipping rate lookup" },
  ]
}

resource "octopusdeploy_build_information" "shipping_1_1_0" {
  package_id = "Acme.Shipping"
  version    = "1.1.0"
  branch     = "main"
  vcs_type   = "Git"
  vcs_root   = "https://github.com/acme/shipping"
}

# every build information record of the space; the space is the only scope the
# Octopus endpoint has, so a package with several versions answers with one
# record per version.
#
# A data source that names no reference to another resource is read while the
# plan is being made, before the records above exist, so each read of this
# collection depends on them.
data "octopusdeploy_build_information" "all" {
  depends_on = [
    octopusdeploy_build_information.shipping_1_0_0,
    octopusdeploy_build_information.shipping_1_1_0,
  ]
}

# the records of one package, matched on the whole package ID without regard to
# case, so the lower-cased ID here finds them; a package ID that is only part of
# another package ID answers with nothing
data "octopusdeploy_build_information" "shipping" {
  package_id = lower(octopusdeploy_build_information.shipping_1_0_0.package_id)
}

# every record whose package ID contains "acme.ship", which Octopus matches
# without regard to case
data "octopusdeploy_build_information" "acme" {
  partial_name = "acme.ship"

  depends_on = [
    octopusdeploy_build_information.shipping_1_0_0,
    octopusdeploy_build_information.shipping_1_1_0,
  ]
}

# specific records by ID. This does not reorder the answer, which comes back in
# Octopus's own order, so match a record on its id or package_id rather than
# taking it by position.
data "octopusdeploy_build_information" "by_id" {
  ids = [
    octopusdeploy_build_information.shipping_1_0_0.id,
    octopusdeploy_build_information.shipping_1_1_0.id,
  ]
}

# paging over the records of a space, which the provider applies after its own
# filters
data "octopusdeploy_build_information" "second_page" {
  skip = 1
  take = 1

  depends_on = [
    octopusdeploy_build_information.shipping_1_0_0,
    octopusdeploy_build_information.shipping_1_1_0,
  ]
}

# records in a space other than the one the provider is configured with
resource "octopusdeploy_space" "build_records" {
  name                 = "Build information example space (OK to Delete)"
  space_managers_teams = ["teams-everyone"]

  # Octopus refuses to delete a space that holds a running task, so a stopped
  # queue leaves the space nothing to run.
  is_task_queue_stopped = true
}

resource "octopusdeploy_build_information" "tools" {
  space_id   = octopusdeploy_space.build_records.id
  package_id = "Acme.Tools"
  version    = "0.9.0"
  branch     = "main"
}

data "octopusdeploy_build_information" "other_space" {
  space_id = octopusdeploy_space.build_records.id

  # Naming the space is not a dependency on the record held there, so without
  # this the read can run before the record is written and answer nothing.
  depends_on = [octopusdeploy_build_information.tools]
}

# the commits behind each record of a package, which is what a deployment of that
# version of the package changed. link_url is empty unless the record names a
# version control system Octopus maps, which is Git and TFVC.
output "shipping_commits" {
  value = [
    for record in data.octopusdeploy_build_information.shipping.build_information :
    {
      version = record.version
      commits = [for commit in record.commits : commit.comment]
      links   = [for commit in record.commits : commit.link_url]
    }
  ]
}
