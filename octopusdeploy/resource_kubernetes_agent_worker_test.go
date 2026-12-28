package octopusdeploy

import (
	"net/url"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/machines"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/stretchr/testify/require"
)

func TestValidateKubernetesAgentWorkerName(t *testing.T) {
	severity := func(diagnostics diag.Diagnostics) string {
		if len(diagnostics) == 0 {
			return ""
		}
		return map[diag.Severity]string{diag.Error: "error", diag.Warning: "warning"}[diagnostics[0].Severity]
	}

	require.Equal(t, "", severity(validateKubernetesAgentWorkerName("my-worker", nil)))
	// Octopus trims the name as it stores it, so padding is not refused here; the
	// diff suppressor answers it as the trimmed value.
	require.Equal(t, "", severity(validateKubernetesAgentWorkerName("  my-worker  ", nil)))

	// WorkerValidator refuses these during the apply, so refuse them while planning.
	require.Equal(t, "error", severity(validateKubernetesAgentWorkerName("", nil)))
	require.Equal(t, "error", severity(validateKubernetesAgentWorkerName("   ", nil)))
	require.Equal(t, "error", severity(validateKubernetesAgentWorkerName("all", nil)))
	require.Equal(t, "error", severity(validateKubernetesAgentWorkerName("ALL", nil)))
	require.Equal(t, "error", severity(validateKubernetesAgentWorkerName(" all ", nil)))
	require.Equal(t, "error", severity(validateKubernetesAgentWorkerName(string(make([]byte, 201)), nil)))
	require.Equal(t, "", severity(validateKubernetesAgentWorkerName(string(make([]byte, 200)), nil)))

	// A value that is not a string is left to the type system.
	require.Equal(t, "", severity(validateKubernetesAgentWorkerName(nil, nil)))
	require.Equal(t, "", severity(validateKubernetesAgentWorkerName(42, nil)))
}

// The suppressors and the validators are wired to the resource schema only; the data
// source, which has no configuration to diff against, keeps the plain schema.
func TestKubernetesAgentWorkerSchemaWiring(t *testing.T) {
	resource := getKubernetesAgentWorkerSchemaForResource()

	require.NotNil(t, resource["uri"].DiffSuppressFunc)
	require.True(t, resource["uri"].DiffSuppressOnRefresh)
	require.NotNil(t, resource["uri"].ValidateDiagFunc)
	require.NotNil(t, resource["name"].DiffSuppressFunc)
	require.NotNil(t, resource["name"].ValidateDiagFunc)
	require.NotNil(t, resource["thumbprint"].ValidateDiagFunc)
	require.NotNil(t, resource["machine_policy_id"].DiffSuppressFunc)
	require.NotNil(t, resource["space_id"].DiffSuppressFunc)

	require.Equal(t, schema.TypeSet, resource["worker_pool_ids"].Type)
	require.NotNil(t, resource["worker_pool_ids"].Elem.(*schema.Schema).ValidateDiagFunc)

	// The data source schema is the plain one: setDataSchema clears the validators and
	// the suppressors that only make sense against a configuration.
	dataSource := getKubernetesAgentWorkerDataSchema()["kubernetes_agent_workers"].Elem.(*schema.Resource).Schema
	require.Equal(t, schema.TypeList, dataSource["worker_pool_ids"].Type)
	require.Nil(t, dataSource["uri"].DiffSuppressFunc)
	require.Nil(t, dataSource["uri"].ValidateDiagFunc)
	require.Nil(t, dataSource["name"].ValidateDiagFunc)
	require.Nil(t, dataSource["thumbprint"].ValidateDiagFunc)
}

// A worker that has not connected yet holds no agent details, and Octopus drops them
// again later; the state must not keep the old ones, so the flatten always writes the
// five attributes.
func TestFlattenKubernetesAgentWorkerWithoutAgentDetails(t *testing.T) {
	parsed, err := url.Parse("poll://abcdef0123456789/")
	require.NoError(t, err)
	worker := machines.NewWorker("w", machines.NewKubernetesTentacleEndpoint(parsed, "abc123", false, "Polling", ""))

	flattened, err := flattenKubernetesAgentWorker(worker)
	require.NoError(t, err)
	for _, name := range []string{"agent_version", "agent_tentacle_version", "agent_upgrade_status", "agent_helm_release_name", "agent_kubernetes_namespace"} {
		value, ok := flattened[name]
		require.True(t, ok, name)
		require.Equal(t, "", value, name)
	}
}
