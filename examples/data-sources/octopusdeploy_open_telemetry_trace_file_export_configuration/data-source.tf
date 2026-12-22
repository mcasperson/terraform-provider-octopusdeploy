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

# The one OpenTelemetry trace file export configuration the instance holds. It is
# system wide, so a space does not narrow it, and Octopus answers with it whether
# or not anything has ever written to it, which on an instance no one has
# configured means the export it installs: traces written nowhere, a budget of
# 500 MB and no age limit.
data "octopusdeploy_open_telemetry_trace_file_export_configuration" "current" {}

# What the instance is told about the traces it may leave on its own disk, so the
# people who expect the traces of an instance to be readable - or to be gone - can
# be told which they are.
output "trace_export" {
  value = {
    enabled                    = data.octopusdeploy_open_telemetry_trace_file_export_configuration.current.enabled
    max_storage_size_megabytes = data.octopusdeploy_open_telemetry_trace_file_export_configuration.current.max_storage_size_megabytes
    retention_days             = data.octopusdeploy_open_telemetry_trace_file_export_configuration.current.retention_days
  }
}

# Whether there are trace files on the disk of the server to look at at all: an
# instance answering with export switched off is writing none now, though the
# files an earlier export left behind are still kept under whatever age and budget
# were in force while they were written.
output "traces_are_being_written" {
  value = data.octopusdeploy_open_telemetry_trace_file_export_configuration.current.enabled
}

# How much room the traces of this instance are allowed to take, which is what a
# disk full of trace files says about how the instance was configured rather than
# about how busy it has been: Octopus deletes the oldest files once the total
# passes this budget, aiming to land a 50 MB gap under it.
output "trace_disk_ceiling_megabytes" {
  value = data.octopusdeploy_open_telemetry_trace_file_export_configuration.current.max_storage_size_megabytes
}

# How long trace files survive regardless of the disk, `0` meaning they survive
# until the budget needs the disk for them. A long age beside a small budget is
# how an instance is configured to keep as much as its disk allows and no more.
output "trace_age_days" {
  value = data.octopusdeploy_open_telemetry_trace_file_export_configuration.current.retention_days
}
