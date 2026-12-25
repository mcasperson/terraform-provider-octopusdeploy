package octopusdeploy

import (
	"context"
	"errors"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/machines"
	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/stretchr/testify/require"
)

func TestEqualMembersIgnoresWhatOctopusRewrites(t *testing.T) {
	require.True(t, equalMembers([]string{"Web", "db"}, []string{" DB", "web", "web"}))
	require.False(t, equalMembers([]string{"web"}, []string{"web", "db"}))
	require.False(t, equalMembers(nil, []string{"web"}))
	require.True(t, equalMembers(nil, []string{}))
}

func TestKeepUnnamedTargetValues(t *testing.T) {
	config := func(values map[string]cty.Value) cty.Value {
		attributes := map[string]cty.Value{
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
	current := machines.NewDeploymentTarget("t", nil, []string{"Environments-1"}, []string{"web"})
	current.IsDisabled = true
	current.MachinePolicyID = "MachinePolicies-2"
	current.TenantIDs = []string{"Tenants-1"}
	current.TenantTags = []string{"a/b"}
	current.TenantedDeploymentMode = core.TenantedDeploymentModeTenanted

	target := machines.NewDeploymentTarget("t", nil, nil, nil)
	keepUnnamedTargetValues(config(nil), target, current)
	require.True(t, target.IsDisabled)
	require.Equal(t, "MachinePolicies-2", target.MachinePolicyID)
	require.Equal(t, current.TenantIDs, target.TenantIDs)
	require.Equal(t, current.TenantTags, target.TenantTags)
	require.Equal(t, core.TenantedDeploymentModeTenanted, target.TenantedDeploymentMode)

	named := machines.NewDeploymentTarget("t", nil, nil, nil)
	keepUnnamedTargetValues(config(map[string]cty.Value{
		"is_disabled":                       cty.False,
		"tenanted_deployment_participation": cty.StringVal("Untenanted"),
	}), named, current)
	require.False(t, named.IsDisabled)
	require.Empty(t, named.TenantIDs)
	require.Empty(t, named.TenantTags)
}

func TestTargetTenantedMode(t *testing.T) {
	require.Equal(t, core.TenantedDeploymentModeTenanted, targetTenantedMode(core.TenantedDeploymentModeUntenanted, true))
	require.Equal(t, core.TenantedDeploymentModeUntenanted, targetTenantedMode(core.TenantedDeploymentModeTenanted, false))
	require.Equal(t, core.TenantedDeploymentModeTenantedOrUntenanted, targetTenantedMode(core.TenantedDeploymentModeTenantedOrUntenanted, false))
	require.Error(t, checkTenantedMode("Untenanted", true, true))
	require.Error(t, checkTenantedMode("Tenanted", false, true))
	require.NoError(t, checkTenantedMode("Tenanted", false, false))
}

func TestWriteDeploymentTargetRepeatsAWriteThatMissesANewRole(t *testing.T) {
	target := machines.NewDeploymentTarget("t", nil, nil, nil)
	attempts := 0
	write := func(message string) func(*machines.DeploymentTarget) (*machines.DeploymentTarget, error) {
		attempts = 0
		return func(target *machines.DeploymentTarget) (*machines.DeploymentTarget, error) {
			if attempts++; attempts == 1 {
				return nil, errors.New(message)
			}
			return target, nil
		}
	}

	written, err := writeDeploymentTarget(context.Background(), target, write("Unable to find matching tag from canonical tag name or id `TagSets-3550/Tags-980`"))
	require.NoError(t, err)
	require.Same(t, target, written)
	require.Equal(t, 2, attempts)

	// A tag that the configuration names stays an error.
	_, err = writeDeploymentTarget(context.Background(), target, write("Unable to find matching tag from canonical tag name or id `Region/APAC`"))
	require.Error(t, err)
	require.Equal(t, 1, attempts)
}

func TestAwsEcsClusterDeploymentTargetValidators(t *testing.T) {
	severity := func(diagnostics diag.Diagnostics) string {
		if len(diagnostics) == 0 {
			return ""
		}
		return map[diag.Severity]string{diag.Error: "error", diag.Warning: "warning"}[diagnostics[0].Severity]
	}
	for seconds, expected := range map[int]string{0: "", 900: "", 43200: "", 899: "warning", -1: "warning", 43201: "warning", 3000000000: "error"} {
		require.Equal(t, expected, severity(validateAwsSessionDuration(seconds, nil)), seconds)
	}
	require.Equal(t, "error", severity(validateTargetRole("a|b", nil)))
	require.Equal(t, "error", severity(validateTargetRole(" ", nil)))
	require.Equal(t, "error", severity(validateDeploymentTargetName(" All ", nil)))
	require.Equal(t, "warning", severity(warnAboutSurroundingWhiteSpace("arn:x\n", nil)))

	endpoint := machines.NewAwsEcsClusterEndpoint("c", "us-east-1")
	require.Empty(t, warnAboutUnusedAwsCredentials(endpoint))
	endpoint.UseInstanceRole, endpoint.AccountID, endpoint.AssumedRoleARN = true, "Accounts-1", "arn:x"
	require.Len(t, warnAboutUnusedAwsCredentials(endpoint), 2)
}
