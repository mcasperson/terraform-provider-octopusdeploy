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

# A phase names the environments it deploys to, so those environments have to
# exist before the lifecycle does.
resource "octopusdeploy_environment" "development" {
  name = "Retention development (OK to Delete)"
}

resource "octopusdeploy_environment" "production" {
  name = "Retention production (OK to Delete)"
}

resource "octopusdeploy_lifecycle" "example" {
  description = "A lifecycle with a development phase and an optional production phase."
  name        = "Test Lifecycle (OK to Delete)"

  # Retention is set with a strategy. "Count" keeps `quantity_to_keep` items
  # measured in `unit`; "Forever" keeps everything; "Default" defers to the
  # space-wide default retention and takes no other attribute.
  release_retention_with_strategy {
    strategy         = "Count"
    quantity_to_keep = 30
    unit             = "Days"
  }

  tentacle_retention_with_strategy {
    strategy = "Forever"
  }

  phase {
    automatic_deployment_targets = [octopusdeploy_environment.development.id]
    name                         = "Development"

    # A phase that names no retention inherits the retention of the lifecycle.
    release_retention_with_strategy {
      strategy         = "Count"
      quantity_to_keep = 1
      unit             = "Days"
    }
  }

  phase {
    is_optional_phase           = true
    name                        = "Production"
    optional_deployment_targets = [octopusdeploy_environment.production.id]
  }
}
