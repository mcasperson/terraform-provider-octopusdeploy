package octopusdeploy

import (
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/machines"
	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/stretchr/testify/require"
)

func severityOf(diagnostics diag.Diagnostics) string {
	if len(diagnostics) == 0 {
		return ""
	}
	return map[diag.Severity]string{diag.Error: "error", diag.Warning: "warning"}[diagnostics[0].Severity]
}

// Octopus requires an absolute URI for the cluster URL and stores it trimmed, and it
// answers it back verbatim, so a URL that carries credentials would put the secret into
// the state for no reason: the cluster is reached with the account or certificate of the
// endpoint.
func TestValidateClusterURL(t *testing.T) {
	for _, valid := range []string{
		"https://example.com",
		"https://cluster.example.com:6443",
		"http://localhost:8080",
		"  https://example.com  ",
		"https://[::1]:6443",
	} {
		require.Equal(t, "", severityOf(validateClusterURL(valid, cty.Path{})), "%q", valid)
	}
	for _, invalid := range []string{
		"",
		"   ",
		"not a uri",
		"example.com",
		"/relative/path",
		"https://user:pass@example.com",
		"https://user@example.com",
		"https://[::1",
	} {
		require.Equal(t, "error", severityOf(validateClusterURL(invalid, cty.Path{})), "%q", invalid)
	}
	// A value that is not a string is left to the type system.
	require.Equal(t, "", severityOf(validateClusterURL(nil, cty.Path{})))
	require.Equal(t, "", severityOf(validateClusterURL(42, cty.Path{})))
}

func TestNormalizeClusterURL(t *testing.T) {
	for text, expected := range map[string]string{
		"https://example.com":          "https://example.com",
		"  https://example.com  ":      "https://example.com",
		"https://example.com:6443":     "https://example.com:6443",
		"https://[::1]:6443":           "https://[::1]:6443",
		"https://example.com/path?q=1": "https://example.com/path?q=1",
		// Text without a scheme parses and is re-serialised by url.URL.String().
		"  not a uri  ": "not%20a%20uri",
		// Text that does not parse falls back to the trimmed text.
		"  https://[::1  ": "https://[::1",
	} {
		require.Equal(t, expected, normalizeClusterURL(text), text)
	}
}

// Octopus stores the cluster URL trimmed, so the spellings the terminal writes and the
// ones Octopus answers are the same value.
func TestSuppressClusterURLDifference(t *testing.T) {
	for pair, expected := range map[[2]string]bool{
		{"https://example.com", "https://example.com"}:           true,
		{"  https://example.com  ", "https://example.com"}:       true,
		{"https://example.com:6443", "https://example.com:6443"}: true,
		{"https://example.com", "https://other.example.com"}:     false,
		{"https://example.com", "http://example.com"}:            false,
	} {
		require.Equal(t, expected, suppressClusterURLDifference("cluster_url", pair[0], pair[1], nil), pair)
	}
}

// Octopus matches the namespace against a lowercase RFC 1123 label and stores it trimmed.
func TestValidateKubernetesNamespace(t *testing.T) {
	for _, valid := range []string{"", "production", "prod-1", "a", "a1", "1a", "  production  "} {
		require.Equal(t, "", severityOf(validateKubernetesNamespace(valid, cty.Path{})), "%q", valid)
	}
	for _, invalid := range []string{"Production", "-prod", "prod-", "pro_d", "prod duct", "prod..", "PROD-1"} {
		require.Equal(t, "error", severityOf(validateKubernetesNamespace(invalid, cty.Path{})), "%q", invalid)
	}
	require.Equal(t, "", severityOf(validateKubernetesNamespace(nil, cty.Path{})))
}

func TestSuppressKubernetesNamespaceDifference(t *testing.T) {
	require.True(t, suppressKubernetesNamespaceDifference("namespace", "production", "production", nil))
	require.True(t, suppressKubernetesNamespaceDifference("namespace", "  production  ", "production", nil))
	require.False(t, suppressKubernetesNamespaceDifference("namespace", "production", "staging", nil))
}

func TestWarnAboutRemovedKubernetesWorkerPool(t *testing.T) {
	target := func(workerPoolID string) *machines.DeploymentTarget {
		endpoint := machines.NewKubernetesEndpoint(uriMust("https://example.com"))
		endpoint.DefaultWorkerPoolID = workerPoolID
		return machines.NewDeploymentTarget("test", endpoint, nil, nil)
	}
	require.Len(t, warnAboutRemovedKubernetesWorkerPool(target(""), target("WorkerPools-2")), 1)
	require.Empty(t, warnAboutRemovedKubernetesWorkerPool(target("WorkerPools-3"), target("WorkerPools-2")))
	require.Empty(t, warnAboutRemovedKubernetesWorkerPool(target(""), target("")))
	require.Empty(t, warnAboutRemovedKubernetesWorkerPool(target(""), target(" ")), "a blank pool is no pool")
	// An endpoint of another shape does not panic.
	other := machines.NewDeploymentTarget("test", machines.NewCloudRegionEndpoint(), nil, nil)
	require.Empty(t, warnAboutRemovedKubernetesWorkerPool(other, target("WorkerPools-2")))
}

// The guards of the family are wired to the resource schema, and the data source, which
// has no configuration to diff against, keeps the plain schema.
func TestKubernetesClusterDeploymentTargetSchemaWiring(t *testing.T) {
	resource := getKubernetesClusterDeploymentTargetSchemaForResource()

	require.NotNil(t, resource["cluster_url"].ValidateDiagFunc)
	require.NotNil(t, resource["cluster_url"].DiffSuppressFunc)
	require.NotNil(t, resource["namespace"].ValidateDiagFunc)
	require.NotNil(t, resource["namespace"].DiffSuppressFunc)
	require.NotNil(t, resource["default_worker_pool_id"].ValidateDiagFunc)
	require.NotNil(t, resource["default_worker_pool_id"].DiffSuppressFunc)
	require.NotNil(t, resource["cluster_certificate"].DiffSuppressFunc)
	require.NotNil(t, resource["cluster_certificate_path"].DiffSuppressFunc)
	for _, name := range deploymentTargetLists {
		require.NotNil(t, resource[name].DiffSuppressFunc, name)
	}
	require.NotNil(t, resource["name"].DiffSuppressFunc)
	require.NotNil(t, resource["name"].ValidateDiagFunc)
	require.NotNil(t, resource["roles"].Elem.(*schema.Schema).ValidateDiagFunc)
	require.NotEmpty(t, resource["running_in_container"].Deprecated)
	require.NotNil(t, resource["running_in_container"].DiffSuppressFunc)
	// The ignored endpoint block is deprecated by the shared guard.
	require.NotEmpty(t, resource["endpoint"].Deprecated)

	dataSource := getKubernetesClusterDeploymentTargetSchema()
	require.Nil(t, dataSource["cluster_url"].ValidateDiagFunc)
	require.Nil(t, dataSource["cluster_url"].DiffSuppressFunc)
	require.Nil(t, dataSource["namespace"].ValidateDiagFunc)
	require.Nil(t, dataSource["namespace"].DiffSuppressFunc)
	require.Nil(t, dataSource["default_worker_pool_id"].ValidateDiagFunc)
	for _, name := range deploymentTargetLists {
		require.Nil(t, dataSource[name].DiffSuppressFunc, name)
	}

	require.NoError(t, resourceKubernetesClusterDeploymentTarget().InternalValidate(nil, true))
	require.NoError(t, dataSourceKubernetesClusterDeploymentTargets().InternalValidate(nil, false))
}
