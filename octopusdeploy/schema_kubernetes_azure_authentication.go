package octopusdeploy

import (
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/machines"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func expandKubernetesAzureAuthentication(values interface{}) *machines.KubernetesAzureAuthentication {
	flattenedAuthentication := firstBlock(values)

	authentication := machines.NewKubernetesAzureAuthentication()
	authentication.AccountID = blockValue[string](flattenedAuthentication, "account_id")
	authentication.AuthenticationType = "KubernetesAzure"
	authentication.ClusterName = blockValue[string](flattenedAuthentication, "cluster_name")
	authentication.ClusterResourceGroup = blockValue[string](flattenedAuthentication, "cluster_resource_group")
	authentication.AdminLogin = blockValue[string](flattenedAuthentication, "admin_login")

	return authentication
}

func flattenKubernetesAzureAuthentication(kubernetesAzureAuthentication *machines.KubernetesAzureAuthentication) []interface{} {
	if kubernetesAzureAuthentication == nil {
		return nil
	}

	return []interface{}{map[string]interface{}{
		"account_id":             kubernetesAzureAuthentication.AccountID,
		"cluster_name":           kubernetesAzureAuthentication.ClusterName,
		"cluster_resource_group": kubernetesAzureAuthentication.ClusterResourceGroup,
		"admin_login":            kubernetesAzureAuthentication.AdminLogin,
	}}
}

func getKubernetesAzureAuthenticationSchema() map[string]*schema.Schema {
	return map[string]*schema.Schema{
		"account_id": {
			Required: true,
			Type:     schema.TypeString,
		},
		"cluster_name": {
			Required: true,
			Type:     schema.TypeString,
		},
		"cluster_resource_group": {
			Required: true,
			Type:     schema.TypeString,
		},
		"admin_login": {
			Optional: true,
			Type:     schema.TypeString,
		},
	}
}
