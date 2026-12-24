package octopusdeploy

import (
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/machines"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/stretchr/testify/require"
)

func TestSetAttributesReportsEveryFailure(t *testing.T) {
	// The SDK panics instead of returning the error when this is set.
	t.Setenv("TF_ACC", "")
	d := schema.TestResourceDataRaw(t, map[string]*schema.Schema{
		"name":  {Type: schema.TypeString, Optional: true},
		"count": {Type: schema.TypeInt, Optional: true},
	}, nil)

	err := setAttributes(d, map[string]interface{}{"count": "many", "name": "kept", "undeclared": 1})

	require.ErrorContains(t, err, "error setting count")
	require.ErrorContains(t, err, "error setting undeclared")
	require.Equal(t, "kept", d.Get("name"))
}

func TestExpandAzureCloudServiceSendsEveryField(t *testing.T) {
	endpoint := expandAzureCloudService(map[string]interface{}{
		"id":                         "endpoint",
		"account_id":                 "Accounts-1",
		"cloud_service_name":         "service",
		"default_worker_pool_id":     "WorkerPools-1",
		"slot":                       "Staging",
		"storage_account_name":       "storage",
		"swap_if_possible":           true,
		"use_current_instance_count": true,
	})

	want := machines.NewAzureCloudServiceEndpoint()
	want.ID = "endpoint"
	want.AccountID = "Accounts-1"
	want.CloudServiceName = "service"
	want.DefaultWorkerPoolID = "WorkerPools-1"
	want.Slot = "Staging"
	want.StorageAccountName = "storage"
	want.SwapIfPossible = true
	want.UseCurrentInstanceCount = true
	require.Equal(t, want, endpoint)
}

func TestReportedDeploymentTargetValuesAreIgnored(t *testing.T) {
	for resourceName, settable := range map[string]map[string]bool{
		"octopusdeploy_cloud_region_deployment_target":       {},
		"octopusdeploy_listening_tentacle_deployment_target": {"thumbprint": true},
		"octopusdeploy_polling_tentacle_deployment_target":   {"thumbprint": true},
	} {
		attributes := Provider().ResourcesMap[resourceName].Schema
		for _, name := range []string{"health_status", "operating_system", "shell_name", "shell_version", "status", "status_summary", "thumbprint"} {
			attribute, ok := attributes[name]
			require.True(t, ok, "%s.%s", resourceName, name)
			require.Equal(t, settable[name], attribute.Deprecated == "", "%s.%s", resourceName, name)
		}
	}
}
