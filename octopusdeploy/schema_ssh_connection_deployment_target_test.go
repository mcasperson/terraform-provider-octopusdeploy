package octopusdeploy

import (
	"strings"
	"testing"

	"github.com/hashicorp/go-cty/cty"
)

func TestSSHConnectionDeploymentTargetSchemaIsGuarded(t *testing.T) {
	attributes := getSSHConnectionDeploymentTargetResourceSchema()
	for _, name := range []string{"environments", "roles", "tenants", "tenant_tags"} {
		if attributes[name].DiffSuppressFunc == nil {
			t.Errorf("%s has no DiffSuppressFunc; Octopus answers these lists in its own order", name)
		}
	}
	if attributes["space_id"].DiffSuppressFunc == nil {
		t.Error("space_id has no DiffSuppressFunc; a case-only change must not replace the target")
	}
	for _, name := range []string{"fingerprint", "account_id", "proxy_id", "dot_net_core_platform"} {
		if attributes[name].ValidateDiagFunc == nil {
			t.Errorf("%s has no ValidateDiagFunc", name)
		}
	}
	// The data-source schema must stay unguarded: guardDeploymentTargetSchema
	// only fits a configuration.
	if getSSHConnectionDeploymentTargetSchema()["roles"].DiffSuppressFunc != nil {
		t.Error("data-source schema must not carry the resource guards")
	}
}

func TestSSHDeploymentTargetFingerprintValidation(t *testing.T) {
	path := cty.GetAttrPath("fingerprint")
	for _, value := range []string{"00:11:22", "SHA256:abc", strings.Repeat("a", 50)} {
		if diags := validateSSHDeploymentTargetFingerprint(value, path); diags.HasError() {
			t.Errorf("%q: unexpected error %v", value, diags)
		}
	}
	for _, value := range []string{"", "   ", " 00:11 ", strings.Repeat("a", 51)} {
		if diags := validateSSHDeploymentTargetFingerprint(value, path); !diags.HasError() {
			t.Errorf("%q: expected an error", value)
		}
	}
}
