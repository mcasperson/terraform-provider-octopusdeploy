package octopusdeploy

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	"github.com/stretchr/testify/require"
)

// The values are text, because they do not fit in the int of a 32-bit platform.
func TestMachinePolicyTimeoutLimits(t *testing.T) {
	policy := resourceMachinePolicy()
	refused := func(name string, value string) bool {
		config := terraform.NewResourceConfigRaw(map[string]interface{}{"name": "policy", name: value})
		return policy.Validate(config).HasError()
	}

	for _, name := range []string{"connection_connect_timeout", "connection_retry_time_limit", "polling_request_queue_timeout"} {
		require.True(t, refused(name, "9999999999"), name)
		require.False(t, refused(name, "10000000000"), name)
		require.False(t, refused(name, "1800000000000"), name)
		require.Equal(t, name != "connection_connect_timeout", refused(name, "1800000000001"), name)
	}
}
