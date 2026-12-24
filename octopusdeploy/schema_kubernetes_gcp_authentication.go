package octopusdeploy

import (
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/machines"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func expandKubernetesGcpAuthentication(values interface{}) *machines.KubernetesGcpAuthentication {
	flattenedAuthentication := firstBlock(values)

	authentication := machines.NewKubernetesGcpAuthentication()
	authentication.AccountID = blockValue[string](flattenedAuthentication, "account_id")
	authentication.ClusterName = blockValue[string](flattenedAuthentication, "cluster_name")
	authentication.ImpersonateServiceAccount = blockValue[bool](flattenedAuthentication, "impersonate_service_account")
	authentication.Project = blockValue[string](flattenedAuthentication, "project")
	authentication.Region = blockValue[string](flattenedAuthentication, "region")
	authentication.ServiceAccountEmails = blockValue[string](flattenedAuthentication, "service_account_emails")
	authentication.UseVmServiceAccount = blockValue[bool](flattenedAuthentication, "use_vm_service_account")
	authentication.Zone = blockValue[string](flattenedAuthentication, "zone")
	return authentication
}

func flattenKubernetesGcpAuthentication(kubernetesGcpAuthentication *machines.KubernetesGcpAuthentication) []interface{} {
	if kubernetesGcpAuthentication == nil {
		return nil
	}

	return []interface{}{map[string]interface{}{
		"account_id":                  kubernetesGcpAuthentication.AccountID,
		"cluster_name":                kubernetesGcpAuthentication.ClusterName,
		"impersonate_service_account": kubernetesGcpAuthentication.ImpersonateServiceAccount,
		"project":                     kubernetesGcpAuthentication.Project,
		"region":                      kubernetesGcpAuthentication.Region,
		"service_account_emails":      kubernetesGcpAuthentication.ServiceAccountEmails,
		"use_vm_service_account":      kubernetesGcpAuthentication.UseVmServiceAccount,
		"zone":                        kubernetesGcpAuthentication.Zone,
	}}
}

func getKubernetesGcpAuthenticationSchema() map[string]*schema.Schema {
	return map[string]*schema.Schema{
		"account_id": {
			Required: true,
			Type:     schema.TypeString,
		},
		"cluster_name": {
			Required: true,
			Type:     schema.TypeString,
		},
		"impersonate_service_account": {
			Optional: true,
			Type:     schema.TypeBool,
		},
		"project": {
			Required: true,
			Type:     schema.TypeString,
		},
		"region": {
			Optional: true,
			Type:     schema.TypeString,
		},
		"service_account_emails": {
			Optional: true,
			Type:     schema.TypeString,
		},
		"use_vm_service_account": {
			Optional: true,
			Type:     schema.TypeBool,
		},
		"zone": {
			Optional: true,
			Type:     schema.TypeString,
		},
	}
}
