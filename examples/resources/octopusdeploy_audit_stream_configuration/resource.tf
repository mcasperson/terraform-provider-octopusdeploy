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

# Octopus streams the events of its audit log to one external destination through
# one audit stream configuration, which is system wide, so it belongs to no space
# and every space shares it. Destroying this resource empties that configuration,
# because emptying it is all Octopus offers for the singleton document it stores.
resource "octopusdeploy_audit_stream_configuration" "audit_log" {
  # Whether Octopus sends anything to the destination it holds. A configuration
  # that is not active keeps the destination without streaming to it, which is how
  # Octopus reads one in which this is left out.
  active = true

  # The note Octopus shows beside the configuration.
  description = "Audit events for the security team"

  # The Splunk HTTP Event Collector the events go to. Octopus holds one
  # destination, so naming another destination below replaces this one rather than
  # standing beside it. The token of that collector is the credential Octopus
  # sends events with: it never returns one, so this configuration is the only
  # place it is held - which is why the first plan after importing an existing
  # configuration writes this token back. The value here is a placeholder - a real
  # deployment reads it from wherever its secret store keeps it rather than
  # writing it into the state of a module that is published as documentation.
  splunk = {
    endpoint              = "https://splunk.example.com:8088/services/collector/event"
    event_collector_token = "00000000-0000-0000-0000-000000000000"
  }
}

# An OpenTelemetry collector names the protocol it speaks, the headers to send and
# a secret that the endpoint and the header values stand in for with `#{Secret}`,
# which Octopus expands when it connects. A secret that nothing names, and a
# `#{Secret}` that no secret backs, are both refused. Only the secret is stored as
# a credential, so do not write one into a header directly. Octopus adds /v1/logs
# to the endpoint unless it is there already:
#
#   open_telemetry = {
#     endpoint = "https://otel.example.com:4318"
#     protocol = "HttpProtobuf"
#     headers = {
#       Authorization = "Bearer #{Secret}"
#     }
#     secret = "the credential that token stands for"
#   }
#
# The URL of a Sumo Logic hosted collector is itself a credential, so Octopus
# keeps it as one and never reports it:
#
#   sumo_logic = {
#     endpoint = "https://sumologic.example.com/api/v1/collectors/http/1234567890"
#   }
#
# Leaving all three out is not a configuration this resource manages, because it
# is the absence of one, and Octopus holds a configuration that names no
# destination whether or not anything streams through it.
