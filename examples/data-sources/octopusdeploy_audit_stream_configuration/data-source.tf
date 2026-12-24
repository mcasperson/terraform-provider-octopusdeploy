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

# The one audit stream configuration the instance holds. It is system wide, so a
# space does not narrow it, and it is reported without the credentials it holds -
# a Splunk token, a Sumo Logic URL and an OpenTelemetry secret - which Octopus
# never returns.
data "octopusdeploy_audit_stream_configuration" "current" {}

# A configuration can hold a destination and still send nothing to it, so whether
# the audit log streams is worth knowing apart from where it would go.
output "audit_events_are_streamed" {
  value = data.octopusdeploy_audit_stream_configuration.current.active
}

# Which destination the instance holds, and what of it Octopus reports. A Sumo
# Logic configuration reports that it holds one and nothing else, because the URL
# of a Sumo Logic source is the credential that reaches it. Whether the block is
# present is the only thing reported about it, so that boolean is marked as not
# sensitive: comparing the sensitive block against null would otherwise make the
# whole output sensitive, and Terraform would refuse to show it.
output "audit_stream_destination" {
  value = {
    open_telemetry = try(data.octopusdeploy_audit_stream_configuration.current.open_telemetry.endpoint, null)
    splunk         = try(data.octopusdeploy_audit_stream_configuration.current.splunk.endpoint, null)
    sumo_logic     = nonsensitive(data.octopusdeploy_audit_stream_configuration.current.sumo_logic != null)
  }
}

# The protocol and the headers of an OpenTelemetry destination are reported as
# Octopus holds them, which is the unexpanded form of anything naming the secret
# token, so a check that the right collector is configured can be written against
# them without the credential itself.
output "audit_stream_protocol" {
  value = try(data.octopusdeploy_audit_stream_configuration.current.open_telemetry.protocol, null)
}
