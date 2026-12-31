package octopusdeploy

import (
	"testing"

	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/stretchr/testify/require"
)

func TestPollingTentacleDeploymentTargetURIValidator(t *testing.T) {
	severity := func(diagnostics diag.Diagnostics) string {
		if len(diagnostics) == 0 {
			return ""
		}
		return map[diag.Severity]string{diag.Error: "error", diag.Warning: "warning"}[diagnostics[0].Severity]
	}

	for value, expected := range map[string]string{
		"poll://abcdef0123456789/": "",
		"poll://host:10943/":       "",
		" poll://host/ ":           "",
		"https://host:10933/":      "error",
		"POLL://host/":             "error",
		"pollfoo://host/":          "error",
		"poll:/host":               "error",
		"poll:///x":                "error",
		"poll://host:99999/":       "error",
		"poll://host:port/":        "error",
		"":                         "error",
	} {
		require.Equal(t, expected, severity(validatePollingTentacleURI(value, cty.Path{})), "value %q", value)
	}
}

func TestPollingTentacleDeploymentTargetSchemaGuards(t *testing.T) {
	resourceSchema := getPollingTentacleDeploymentTargetSchemaForResource()
	dataSchema := getPollingTentacleDeploymentTargetSchemaForDataSource()

	// The resource schema carries the guards shared by every deployment target;
	// the data source schema must stay unguarded.
	require.NotNil(t, resourceSchema["tentacle_url"].ValidateDiagFunc)
	require.NotNil(t, resourceSchema["thumbprint"].ValidateDiagFunc)
	require.NotNil(t, resourceSchema["roles"].DiffSuppressFunc)
	require.NotNil(t, resourceSchema["name"].ValidateDiagFunc)
	require.Nil(t, dataSchema["thumbprint"].ValidateDiagFunc)
	require.Nil(t, dataSchema["roles"].DiffSuppressFunc)
	require.NotEmpty(t, resourceSchema["certificate_signature_algorithm"].Deprecated)
	require.Empty(t, dataSchema["certificate_signature_algorithm"].Deprecated)

	// The tentacle_version_details block marks the health-reported attributes ignored.
	versionDetails := resourceSchema["tentacle_version_details"].Elem.(*schema.Resource).Schema
	require.NotEmpty(t, versionDetails["version"].Deprecated)
	require.Empty(t, versionDetails["upgrade_locked"].Deprecated)
}
