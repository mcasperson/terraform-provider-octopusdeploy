package octopusdeploy_framework

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

// Adversarial tests for octopusdeploy_ssh_connection_deployment_target, measured
// against the local server (2027.0.13664, unlicensed) and in the decompiled
// SshEndpointMapper / SshEndpointValidator:
//
//   - Octopus trims host, fingerprint and dot_net_core_platform before storing
//     them, caps the fingerprint at 50 characters, and refuses a host with a
//     port or protocol prefix, an unknown account or proxy (404), and a
//     fingerprint it considers empty. Padded or over-long values therefore
//     applied and then diverged, or failed only during the apply; they are
//     refused while planning now. A host with a path passes the server's
//     checks and is stored verbatim, so the host validator stays strict.
//   - The resource did not use the shared deployment-target guards: an update
//     replaced the whole target from the plan, dropping is_disabled,
//     machine_policy_id, tenants and tenant_tags that the configuration does
//     not name, and the lists were written back in Octopus's order. It now
//     reads the target first, keeps unnamed values, and keeps the order of
//     lists Octopus holds with the same members.
//   - The unlicensed local server refuses to create any target ("exceed the
//     limits of your current license"), so only the plan-time refusals run
//     here; the apply behaviour is the same guarded code the other
//     deployment-target resources use.
func TestAccSSHConnectionDeploymentTargetAdversarialRefusals(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(16, acctest.CharSetAlpha)
	target := func(attributes string) string {
		return fmt.Sprintf(`
resource "octopusdeploy_environment" "test" {
  name = %q
}
resource "octopusdeploy_ssh_connection_deployment_target" "test" {
  name         = %q
  environments = [octopusdeploy_environment.test.id]
  roles        = ["ssh"]
  host         = "probe.example.com"
  port         = 22
  fingerprint  = "00:11:22:33"
  account_id   = "Accounts-1"
  %s
}
`, name, name, attributes)
	}
	base := target("")
	cases := map[string]struct{ config, want string }{
		"padded fingerprint": {strings.Replace(base, `"00:11:22:33"`, `" 00:11:22:33 "`, 1), "fingerprint must not have leading or trailing white space"},
		"blank fingerprint":  {strings.Replace(base, `"00:11:22:33"`, `"   "`, 1), "fingerprint must not be blank"},
		"long fingerprint":   {strings.Replace(base, `"00:11:22:33"`, fmt.Sprintf("%q", strings.Repeat("a", 51)), 1), "fingerprint must be at most 50 characters"},
		"padded platform":    {target(`dot_net_core_platform = " linux-x64 "`), "must not have leading or trailing white space"},
		"blank platform":     {target(`dot_net_core_platform = "  "`), "must not be blank"},
		"blank account":      {strings.Replace(base, `"Accounts-1"`, `""`, 1), "must not be blank"},
		"padded account":     {strings.Replace(base, `"Accounts-1"`, `" Accounts-1 "`, 1), "must not have leading or trailing white space"},
		"padded proxy":       {target(`proxy_id = " Proxies-1 "`), "must not have leading or trailing white space"},
		"host with port":     {strings.Replace(base, `"probe.example.com"`, `"probe.example.com:22"`, 1), "not a valid host"},
		"host with path":     {strings.Replace(base, `"probe.example.com"`, `"probe.example.com/path"`, 1), "not a valid host"},
		"padded host":        {strings.Replace(base, `"probe.example.com"`, `" probe.example.com "`, 1), "must not have leading or trailing whitespace"},
		"blank role":         {strings.Replace(base, `["ssh"]`, `["ssh", ""]`, 1), "must not be blank"},
		"pipe role":          {strings.Replace(base, `["ssh"]`, `["a|b"]`, 1), "pipe"},
		"reserved name":      {strings.Replace(base, fmt.Sprintf(`name         = %q`, name), `name         = "all"`, 1), `must not be named "all"`},
		"Untenanted with tenants": {target(`tenanted_deployment_participation = "Untenanted"
  tenants = ["Tenants-1"]`), "Untenanted"},
		"Tenanted without tenants": {target(`tenanted_deployment_participation = "Tenanted"`), "Tenanted"},
	}
	for testName, test := range cases {
		t.Run(testName, func(t *testing.T) {
			resource.Test(t, resource.TestCase{
				PreCheck:                 func() { TestAccPreCheck(t) },
				ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
				Steps: []resource.TestStep{{
					Config:      test.config,
					PlanOnly:    true,
					ExpectError: regexp.MustCompile(test.want),
				}},
			})
		})
	}
}
