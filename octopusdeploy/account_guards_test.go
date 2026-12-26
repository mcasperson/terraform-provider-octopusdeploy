package octopusdeploy

import (
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/accounts"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/stretchr/testify/require"
)

func requireSeverity(t *testing.T, expected string, diags diag.Diagnostics, value interface{}) {
	t.Helper()
	got := ""
	switch {
	case diags.HasError():
		got = "error"
	case len(diags) > 0:
		got = "warning"
	}
	require.Equal(t, expected, got, "%q: %v", value, diags)
}

// Octopus drops or changes some of these without an error, so they are refused as well.
func TestValidateCustomClaims(t *testing.T) {
	for _, test := range []struct{ name, value, expected string }{
		{"team", "a", ""},
		{"Sub", "a", ""},
		{"https://octopus.co", "a", ""},
		{"empty", "", ""},
		{"list", `["2024-01-01T00:00:00Z"]`, ""},
		{"day", "2024-01-01", ""},
		{"sub", "a", "error"},
		{"http://OCTOPUS.com/claims/space", "a", "error"},
		{"$type", "a", "error"},
		{"%", "a", "error"},
		{" ", "a", "error"},
		{"date", "2024-01-01T00:00:00Z", "error"},
		{"date", "2024-01-01T00:00:00.5+02:00", "error"},
		{"date", "/Date(0)/", "error"},
	} {
		requireSeverity(t, test.expected, validateCustomClaims(map[string]interface{}{test.name: test.value}, nil), test.name+"="+test.value)
	}

	claims := map[string]interface{}{}
	for _, name := range "abcdefghij" {
		claims[string(name)] = "x"
	}
	requireSeverity(t, "", validateCustomClaims(claims, nil), "ten claims")
	claims["k"] = "x"
	requireSeverity(t, "error", validateCustomClaims(claims, nil), "eleven claims")
}

// These are stored by Octopus, and then the token or the role is not what the configuration says.
func TestAwsOIDCAccountWarnings(t *testing.T) {
	key := warnAboutIgnoredSubjectKey(executionSubjectKeys, "")
	for value, expected := range map[string]string{"space": "", "project-group": "", "Space": "warning", "target": "warning", "": "error"} {
		requireSeverity(t, expected, key(value, nil), value)
	}
	for value, expected := range map[string]string{
		"arn:aws:iam::123456789012:role/path/name":   "",
		"arn:aws-us-gov:iam::123456789012:role/name": "",
		"#{Role}":                          "",
		"arn:aws:iam::123456789012:user/x": "warning",
		"arn:aws:iam::12:role/x":           "warning",
	} {
		requireSeverity(t, expected, warnAboutRoleArn(value, nil), value)
	}
	for value, expected := range map[string]string{"us-east-1": "", "": "", "us east": "warning", "x@127.0.0.1/": "warning"} {
		requireSeverity(t, expected, warnAboutAwsRegion(value, nil), value)
	}

	require.Empty(t, warnAboutEmptySubject(nil, nil))
	require.Empty(t, warnAboutEmptySubject([]string{"tenant", "space"}, []string{"target", "account"}))
	// Without a valid key Octopus uses its defaults, which are never empty.
	require.Empty(t, warnAboutEmptySubject([]string{"Tenant"}, nil))
	require.Len(t, warnAboutEmptySubject([]string{"tenant", "Space"}, []string{"target"}), 2)
}

func TestReadSessionDuration(t *testing.T) {
	duration, diags := readSessionDuration("7200")
	require.Equal(t, 7200, duration)
	require.Empty(t, diags)
	for _, stored := range []string{"1h", "", "1800.0"} {
		duration, diags = readSessionDuration(stored)
		require.Zero(t, duration)
		requireSeverity(t, "warning", diags, stored)
	}
	require.True(t, suppressDefaultSessionDuration("", "3600", "0", nil))
	require.False(t, suppressDefaultSessionDuration("", "43200", "0", nil))
}

func TestKeepUnnamedAccountScope(t *testing.T) {
	config := func(environments cty.Value, mode cty.Value) cty.Value {
		return cty.ObjectVal(map[string]cty.Value{
			"environments":                      environments,
			"tenants":                           cty.NullVal(cty.List(cty.String)),
			"tenant_tags":                       cty.NullVal(cty.List(cty.String)),
			"tenanted_deployment_participation": mode,
		})
	}
	account := func() *accounts.AwsOIDCAccount {
		account, err := accounts.NewAwsOIDCAccount("a", "arn")
		require.NoError(t, err)
		return account
	}
	current := account()
	current.EnvironmentIDs = []string{"Environments-1"}
	current.TenantIDs = []string{"Tenants-1"}
	current.TenantTags = []string{"a/b"}
	current.TenantedDeploymentMode = core.TenantedDeploymentModeTenanted

	kept := account()
	keepUnnamedAccountScope(config(cty.NullVal(cty.List(cty.String)), cty.NullVal(cty.String)), kept, current)
	require.Equal(t, current.EnvironmentIDs, kept.EnvironmentIDs)
	require.Equal(t, current.TenantIDs, kept.TenantIDs)
	require.Equal(t, current.TenantTags, kept.TenantTags)
	require.Equal(t, core.TenantedDeploymentModeTenanted, kept.TenantedDeploymentMode)
	require.Empty(t, warnAboutOpenedAccount(kept, current))

	opened := account()
	keepUnnamedAccountScope(config(cty.ListValEmpty(cty.String), cty.StringVal("Untenanted")), opened, current)
	require.Empty(t, opened.EnvironmentIDs)
	require.Empty(t, opened.TenantIDs)
	require.Empty(t, opened.TenantTags)
	require.Len(t, warnAboutOpenedAccount(opened, current), 1)
}
