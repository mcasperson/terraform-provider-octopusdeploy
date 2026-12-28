package octopusdeploy

import (
	"net/url"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/machines"
	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/stretchr/testify/require"
)

func TestNormalizePollingURI(t *testing.T) {
	for text, expected := range map[string]string{
		"poll://abcdef0123456789/":  "poll://abcdef0123456789/",
		"poll://abcdef0123456789":   "poll://abcdef0123456789/",
		"  POLL://AbCdEf01/  ":      "poll://abcdef01/",
		"poll://host/Path?Query=1":  "poll://host/Path?Query=1",
		"poll://host/#Fragment":     "poll://host/#Fragment",
		"poll://host:8080/?x=1#frm": "poll://host:8080/?x=1#frm",
	} {
		normalized, ok := normalizePollingURI(text)
		require.True(t, ok, text)
		require.Equal(t, expected, normalized, text)
	}
	for _, text := range []string{"", "poll", "poll://", "/relative/path", "not a uri"} {
		_, ok := normalizePollingURI(text)
		require.False(t, ok, text)
	}
}

// Octopus stores the URI with a lower-case scheme and host, a trailing slash and no
// white space around it, so the spellings are answered as the value it wrote. The path,
// query and fragment keep their case, because Octopus stores them as written.
func TestSuppressPollingURIDifference(t *testing.T) {
	for pair, expected := range map[[2]string]bool{
		{"poll://abcdef0123456789/", "poll://abcdef0123456789/"}:     true,
		{"poll://abcdef0123456789/", "poll://ABCDEF0123456789/"}:     true,
		{"poll://abcdef0123456789/", "poll://abcdef0123456789"}:      true,
		{"  poll://abcdef0123456789/  ", "poll://abcdef0123456789/"}: true,
		{"POLL://Host.Example.COM/", "poll://host.example.com/"}:     true,
		{"poll://abcdef0123456789/", "poll://fedcba9876543210/"}:     false,
		{"poll://host/Path", "poll://host/path"}:                     false,
		{"poll://host/?A=1", "poll://host/?a=1"}:                     false,
		{"", "poll://abcdef0123456789/"}:                             false,
		// Text that does not parse as an absolute URL falls back to EqualFold.
		{"POLL", "poll"}:  true,
		{"poll", "POLL"}:  true,
		{"poll", "POLLX"}: false,
	} {
		require.Equal(t, expected, suppressPollingURIDifference("uri", pair[0], pair[1], nil), pair)
	}
}

func TestValidatePollingURI(t *testing.T) {
	severity := func(diagnostics diag.Diagnostics) string {
		if len(diagnostics) == 0 {
			return ""
		}
		return map[diag.Severity]string{diag.Error: "error", diag.Warning: "warning"}[diagnostics[0].Severity]
	}
	require.Equal(t, "", severity(validatePollingURI("poll://abcdef0123456789/", nil)))
	// A padded URI is refused, as it always was: url.Parse rejects the white space and
	// the expand function parses the raw text, so it could never reach Octopus.
	require.Equal(t, "error", severity(validatePollingURI(" poll://abcdef0123456789/", nil)))
	// The server refuses a URI that does not start with "poll", only during the apply.
	require.Equal(t, "error", severity(validatePollingURI("https://example.com", nil)))
	require.Equal(t, "error", severity(validatePollingURI("tentacle://abcdef0123456789/", nil)))
	require.Equal(t, "error", severity(validatePollingURI("poll://[::1", nil)))
	// Octopus stores credentials and an empty host as written: the credentials would
	// end up in the state verbatim, and "poll:///" never equals the configuration
	// again, so both are refused while planning.
	require.Equal(t, "error", severity(validatePollingURI("poll://user:pass@abcdef0123456789/", nil)))
	require.Equal(t, "error", severity(validatePollingURI("poll://user@abcdef0123456789/", nil)))
	require.Equal(t, "error", severity(validatePollingURI("poll://", nil)))
	// A value that is not a string is left to the type system.
	require.Equal(t, "", severity(validatePollingURI(nil, nil)))
	require.Equal(t, "", severity(validatePollingURI(42, nil)))
}

func TestValidateThumbprint(t *testing.T) {
	severity := func(diagnostics diag.Diagnostics) string {
		if len(diagnostics) == 0 {
			return ""
		}
		return map[diag.Severity]string{diag.Error: "error", diag.Warning: "warning"}[diagnostics[0].Severity]
	}
	require.Equal(t, "", severity(validateThumbprint("54BDEFAD72BF0D0CC39905D5EBDBED05735F5939", nil)))
	require.Equal(t, "", severity(validateThumbprint("abcdef0123456789", nil)))
	require.Equal(t, "error", severity(validateThumbprint("", nil)))
	require.Equal(t, "error", severity(validateThumbprint("   ", nil)))
	require.Equal(t, "error", severity(validateThumbprint("zzz", nil)))
	require.Equal(t, "error", severity(validateThumbprint("abc-123", nil)))
	require.Equal(t, "", severity(validateThumbprint(nil, nil)))
}

