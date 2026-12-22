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

# every build information record of the space; the space is the only scope the
# Octopus endpoint has, so a package with several versions answers with one
# record per version
data "octopusdeploy_build_information" "all" {
}

# the records of one package, matched on the whole package ID; the provider
# applies this match itself, so a package ID that is only part of another
# package ID answers with nothing
data "octopusdeploy_build_information" "checkout" {
  package_id = "Acme.Checkout"
}

# every record whose package ID contains "Acme", which Octopus matches without
# regard to case
data "octopusdeploy_build_information" "acme" {
  partial_name = "acme"
}

# specific records by ID
data "octopusdeploy_build_information" "by_id" {
  ids = ["BuildInformation-1", "BuildInformation-2"]
}

# paging over the records of a space
data "octopusdeploy_build_information" "second_page" {
  skip = 10
  take = 10
}

# records in a space other than the one the provider is configured with
data "octopusdeploy_build_information" "other_space" {
  space_id = "Spaces-2"
}

# the commits behind the newest record of a package, which is what a deployment
# of that version of the package changed
output "checkout_commits" {
  value = [
    for record in data.octopusdeploy_build_information.checkout.build_information :
    {
      version = record.version
      commits = [for commit in record.commits : commit.comment]
    }
  ]
}
