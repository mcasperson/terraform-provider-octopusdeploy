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

# The data source only finds targets that already exist, so this example creates
# one to find. The depends_on makes Terraform read the data source after the target
# exists; without it the read happens during planning and returns an empty list.
resource "octopusdeploy_environment" "k8s_example" {
  name        = "Kubernetes cluster data source env (OK to delete)"
  description = "Environment used by the Kubernetes cluster deployment target data source example"
}

resource "octopusdeploy_aws_account" "k8s_example" {
  access_key = "AKIAIOSFODNN7EXAMPLE"
  name       = "Kubernetes cluster data source AWS account (OK to delete)"
  secret_key = "wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY" # read this from a secure environment/store
}

resource "octopusdeploy_kubernetes_cluster_deployment_target" "k8s_example" {
  cluster_url                       = "https://kubernetes.example.com:1234/"
  environments                      = [octopusdeploy_environment.k8s_example.id]
  name                              = "Kubernetes Cluster Data Source Target (OK to Delete)"
  roles                             = ["Development Team"]
  tenanted_deployment_participation = "Untenanted"

  # credentials used to resolve the cluster name in the AWS account above
  aws_account_authentication {
    account_id   = octopusdeploy_aws_account.k8s_example.id
    cluster_name = "example-cluster"
  }
}

data "octopusdeploy_kubernetes_cluster_deployment_targets" "example" {
  partial_name = "Kubernetes Cluster Data Source Target"
  skip         = 0
  take         = 10

  depends_on = [octopusdeploy_kubernetes_cluster_deployment_target.k8s_example]
}