func TestKeepUnnamedKubernetesAgentValues(t *testing.T) {
	config := func(values map[string]cty.Value) cty.Value {
		attributes := map[string]cty.Value{
			"is_disabled":                       cty.NullVal(cty.Bool),
			"machine_policy_id":                 cty.NullVal(cty.String),
			"tenants":                           cty.NullVal(cty.List(cty.String)),
			"tenant_tags":                       cty.NullVal(cty.List(cty.String)),
			"tenanted_deployment_participation": cty.NullVal(cty.String),
			"upgrade_locked":                    cty.NullVal(cty.Bool),
			"default_namespace":                 cty.NullVal(cty.String),
		}
		for name, value := range values {
			attributes[name] = value
		}
		return cty.ObjectVal(attributes)
	}

	newEndpoint := func() *machines.KubernetesTentacleEndpoint {
		uri, _ := url.Parse("poll://abcdef0123456789/")
		return machines.NewKubernetesTentacleEndpoint(uri, "abc123", false, "Polling", "")
	}
	current := machines.NewDeploymentTarget("t", newEndpoint(), []string{"Environments-1"}, []string{"web"})
	current.IsDisabled = true
	current.Endpoint.(*machines.KubernetesTentacleEndpoint).UpgradeLocked = true
	current.Endpoint.(*machines.KubernetesTentacleEndpoint).DefaultNamespace = "prod"

	// A write that names neither keeps the lock and the namespace Octopus holds, and
	// keeps the rest of the shared values with it.
	target := machines.NewDeploymentTarget("t", newEndpoint(), nil, nil)
	keepUnnamedKubernetesAgentValues(config(nil), target, current)
	require.True(t, target.IsDisabled)
	require.True(t, target.Endpoint.(*machines.KubernetesTentacleEndpoint).UpgradeLocked)
	require.Equal(t, "prod", target.Endpoint.(*machines.KubernetesTentacleEndpoint).DefaultNamespace)

	// A write that names them sends what the configuration holds, not what Octopus holds.
	named := machines.NewDeploymentTarget("t", newEndpoint(), nil, nil)
	named.Endpoint.(*machines.KubernetesTentacleEndpoint).DefaultNamespace = "staging"
	keepUnnamedKubernetesAgentValues(config(map[string]cty.Value{
		"upgrade_locked":    cty.False,
		"default_namespace": cty.StringVal(""),
	}), named, current)
	require.False(t, named.Endpoint.(*machines.KubernetesTentacleEndpoint).UpgradeLocked)
	require.Equal(t, "staging", named.Endpoint.(*machines.KubernetesTentacleEndpoint).DefaultNamespace)

	// An endpoint of another shape does not panic; the shared values are still kept.
	other := machines.NewDeploymentTarget("t", machines.NewKubernetesEndpoint(uriMust("https://example.com")), nil, nil)
	other.IsDisabled = true
	target = machines.NewDeploymentTarget("t", newEndpoint(), nil, nil)
	keepUnnamedKubernetesAgentValues(config(nil), target, other)
	require.True(t, target.IsDisabled)
	require.False(t, target.Endpoint.(*machines.KubernetesTentacleEndpoint).UpgradeLocked)
}

func uriMust(text string) *url.URL {
	parsed, err := url.Parse(text)
	if err != nil {
		panic(err)
	}
	return parsed
}

// The guards of the family are wired to the resource schema, and the data source, which
// has no configuration to diff against, keeps the plain schema.
func TestKubernetesAgentDeploymentTargetSchemaWiring(t *testing.T) {
	resource := getKubernetesAgentDeploymentTargetSchemaForResource()

	require.NotNil(t, resource["uri"].DiffSuppressFunc)
	require.True(t, resource["uri"].DiffSuppressOnRefresh)
	require.NotNil(t, resource["uri"].ValidateDiagFunc)
	require.NotNil(t, resource["thumbprint"].ValidateDiagFunc)
	for _, name := range deploymentTargetLists {
		require.NotNil(t, resource[name].DiffSuppressFunc, name)
	}
	require.NotNil(t, resource["name"].DiffSuppressFunc)
	require.NotNil(t, resource["name"].ValidateDiagFunc)
	require.NotNil(t, resource["roles"].Elem.(*schema.Schema).ValidateDiagFunc)
	// This schema does not carry the ignored endpoint block, and the guard tolerates it.
	require.NotContains(t, resource, "endpoint")

	dataSource := getKubernetesAgentDeploymentTargetSchemaForDataSource()
	require.Nil(t, dataSource["uri"].DiffSuppressFunc)
	require.False(t, dataSource["uri"].DiffSuppressOnRefresh)
}

func TestCheckConfiguredTenantedMode(t *testing.T) {
	config := func(mode cty.Value) cty.Value {
		return cty.ObjectVal(map[string]cty.Value{"tenanted_deployment_participation": mode})
	}

	// Octopus changes Untenanted to a tenanted mode when there are tenants, so a named
	// mode is checked against what the configuration names. The target carries the mode
	// the configuration names, as the expand function writes it.
	target := machines.NewDeploymentTarget("t", nil, []string{"Environments-1"}, []string{"web"})
	target.TenantIDs = []string{"Tenants-1"}
	target.TenantedDeploymentMode = core.TenantedDeploymentModeUntenanted
	require.Error(t, checkConfiguredTenantedMode(config(cty.StringVal("Untenanted")), target))
	target.TenantedDeploymentMode = core.TenantedDeploymentModeTenanted
	require.NoError(t, checkConfiguredTenantedMode(config(cty.StringVal("Tenanted")), target))
	require.NoError(t, checkConfiguredTenantedMode(config(cty.NullVal(cty.String)), target))

	// Tenanted without any member is refused by Octopus during the apply. The target
	// carries the mode the configuration names, as the expand function writes it.
	empty := machines.NewDeploymentTarget("t", nil, []string{"Environments-1"}, []string{"web"})
	empty.TenantedDeploymentMode = core.TenantedDeploymentModeTenanted
	require.Error(t, checkConfiguredTenantedMode(config(cty.StringVal("Tenanted")), empty))
}
