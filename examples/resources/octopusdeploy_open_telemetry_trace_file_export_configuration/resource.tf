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

# Octopus keeps one OpenTelemetry trace file export configuration for the whole
# instance, so it belongs to no space, every space shares it, and it decides
# whether the instance writes the OpenTelemetry traces it collects to files on the
# disk of the server, how much of that disk those files may take between them, and
# how long they are kept. Destroying this resource changes nothing: Octopus offers
# no way of removing the configuration, so the export written here is what the
# instance keeps until something else writes it, and the trace files that export
# has already written are left where they are.
resource "octopusdeploy_open_telemetry_trace_file_export_configuration" "instance" {
  # Whether traces are written to files at all. An instance is installed writing
  # none, which is what makes this the setting that has to be switched before
  # anything can be read from the traces of the instance without a collector
  # listening over the network. An instance running under an Octopus Cloud licence
  # refuses this being switched on, because Cloud has no disk of its own for the
  # traces to pile up on, unless the instance is started with
  # OCTOPUS__OpenTelemetryTraceFileExport__AllowInOctopusCloud set.
  enabled = true

  # How much of the disk of the server the trace files may take between them.
  # Octopus rolls each trace file over at 50 MB and deletes the oldest ones once
  # the total passes this budget, aiming to come back down to a like-sized gap
  # under it so new traces have somewhere to land, which is why the budget is a
  # ceiling on the disk this feature consumes rather than a target. Octopus refuses
  # a budget below 250 MB outright, so an instance with less disk to spare is
  # better served by leaving export off than by naming a small budget here.
  max_storage_size_megabytes = 500

  # How many days trace files are kept for, counted from when each was written.
  # The age is a second way of clearing up beside the storage budget rather than a
  # guarantee of either: a file is deleted when it is older than this, or earlier
  # when the budget needs the disk. 0 switches the age alone off, which keeps
  # everything until the budget runs out; it is not how the traces are thrown away,
  # and Octopus refuses an age below it.
  retention_days = 7
}

# What the instance currently holds, which is everything this configuration
# reports back: Octopus answers the whole configuration with every read, so
# nothing here is known only to the state. The ID is the fixed one of the
# singleton that stores these settings, because Octopus names no ID of this
# configuration at all.
output "trace_export" {
  value = {
    id                         = octopusdeploy_open_telemetry_trace_file_export_configuration.instance.id
    enabled                    = octopusdeploy_open_telemetry_trace_file_export_configuration.instance.enabled
    max_storage_size_megabytes = octopusdeploy_open_telemetry_trace_file_export_configuration.instance.max_storage_size_megabytes
    retention_days             = octopusdeploy_open_telemetry_trace_file_export_configuration.instance.retention_days
  }
}

# Whether the traces of this instance can be read from its disk at all without
# anything having to be set up first: an instance answering with export switched
# off has trace files only if it stopped exporting them recently, and the ones it
# already wrote are still there, kept under the age and budget that were in force
# while they were being written.
output "traces_are_on_disk" {
  value = octopusdeploy_open_telemetry_trace_file_export_configuration.instance.enabled
}

# Octopus requires all three settings of every request it accepts, so a
# configuration naming one of them is still written a whole three of them: the
# provider takes whatever the configuration leaves out from the instance rather
# than settling on a value of its own. That is how a change to the age of the
# trace files lands without switching export off, and how a change to export lands
# without the budget being reset:
#
#   resource "octopusdeploy_open_telemetry_trace_file_export_configuration" "cleanup_only" {
#     retention_days = 2
#   }
#
# An instance whose export was switched in the web interface is adopted the same
# way, by naming nothing at all:
#
#   resource "octopusdeploy_open_telemetry_trace_file_export_configuration" "adopted" {}
#
# The settings of that configuration then hold whatever the instance was holding,
# which on an instance that has never been configured is the export Octopus
# installs it with: nothing written, a budget of 500 MB and no age limit.
#
# Two resources of this type in one configuration manage the same document, so
# each one rewrites what the other wrote; one of them per instance is all Octopus
# has for these settings to land in.
#
# The files this configuration governs are read and cleared through the web
# interface of the instance rather than through Terraform: this resource writes
# the settings, and destroys leaving both the settings and the files behind.
