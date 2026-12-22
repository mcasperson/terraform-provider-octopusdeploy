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
resource "octopusdeploy_build_information" "checkout_1_0_0" {
  package_id        = "Acme.Checkout"
  version           = "1.0.0"
  branch            = "main"
  build_environment = "TeamCity"
  build_number      = "142"
  build_url         = "https://ci.example.com/project/acme-checkout/build/142"
  vcs_type          = "Git"
  vcs_root          = "https://github.com/acme/checkout"
  vcs_commit_number = "6c1f9a4"

  # Octopus stores the commits in the order they are declared and builds each
  # link_url from vcs_root, so declaring them oldest first keeps the list stable.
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

# Octopus reads the work items out of the commit messages itself, through the
# issue trackers it has installed, and reports which one they came from, so both
# are read back rather than declared.
output "checkout_release_notes" {
  value = {
    "1.0.0" = [for commit in octopusdeploy_build_information.checkout_1_0_0.commits : commit.comment]
    "1.1.0" = octopusdeploy_build_information.checkout_1_1_0.vcs_commit_url
  }
}
