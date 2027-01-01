package octopusdeploy_framework

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

// oidcIdentityRefusalConfig builds a valid identity except for the attribute a case targets.
func oidcIdentityRefusalConfig(name, issuer, subject, audience, claimConditions string) string {
	return fmt.Sprintf(`
resource "octopusdeploy_service_account_oidc_identity" "test" {
  name               = %q
  service_account_id = "Users-1"
  issuer             = %q
  subject            = %q
  audience           = %q
  %s
}`, name, issuer, subject, audience, claimConditions)
}

// Every configuration here used to reach Octopus and fail there, or store a value that
// never matches. Each is refused while planning instead.
func TestServiceAccountOIDCIdentityRefusesUnusableValues(t *testing.T) {
	t.Parallel()
	cases := map[string]string{
		"http issuer":           oidcIdentityRefusalConfig("test", "http://issuer.example.com", "repo:org/repo:*", "", ""),
		"issuer with userinfo":  oidcIdentityRefusalConfig("test", "https://user:pass@issuer.example.com", "repo:org/repo:*", "", ""),
		"issuer with query":     oidcIdentityRefusalConfig("test", "https://issuer.example.com?x=1", "repo:org/repo:*", "", ""),
		"issuer port zero":      oidcIdentityRefusalConfig("test", "https://issuer.example.com:0", "repo:org/repo:*", "", ""),
		"wildcard-only subject": oidcIdentityRefusalConfig("test", "https://issuer.example.com", "***", "", ""),
		"blank subject":         oidcIdentityRefusalConfig("test", "https://issuer.example.com", " ", "", ""),
		"padded subject":        oidcIdentityRefusalConfig("test", "https://issuer.example.com", "repo:org/repo:* ", "", ""),
		"blank name":            oidcIdentityRefusalConfig(" ", "https://issuer.example.com", "repo:org/repo:*", "", ""),
		"name too long":         oidcIdentityRefusalConfig(strings.Repeat("x", 201), "https://issuer.example.com", "repo:org/repo:*", "", ""),
		"blank audience":        oidcIdentityRefusalConfig("test", "https://issuer.example.com", "repo:org/repo:*", " ", ""),
		"reserved claim":        oidcIdentityRefusalConfig("test", "https://issuer.example.com", "repo:org/repo:*", "", `claim_conditions = [{ claim = "ISS", values = ["x"] }]`),
		"duplicate claim":       oidcIdentityRefusalConfig("test", "https://issuer.example.com", "repo:org/repo:*", "", `claim_conditions = [{ claim = "ref", values = ["main"] }, { claim = "Ref", values = ["dev"] }]`),
		"duplicate value":       oidcIdentityRefusalConfig("test", "https://issuer.example.com", "repo:org/repo:*", "", `claim_conditions = [{ claim = "ref", values = ["main", "main"] }]`),
		"padded claim value":    oidcIdentityRefusalConfig("test", "https://issuer.example.com", "repo:org/repo:*", "", `claim_conditions = [{ claim = "ref", values = [" main"] }]`),
	}
	for name, config := range cases {
		t.Run(name, func(t *testing.T) {
			resource.UnitTest(t, resource.TestCase{
				ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
				Steps: []resource.TestStep{{
					Config:      config,
					PlanOnly:    true,
					ExpectError: regexp.MustCompile(`(?i)(invalid|duplicate)`),
				}},
			})
		})
	}
}

// Claim conditions are refused with a named reason when the server's feature toggle is
// off, instead of Octopus's apply-time 400.
func TestAccServiceAccountOIDCIdentityClaimConditionsToggleOff(t *testing.T) {
	t.Parallel()
	TestAccPreCheck(t)
	configuration := Config{Client: octoClient}
	configuration.SetFeatureToggles(context.Background())
	if configuration.FeatureToggleEnabled("oidc-claim-conditions") {
		t.Skip("oidc-claim-conditions is enabled on this Octopus Server")
	}
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{{
			Config: `
resource "octopusdeploy_service_account_oidc_identity" "test" {
  name               = "toggle-off"
  service_account_id = "Users-1"
  issuer             = "https://issuer.example.com"
  subject            = "repo:org/repo:*"
  claim_conditions   = [{ claim = "ref", values = ["main"] }]
}`,
			ExpectError: regexp.MustCompile(`oidc-claim-conditions.*feature toggle`),
		}},
	})
}
