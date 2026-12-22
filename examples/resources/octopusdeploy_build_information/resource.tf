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

# Build information tells Octopus where a package came from, so the releases and
# deployments that use it can show the branch, the build and the commits behind
# the package even though the package was built outside Octopus.
#
# Octopus identifies a record by its package ID and version together, matched
# without regard to case, and refuses a pair that already has a record, so a
# second resource written as "acme.checkout" is refused as a duplicate of this
# one. Import the record that exists rather than claiming its pair again.
resource "octopusdeploy_build_information" "checkout_1_0_0" {
  package_id        = "Acme.Checkout"
  version           = "1.0.0"
  branch            = "main"
  build_environment = "TeamCity"
  build_number      = "142"
  build_url         = "https://ci.example.com/project/acme-checkout/build/142"

  # Octopus has a commit link mapper for exactly two names, Git and TFVC, matched
  # exactly. GitHub, GitLab, Bitbucket and a lower case git all store, and leave
  # every link empty.
  vcs_type = "Git"

  # Nothing checks the repository URL; the Git link is the root joined to the
  # commit, so this answers https://github.com/acme/checkout/commit/6c1f9a4.
  vcs_root          = "https://github.com/acme/checkout"
  vcs_commit_number = "6c1f9a4"

  # Octopus stores the commits in the order they are declared and answers them
  # back in that order, so declaring them oldest first keeps the list stable. An
  # update replaces the whole record, so a commit left out - like any attribute
  # left out - is gone afterwards rather than kept.
  commits = [
    {
      id      = "b7d2f10"
      comment = "Add the promo code field"
    },
    {
      id      = "6c1f9a4"
      comment = "Fix promo code validation, CLOS-118"
    },
  ]
}

# A record belongs to one version of one package, because Octopus identifies it
# by that pair. Another version is another record, and changing the package ID or
# the version of an existing record replaces it rather than moving it.
resource "octopusdeploy_build_information" "checkout_1_1_0" {
  package_id        = "Acme.Checkout"
  version           = "1.1.0"
  branch            = "main"
  build_environment = "TeamCity"
  build_number      = "168"
  vcs_type          = "Git"
  vcs_root          = "https://github.com/acme/checkout"
  vcs_commit_number = "9d3b7c2"
}

# A record can be written into another space, which is how the build information
# for a package reaches a space that holds its own copy of a project. Changing
# space_id replaces the record rather than moving it.
resource "octopusdeploy_space" "release_tools" {
  name                 = "Release tools (OK to Delete)"
  space_managers_teams = ["teams-everyone"]

  # Octopus refuses to delete a space that holds a running task, so a stopped
  # queue leaves the space nothing to run.
  is_task_queue_stopped = true
}

resource "octopusdeploy_build_information" "checkout_in_tools" {
  space_id   = octopusdeploy_space.release_tools.id
  package_id = "Acme.Checkout"
  version    = "1.0.0"
  branch     = "main"
  vcs_type   = "Git"
  vcs_root   = "https://github.com/acme/checkout"
}

# Octopus reads the work items out of the commit messages itself, through the
# issue trackers the instance has enabled, and reports which one they came from,
# so both are read back rather than declared. Both are empty, and empty warnings
# are normal, on an instance with no issue tracker enabled.
output "checkout_release_notes" {
  value = {
    "1.0.0" = [for commit in octopusdeploy_build_information.checkout_1_0_0.commits : commit.comment]
    "1.1.0" = octopusdeploy_build_information.checkout_1_1_0.vcs_commit_url
    "tools" = octopusdeploy_build_information.checkout_in_tools.space_id
  }
}
