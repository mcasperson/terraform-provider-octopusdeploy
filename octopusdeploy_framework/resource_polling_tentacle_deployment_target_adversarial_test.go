package octopusdeploy_framework

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

// Adversarial PlanOnly tests for octopusdeploy_polling_tentacle_deployment_target,
// measured against the local server (2027.0.13669) with direct API probes:
//
//   - A polling endpoint whose URI does not start with `poll://` (case-sensitive),
//     has no host, or names a port above 65535 answers a 400/500 at apply; the
//     provider refuses all of these while planning.
//   - A non-hexadecimal thumbprint answers `Thumbprints must only contain letters A to
//     F and numbers.` at apply; the provider refuses it while planning.
//   - Deployment targets named `all`, with blank or pipe-containing roles, or with
//     blank environment/role members are refused while planning instead of storing
//     a value Octopus drops.
//   - `Tenanted` without tenants and `Untenanted` with tenants are rewritten by
//     Octopus, so the plan refuses them.
//
// Create/update/delete acceptance cannot run on this unlicensed instance: the
// license refuses every deployment target (`You cannot create another target`).
func TestAccPollingTentacleDeploymentTargetAdversarialRefusals(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(16, acctest.CharSetAlpha)
	thumbprint := "1234567890ABCDEF1234567890ABCDEF12345678"

	config := func(name, tentacleURL, thumbprint, roles, environments, extra string) string {
		return fmt.Sprintf(`
resource "octopusdeploy_environment" "env" {
  name = "env-adversarial"
}

resource "octopusdeploy_polling_tentacle_deployment_target" "test" {
  name         = %q
  tentacle_url = %q
  thumbprint   = %q
  roles        = [%s]
  environments = [%s]
%s
}`, name, tentacleURL, thumbprint, roles, environments, extra)
	}
	base := func(name, tentacleURL, thumbprint string) string {
		return config(name, tentacleURL, thumbprint, `"role-a"`, `octopusdeploy_environment.env.id`, "")
	}

	for testName, test := range map[string]struct{ config, want string }{
		"reserved name":            {base("all", "poll://abc/", thumbprint), "must not be named"},
		"blank name":               {base("   ", "poll://abc/", thumbprint), "must not be blank"},
		"https uri":                {base(name, "https://host:10933/", thumbprint), "must use the poll scheme"},
		"uppercase POLL":           {base(name, "POLL://host/", thumbprint), "must use the poll scheme"},
		"pollfoo uri":              {base(name, "pollfoo://host/", thumbprint), "must use the poll scheme"},
		"single slash uri":         {base(name, "poll:/host", thumbprint), "must use the poll scheme"},
		"empty host uri":           {base(name, "poll:///", thumbprint), "must name a host"},
		"port too high uri":        {base(name, "poll://host:99999/", thumbprint), "invalid port"},
		"non-hex thumbprint":       {base(name, "poll://abc/", "xyz123"), "must be hexadecimal"},
		"blank role":               {config(name, "poll://abc/", thumbprint, `""`, `octopusdeploy_environment.env.id`, ""), "must not be blank"},
		"pipe in role":             {config(name, "poll://abc/", thumbprint, `"a|b"`, `octopusdeploy_environment.env.id`, ""), "must not contain a pipe"},
		"blank environment":        {config(name, "poll://abc/", thumbprint, `"role-a"`, `""`, ""), "must not be blank"},
		"Tenanted without tenants": {config(name, "poll://abc/", thumbprint, `"role-a"`, `octopusdeploy_environment.env.id`, `  tenanted_deployment_participation = "Tenanted"`), "Tenanted, which Octopus refuses"},
		"Untenanted with tenants":  {config(name, "poll://abc/", thumbprint, `"role-a"`, `octopusdeploy_environment.env.id`, `  tenanted_deployment_participation = "Untenanted"`+"\n  tenants = [\"Tenants-1\"]"), "Untenanted, which Octopus changes"},
	} {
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
