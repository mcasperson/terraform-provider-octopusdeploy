package octopusdeploy

import (
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/machines"
	"github.com/hashicorp/go-cty/cty"
	"github.com/stretchr/testify/require"
)

func TestValidateOfflinePackageDropDestinationType(t *testing.T) {
	for _, valid := range []string{"Artifact", "FileSystem"} {
		require.Empty(t, validateOfflinePackageDropDestinationType(valid, cty.Path{}), "%q", valid)
	}
	// Octopus reads these ignoring case, but answers the canonical spelling, so they
	// would show a difference on every plan.
	for _, invalid := range []string{"", "filesystem", "artifact", "FileSystem ", " FILESYSTEM"} {
		require.True(t, validateOfflinePackageDropDestinationType(invalid, cty.Path{}).HasError(), "%q", invalid)
	}
}

func configWithNamedAttributes(values map[string]cty.Value) cty.Value {
	attributes := map[string]cty.Value{
		"destination":                       cty.NullVal(cty.List(cty.Object(map[string]cty.Type{"destination_type": cty.String, "drop_folder_path": cty.String}))),
		"is_disabled":                       cty.NullVal(cty.Bool),
		"machine_policy_id":                 cty.NullVal(cty.String),
		"tenants":                           cty.NullVal(cty.List(cty.String)),
		"tenant_tags":                       cty.NullVal(cty.List(cty.String)),
		"tenanted_deployment_participation": cty.NullVal(cty.String),
	}
	for name, value := range values {
		attributes[name] = value
	}
	return cty.ObjectVal(attributes)
}

func TestKeepUnnamedOfflinePackageDropValues(t *testing.T) {
	currentEndpoint := machines.NewOfflinePackageDropEndpoint()
	currentEndpoint.Destination = &machines.OfflinePackageDropDestination{DestinationType: "FileSystem", DropFolderPath: "/tmp/packages"}
	currentEndpoint.SensitiveVariablesEncryptionPassword = core.NewSensitiveValue("Password01!")
	current := machines.NewDeploymentTarget("t", currentEndpoint, []string{"Environments-1"}, []string{"web"})
	current.IsDisabled = true
	current.MachinePolicyID = "MachinePolicies-2"

	target := machines.NewDeploymentTarget("t", machines.NewOfflinePackageDropEndpoint(), nil, nil)
	require.NoError(t, keepUnnamedOfflinePackageDropValues(configWithNamedAttributes(nil), "", target, current))

	// A destination and a password the configuration leaves out stay as Octopus holds
	// them, and so do the values the family guards replace.
	require.Equal(t, "FileSystem", target.Endpoint.(*machines.OfflinePackageDropEndpoint).Destination.DestinationType)
	require.Equal(t, "/tmp/packages", target.Endpoint.(*machines.OfflinePackageDropEndpoint).Destination.DropFolderPath)
	require.True(t, target.Endpoint.(*machines.OfflinePackageDropEndpoint).SensitiveVariablesEncryptionPassword.HasValue)
	require.Nil(t, target.Endpoint.(*machines.OfflinePackageDropEndpoint).SensitiveVariablesEncryptionPassword.NewValue)
	require.True(t, target.IsDisabled)
	require.Equal(t, "MachinePolicies-2", target.MachinePolicyID)

	// A named destination is sent as configured, and a password the expand already set
	// from the configuration replaces the stored one.
	named := machines.NewDeploymentTarget("t", machines.NewOfflinePackageDropEndpoint(), nil, nil)
	namedEndpoint := named.Endpoint.(*machines.OfflinePackageDropEndpoint)
	namedEndpoint.SensitiveVariablesEncryptionPassword = core.NewSensitiveValue("NewPassword01!")
	require.NoError(t, keepUnnamedOfflinePackageDropValues(configWithNamedAttributes(map[string]cty.Value{
		"destination": cty.ListVal([]cty.Value{cty.ObjectVal(map[string]cty.Value{
			"destination_type": cty.StringVal("Artifact"),
			"drop_folder_path": cty.NullVal(cty.String),
		})}),
	}), "NewPassword01!", named, current))
	require.Equal(t, "Artifact", namedEndpoint.Destination.DestinationType)
	require.Equal(t, "NewPassword01!", *namedEndpoint.SensitiveVariablesEncryptionPassword.NewValue)

	// A blank password is refused by Octopus as a replacement, so it keeps the stored
	// one as well.
	blank := machines.NewDeploymentTarget("t", machines.NewOfflinePackageDropEndpoint(), nil, nil)
	require.NoError(t, keepUnnamedOfflinePackageDropValues(configWithNamedAttributes(nil), "   ", blank, current))
	require.True(t, blank.Endpoint.(*machines.OfflinePackageDropEndpoint).SensitiveVariablesEncryptionPassword.HasValue)
	require.Nil(t, blank.Endpoint.(*machines.OfflinePackageDropEndpoint).SensitiveVariablesEncryptionPassword.NewValue)
}

// The guards are for configurations. The data source shares the schema.
func TestOfflinePackageDropDataSourceSchemaHasNoGuards(t *testing.T) {
	attributes := getOfflinePackageDropDeploymentTargetSchema()
	for _, name := range []string{"applications_directory", "working_directory", "environments", "roles", "space_id"} {
		require.Nil(t, attributes[name].ValidateDiagFunc, name)
		require.Nil(t, attributes[name].DiffSuppressFunc, name)
	}
	require.NoError(t, resourceOfflinePackageDropDeploymentTarget().InternalValidate(nil, true))
	require.NoError(t, dataSourceOfflinePackageDropDeploymentTargets().InternalValidate(nil, false))
}
