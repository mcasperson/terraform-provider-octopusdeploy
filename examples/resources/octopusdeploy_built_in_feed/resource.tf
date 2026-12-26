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

# Every space has exactly one built-in feed, which Octopus refuses to delete
# ("The built-in feeds cannot be deleted."). This resource adopts it and manages
# its retention settings; destroying the resource leaves the feed and its
# settings in place, so stopping management leaves the last written policy.
resource "octopusdeploy_built_in_feed" "example" {
  # Delete packages that no release uses after 30 days, and the build
  # information of such packages. The value is from 1 to 730000. A new space
  # starts with the retention period its licence allows - 90 days on a trial
  # licence.
  delete_unreleased_packages_after_days = 30

  # Whether packages associated with a release may be deleted too. The packages
  # the project and runbook dashboards show are always kept either way; with
  # this off, every package a release or runbook snapshot references is kept as
  # well. With this on, older releases can lose their packages. It does nothing
  # while delete_unreleased_packages_after_days is absent.
  delete_packages_associated_with_releases = false

  # Re-index package files held on disk into the repository index when Octopus
  # starts, by queuing a SynchronizeBuiltInPackageRepositoryIndex task.
  is_built_in_repo_sync_enabled = false

  # Uncomment to manage the built-in feed of another space instead. Naming a
  # different space replaces this resource with one managing that space's feed;
  # leaving the attribute out uses the space the provider is configured with,
  # and afterwards keeps the space already managed.
  # space_id = "Spaces-2"

  # Note that every setting above is written as configured: an attribute left
  # out is sent as null, which for the retention period means "keep packages
  # forever" rather than "leave the existing policy alone".
}

# The feed ID can be used wherever a step or package reference needs a feed. It
# is "feeds-builtin" in a space carried over from an older Octopus and a normal
# "Feeds-..." ID in a space created recently, so read it rather than hard-code
# it.
output "built_in_feed_id" {
  value = octopusdeploy_built_in_feed.example.feed_id
}
