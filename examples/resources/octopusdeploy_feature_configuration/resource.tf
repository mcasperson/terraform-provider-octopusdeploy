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

# Octopus keeps one feature configuration for the whole instance - the switches
# it shows under Settings > Experimental Features - so it belongs to no space and
# every space shares it. Destroying this resource changes nothing: Octopus offers
# no way of removing the configuration or of handing a feature back to it, so the
# values written here are the values the instance keeps until something else
# writes them.
resource "octopusdeploy_feature_configuration" "features" {
  # Whether Octopus offers the workers it runs inside itself.
  built_in_worker_enabled = true

  # Whether the action templates published outside Octopus Deploy are offered
  # beside the ones this instance holds.
  community_action_templates_enabled = true

  # Whether Octopus acts on the webhooks a webhook trigger sends it. Every
  # webhook trigger stays configured while this is off; none of them fires.
  webhook_trigger_enabled = true

  # Whether Octopus offers the Octopus Deploy GitHub App.
  github_app_enabled = false

  # The edition a script step uses when the step itself names none. Octopus
  # accepts `Desktop` and `Core`, and reads any other name as a request it
  # cannot parse. Leaving this out clears the edition the instance holds and lets
  # the machine a step runs on decide.
  default_powershell_edition = "Core"

  # The help sidebar and the link it shows beside its help. Octopus shows a label
  # only beside a link, so naming one without the other is refused, and it
  # replaces both with every write, so leaving one out clears it. The link has to
  # be an http:, https:, mailto: or tel: URI, the label has to be between 2 and
  # 38 characters, and neither may have whitespace around it, because Octopus
  # trims what it stores and reports what it stored.
  help_sidebar_enabled            = true
  help_sidebar_support_link       = "https://example.com/octopus-support"
  help_sidebar_support_link_label = "Talk to the platform team"

  # A feature left out of this resource keeps whatever the instance already holds
  # for it, because Octopus changes only the features a request names. The state
  # of this resource reports the value that was kept, so the next plan names no
  # change for it:
  #
  #   kubernetes_cloud_target_discovery_enabled = true
  #
  # The experimental screens of the web interface are reported but never written,
  # because Octopus ignores any request to change them:
  #
  #   experimental_ui_feature_enabled
}

# A configuration that names one feature alone is enough to switch it, because
# Octopus changes only the features a request names, and leaves the other features
# of the instance as they are. It still clears the default PowerShell edition and
# the help sidebar link and its label, which Octopus replaces with every write:
#
#   resource "octopusdeploy_feature_configuration" "built_in_workers" {
#     built_in_worker_enabled = true
#   }
#
# Two resources of this type in one configuration manage the same document, so
# each one rewrites what the other wrote; one of them per instance is all Octopus
# has for these switches to land in.
