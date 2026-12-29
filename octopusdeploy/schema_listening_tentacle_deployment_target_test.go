package octopusdeploy

import (
	"net/url"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/machines"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/stretchr/testify/require"
)

// The data source must accept every target it flattens. Before flattenListeningTentacleDeploymentTarget
// dropped the endpoint key, Set failed on it and the data source returned a null list.
func TestListeningTentacleDeploymentTargetDataSourceAcceptsFlattenedTarget(t *testing.T) {
	uri, err := url.Parse("https://tentacle.example.com:10933/")
	if err != nil {
		t.Fatal(err)
	}

	target := machines.NewDeploymentTarget(
		"Listening Tentacle Unit Test",
		machines.NewListeningTentacleEndpoint(uri, "00112233445566778899AABBCCDDEEFF00112233"),
		[]string{"Environments-1"},
		[]string{"Development Team"},
	)
	target.ID = "Machines-1"

	flattened := flattenListeningTentacleDeploymentTarget(target)
	if _, ok := flattened["endpoint"]; ok {
		t.Fatal("the flattened target must not carry an endpoint key, because the data source schema does not declare one")
	}

	d := schema.TestResourceDataRaw(t, dataSourceListeningTentacleDeploymentTargets().Schema, map[string]interface{}{})
	if err := d.Set("listening_tentacle_deployment_targets", []interface{}{flattened}); err != nil {
		t.Fatalf("setting the flattened target failed: %v", err)
	}

	targets := d.Get("listening_tentacle_deployment_targets").([]interface{})
	if len(targets) != 1 {
		t.Fatalf("expected one target, got %d", len(targets))
	}

	if got := targets[0].(map[string]interface{})["tentacle_url"]; got != uri.String() {
		t.Fatalf("expected tentacle_url %q, got %q", uri.String(), got)
	}
}

func TestListeningTentacleDeploymentTargetValidators(t *testing.T) {
	severity := func(diagnostics diag.Diagnostics) string {
		if len(diagnostics) == 0 {
			return ""
		}
		return map[diag.Severity]string{diag.Error: "error", diag.Warning: "warning"}[diagnostics[0].Severity]
	}

	// Octopus stores any length of hexadecimal thumbprint and trims white space around it.
	for thumbprint, expected := range map[string]string{
		"0123456789ABCDEF0123456789ABCDEF01234567": "",
		"abcdef0123456789":                         "",
		"A":                                        "",
		" 0123456789ABCDEF ":                       "",
		"":                                         "error",
		"   ":                                      "error",
		"NOT-HEX!!":                                "error",
		"ABC DEF":                                  "error",
	} {
		require.Equal(t, expected, severity(validateListeningTentacleThumbprint(thumbprint, nil)), thumbprint)
	}

	// Octopus compares the first characters of the address, so the scheme must start with
	// "https", and it cannot store an address without a host.
	for tentacleURL, expected := range map[string]string{
		"https://tentacle.example.com:10933/":   "",
		"https://tentacle.example.com":          "",
		"https://user:pw@tentacle.example.com/": "",
		"http://tentacle.example.com:10933/":    "error",
		"HTTPS://tentacle.example.com:10933/":   "error",
		"httpsfoo://tentacle.example.com/":      "error",
		"https://":                              "error",
		"not a uri":                             "error",
	} {
		require.Equal(t, expected, severity(validateListeningTentacleURL(tentacleURL, nil)), tentacleURL)
	}
}

