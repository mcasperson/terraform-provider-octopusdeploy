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

resource "octopusdeploy_environment" "k8s_example" {
  name        = "Kubernetes cluster env (OK to delete)"
  description = "Environment used by the Kubernetes cluster deployment target example"
}

resource "octopusdeploy_aws_account" "k8s_example" {
  access_key = "AKIAIOSFODNN7EXAMPLE"
  name       = "Kubernetes cluster AWS account (OK to delete)"
  secret_key = "wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY" # read this from a secure environment/store
}

resource "octopusdeploy_kubernetes_cluster_deployment_target" "k8s-target" {
  cluster_url                       = "https://kubernetes.example.com:1234/"
  environments                      = [octopusdeploy_environment.k8s_example.id]
  name                              = "Kubernetes Cluster Deployment Target (OK to Delete)"
  roles                             = ["Development Team", "System Administrators"]
  tenanted_deployment_participation = "Untenanted"

  # credentials used to resolve the cluster name in the AWS account above
  aws_account_authentication {
    account_id   = octopusdeploy_aws_account.k8s_example.id
    cluster_name = "example-cluster"
  }
}
