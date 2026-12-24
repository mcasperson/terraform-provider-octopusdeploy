package octopusdeploy

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	"github.com/stretchr/testify/require"
)

// endpointDocuments holds an endpoint of every kind, with as few values as possible.
var endpointDocuments = map[string]string{
	"AwsEcsCluster":             `"ClusterName":"c"`,
	"AzureCloudService":         `"CloudServiceName":"c"`,
	"AzureServiceFabricCluster": `"ConnectionEndpoint":"c"`,
	"AzureWebApp":               `"WebAppName":"w"`,
	"Kubernetes":                `"SkipTlsVerification":"False"`,
	"KubernetesTentacle":        `"TentacleEndpointConfiguration":{"CommunicationMode":"Polling","Uri":"poll://a/","Thumbprint":"A"}`,
	"None":                      `"DefaultWorkerPoolId":""`,
	"OfflineDrop":               `"ApplicationsDirectory":"/a"`,
	"Ssh":                       `"Host":"h"`,
	"TentacleActive":            `"Uri":"poll://a/","Thumbprint":"A"`,
	"TentaclePassive":           `"Uri":"https://a/","Thumbprint":"A"`,
	"SomethingNew":              `"Thumbprint":"A"`,
}

// endpointResources maps each deployment target and worker to the kind it manages.
var endpointResources = map[string]string{
	"octopusdeploy_aws_ecs_cluster_deployment_target":              "AwsEcsCluster",
	"octopusdeploy_azure_cloud_service_deployment_target":          "AzureCloudService",
	"octopusdeploy_azure_service_fabric_cluster_deployment_target": "AzureServiceFabricCluster",
	"octopusdeploy_azure_web_app_deployment_target":                "AzureWebApp",
	"octopusdeploy_cloud_region_deployment_target":                 "None",
	"octopusdeploy_kubernetes_agent_deployment_target":             "KubernetesTentacle",
	"octopusdeploy_kubernetes_agent_worker":                        "KubernetesTentacle",
	"octopusdeploy_kubernetes_cluster_deployment_target":           "Kubernetes",
	"octopusdeploy_listening_tentacle_deployment_target":           "TentaclePassive",
	"octopusdeploy_offline_package_drop_deployment_target":         "OfflineDrop",
	"octopusdeploy_polling_tentacle_deployment_target":             "TentacleActive",
	"octopusdeploy_ssh_connection_deployment_target":               "Ssh",
}

// Every kind of target shares one collection, so an import can name any of them. Some
// resources crashed on another kind and others took it over. The documents leave out
// the cluster URL and the authentication, which crashed the provider as well.
func TestReadReportsAnEndpointOfAnotherKind(t *testing.T) {
	var document string
	octopus := fakeOctopus(t, &document)

	covered := 0
	for name, r := range Provider().ResourcesMap {
		managed, hasEndpoint := endpointResources[name]
		if !hasEndpoint {
			// a new resource has to be added to the list
			require.False(t, strings.HasSuffix(name, "_deployment_target") || strings.HasSuffix(name, "_worker"), name)
			continue
		}
		for style, fields := range endpointDocuments {
			covered++
			t.Run(name+"/"+style, func(t *testing.T) {
				document = fmt.Sprintf(`{"Id":"Things-1","Name":"n","SpaceId":"Spaces-1","Endpoint":{"CommunicationStyle":%q,%s}}`, style, fields)
				d := r.TestResourceData()
				d.SetId("things-1")

				diags := r.ReadContext(context.Background(), d, octopus)

				if style == managed {
					require.False(t, diags.HasError(), "%v", diags)
					require.Equal(t, "Things-1", d.Id(), "the ID must be spelled as Octopus answers it")
					return
				}
				require.True(t, diags.HasError())
				require.Contains(t, diags[0].Summary+diags[0].Detail, "Things-1")
				require.NotEmpty(t, d.Id(), "a failed read must not remove the resource from the state")
			})
		}
	}
	require.Equal(t, len(endpointResources)*len(endpointDocuments), covered)
}

func TestFailedUpdateOfATargetKeepsPriorState(t *testing.T) {
	document := `{}`
	octopus := fakeOctopus(t, &document)

	for name := range endpointResources {
		r := Provider().ResourcesMap[name]
		t.Run(name, func(t *testing.T) {
			prior := &terraform.InstanceState{ID: "Things-1", Attributes: map[string]string{"id": "Things-1", "name": "first", "space_id": "Spaces-1"}}
			diff := &terraform.InstanceDiff{Attributes: map[string]*terraform.ResourceAttrDiff{"name": {Old: "first", New: "second"}}}

			state, diags := r.Apply(context.Background(), prior, diff, octopus)

			require.True(t, diags.HasError())
			require.Equal(t, "first", state.Attributes["name"])
		})
	}
}

// SDK v2 passes nil for a block that holds no values, which crashed the expand functions.
func TestExpandTargetsWithEmptyBlocks(t *testing.T) {
	empty := []interface{}{nil}
	for _, block := range []string{"authentication", "pod_authentication", "aws_account_authentication", "azure_service_principal_authentication",
		"certificate_authentication", "gcp_account_authentication", "container"} {
		t.Run(block, func(t *testing.T) {
			d := schema.TestResourceDataRaw(t, getKubernetesClusterDeploymentTargetSchema(), map[string]interface{}{"name": "n", "cluster_url": "https://a", block: empty})
			require.NotNil(t, expandKubernetesClusterDeploymentTarget(d).Endpoint)
		})
	}
	t.Run("destination", func(t *testing.T) {
		d := schema.TestResourceDataRaw(t, getOfflinePackageDropDeploymentTargetSchema(), map[string]interface{}{"name": "n", "destination": empty})
		require.NotNil(t, expandOfflinePackageDropDeploymentTarget(d).Endpoint)
	})
}