// The address Octopus stores is the configured one normalized by .NET: the host is
// lowercased, a port that matches the scheme is removed, a trailing slash is added, and
// white space around the address is dropped. A configuration that differs only in those
// ways must not plan a change forever.
func TestSameListeningTentacleURL(t *testing.T) {
	for _, pair := range [][2]string{
		{"https://host.example.com/", "https://host.example.com"},
		{"https://host.example.com/", "https://HOST.example.com:443"},
		{"https://host.example.com/", "  https://host.example.com/  "},
		{"https://host.example.com:10933/", "https://host.example.com:10933"},
		{"https://user:pw@host.example.com/", "https://user:pw@host.example.com"},
		{"https://host.example.com/?x=1", "https://host.example.com/?x=1"},
		{"https://host.example.com/#f", "https://host.example.com/#f"},
	} {
		require.True(t, sameListeningTentacleURL(pair[0], pair[1]), pair)
		require.True(t, sameListeningTentacleURL(pair[1], pair[0]), pair)
	}

	for _, pair := range [][2]string{
		{"", "https://host.example.com/"},
		{"https://host.example.com/", "https://other.example.com/"},
		{"https://host.example.com/", "https://host.example.com:10933/"},
		{"https://host.example.com/", "https://host.example.com:444/"},
		{"https://host.example.com/", "http://host.example.com/"},
		{"https://host.example.com/path/", "https://host.example.com/path"},
		{"https://host.example.com/a", "https://host.example.com/b"},
		{"https://host.example.com/", "https://user:pw@host.example.com/"},
		{"https://host.example.com/?x=1", "https://host.example.com/?x=2"},
		{"https://host.example.com/#f", "https://host.example.com/#g"},
		{"not a uri", "https://host.example.com/"},
	} {
		require.False(t, sameListeningTentacleURL(pair[0], pair[1]), pair)
		require.False(t, sameListeningTentacleURL(pair[1], pair[0]), pair)
	}
}

// The resource schema carries the guards the data source schema must not, and the
// attributes Octopus reports but never stores are ignored only for the resource.
func TestListeningTentacleDeploymentTargetResourceSchemaGuards(t *testing.T) {
	resourceSchema := getListeningTentacleDeploymentTargetResourceSchema()

	require.NotNil(t, resourceSchema["roles"].DiffSuppressFunc)
	require.NotNil(t, resourceSchema["environments"].DiffSuppressFunc)
	require.NotNil(t, resourceSchema["tenants"].DiffSuppressFunc)
	require.NotNil(t, resourceSchema["tenant_tags"].DiffSuppressFunc)
	require.NotNil(t, resourceSchema["name"].DiffSuppressFunc)
	require.NotNil(t, resourceSchema["space_id"].DiffSuppressFunc)
	require.NotNil(t, resourceSchema["machine_policy_id"].DiffSuppressFunc)
	require.NotNil(t, resourceSchema["tentacle_url"].DiffSuppressFunc)
	require.NotNil(t, resourceSchema["thumbprint"].DiffSuppressFunc)

	dataSchema := getListeningTentacleDeploymentTargetDataSchema()
	nestedDataSchema := dataSchema["listening_tentacle_deployment_targets"].Elem.(*schema.Resource).Schema
	require.Nil(t, nestedDataSchema["roles"].DiffSuppressFunc)
	require.Nil(t, nestedDataSchema["tentacle_url"].DiffSuppressFunc)
	require.Nil(t, nestedDataSchema["thumbprint"].DiffSuppressFunc)

	// Only upgrade_locked is stored; the rest report the health of the tentacle.
	versionDetails := resourceSchema["tentacle_version_details"].Elem.(*schema.Resource).Schema
	for _, name := range []string{"upgrade_required", "upgrade_suggested", "version"} {
		require.NotEmpty(t, versionDetails[name].Deprecated, name)
		require.NotNil(t, versionDetails[name].DiffSuppressFunc, name)
	}
	require.Empty(t, versionDetails["upgrade_locked"].Deprecated)

	// certificate_signature_algorithm is answered from the health of the target and
	// never stored, on the resource and on the data source alike.
	require.NotEmpty(t, resourceSchema["certificate_signature_algorithm"].Deprecated)
	require.Empty(t, nestedDataSchema["certificate_signature_algorithm"].Deprecated)
	dataVersionDetails := nestedDataSchema["tentacle_version_details"].Elem.(*schema.Resource).Schema
	require.Empty(t, dataVersionDetails["upgrade_required"].Deprecated)
}
