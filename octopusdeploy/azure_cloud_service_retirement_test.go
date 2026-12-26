package octopusdeploy

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/stretchr/testify/require"
)

func TestCreatesAzureCloudServices(t *testing.T) {
	for version, creates := range map[string]bool{
		"2023.4.1": true, "2024.4.4850": true, "2024.4.4850-hotfix.1": true, "2024.4.4851": false, "2024.4.10000": false,
		"2025.1": false, "2026.2.4271": false, "2027.1.1061-branch+sha": false, "0.0.0-local": false,
		"": true, "unknown": true, // Octopus answers during the apply
	} {
		require.Equal(t, creates, createsAzureCloudServices(version), version)
	}
}

func TestRefuseCreatingAzureCloudServiceWithoutAConfiguredProvider(t *testing.T) {
	require.NoError(t, refuseCreatingAzureCloudService("", nil))
}

// Octopus turned these targets into cloud regions. A failed read blocked every plan and the destroy.
func TestReadOfAConvertedAzureCloudServiceKeepsTheState(t *testing.T) {
	document := `{"Id":"Machines-1","Name":"n","SpaceId":"Spaces-1","Roles":["web","api"],"Endpoint":{"CommunicationStyle":"None","DefaultWorkerPoolId":null}}`
	octopus := fakeOctopus(t, &document)
	r := resourceAzureCloudServiceDeploymentTarget()
	d := r.TestResourceData()
	d.SetId("Machines-1")
	require.NoError(t, d.Set("cloud_service_name", "service"))
	require.NoError(t, d.Set("slot", "Staging"))
	require.NoError(t, d.Set("roles", []string{"api", "web"}))

	diags := r.ReadContext(context.Background(), d, octopus)

	require.Len(t, diags, 1)
	require.Equal(t, diag.Warning, diags[0].Severity)
	require.Equal(t, "Machines-1", d.Id())
	require.Equal(t, "service", d.Get("cloud_service_name"))
	require.Equal(t, "Staging", d.Get("slot"))
	require.Equal(t, []interface{}{"api", "web"}, d.Get("roles"))

	// An update must not send an endpoint that Octopus does not know.
	diags = r.UpdateContext(context.Background(), d, octopus)
	require.True(t, diags.HasError())
	require.Contains(t, diags[0].Summary, "octopusdeploy_cloud_region_deployment_target")
}
