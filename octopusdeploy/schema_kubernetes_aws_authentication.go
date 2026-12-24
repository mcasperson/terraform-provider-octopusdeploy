package octopusdeploy

import (
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/machines"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func expandKubernetesAwsAuthentication(values interface{}) *machines.KubernetesAwsAuthentication {
	flattenedAuthentication := firstBlock(values)

	authentication := machines.NewKubernetesAwsAuthentication()
	authentication.AccountID = blockValue[string](flattenedAuthentication, "account_id")
	authentication.AssumedRoleARN = blockValue[string](flattenedAuthentication, "assumed_role_arn")
	authentication.AssumedRoleSession = blockValue[string](flattenedAuthentication, "assumed_role_session")
	authentication.AssumeRole = blockValue[bool](flattenedAuthentication, "assume_role")
	authentication.AssumeRoleExternalID = blockValue[string](flattenedAuthentication, "assume_role_external_id")
	authentication.AssumeRoleSessionDuration = blockValue[int](flattenedAuthentication, "assume_role_session_duration")
	authentication.AuthenticationType = "KubernetesAws"
	authentication.ClusterName = blockValue[string](flattenedAuthentication, "cluster_name")
	authentication.UseInstanceRole = blockValue[bool](flattenedAuthentication, "use_instance_role")
	return authentication
}

func flattenKubernetesAwsAuthentication(kubernetesAwsAuthentication *machines.KubernetesAwsAuthentication) []interface{} {
	if kubernetesAwsAuthentication == nil {
		return nil
	}

	return []interface{}{map[string]interface{}{
		"account_id":                   kubernetesAwsAuthentication.AccountID,
		"assumed_role_arn":             kubernetesAwsAuthentication.AssumedRoleARN,
		"assumed_role_session":         kubernetesAwsAuthentication.AssumedRoleSession,
		"assume_role":                  kubernetesAwsAuthentication.AssumeRole,
		"assume_role_external_id":      kubernetesAwsAuthentication.AssumeRoleExternalID,
		"assume_role_session_duration": kubernetesAwsAuthentication.AssumeRoleSessionDuration,
		"cluster_name":                 kubernetesAwsAuthentication.ClusterName,
		"use_instance_role":            kubernetesAwsAuthentication.UseInstanceRole,
	}}
}

func getKubernetesAwsAuthenticationSchema() map[string]*schema.Schema {
	return map[string]*schema.Schema{
		"account_id": {
			Required: true,
			Type:     schema.TypeString,
		},
		"assumed_role_arn": {
			Optional: true,
			Type:     schema.TypeString,
		},
		"assumed_role_session": {
			Optional: true,
			Type:     schema.TypeString,
		},
		"assume_role": {
			Optional: true,
			Type:     schema.TypeBool,
		},
		"assume_role_external_id": {
			Optional: true,
			Type:     schema.TypeString,
		},
		"assume_role_session_duration": {
			Optional: true,
			Type:     schema.TypeInt,
		},
		"cluster_name": {
			Required: true,
			Type:     schema.TypeString,
		},
		"use_instance_role": {
			Optional: true,
			Type:     schema.TypeBool,
		},
	}
}
