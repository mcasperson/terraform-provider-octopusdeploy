package octopusdeploy_framework

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/machines"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

func TestAccOctopusDeployListeningTentacleDeploymentTargetBasic(t *testing.T) {
	t.Parallel()
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	prefix := "octopusdeploy_listening_tentacle_deployment_target." + localName

	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	tentacleUrl := "https://example-tentacle.local:10933/"
	thumbprint := "1234567890ABCDEF1234567890ABCDEF12345678"

	environmentLocalName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	environmentName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testAccListeningTentacleDeploymentTargetCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Check: resource.ComposeTestCheckFunc(
					testAccListeningTentacleDeploymentTargetExists(prefix),
					resource.TestCheckResourceAttr(prefix, "name", name),
					resource.TestCheckResourceAttr(prefix, "tentacle_url", tentacleUrl),
					resource.TestCheckResourceAttr(prefix, "thumbprint", thumbprint),
					resource.TestCheckResourceAttr(prefix, "environments.#", "1"),
					resource.TestCheckResourceAttr(prefix, "roles.#", "1"),
					resource.TestCheckResourceAttr(prefix, "roles.0", "test-role"),
				),
				Config: testAccListeningTentacleDeploymentTargetBasic(localName, environmentLocalName, environmentName, name, tentacleUrl, thumbprint),
			},
		},
	})
}

func TestAccOctopusDeployListeningTentacleDeploymentTargetUpdate(t *testing.T) {
	t.Parallel()
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	prefix := "octopusdeploy_listening_tentacle_deployment_target." + localName

	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	newName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	tentacleUrl := "https://example-tentacle.local:10933/"
	newTentacleUrl := "https://new-tentacle.local:10933/"
	thumbprint := "1234567890ABCDEF1234567890ABCDEF12345678"
	newThumbprint := "ABCDEF1234567890ABCDEF1234567890ABCDEF12"

	environmentLocalName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	environmentName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testAccListeningTentacleDeploymentTargetCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Check: resource.ComposeTestCheckFunc(
					testAccListeningTentacleDeploymentTargetExists(prefix),
					resource.TestCheckResourceAttr(prefix, "name", name),
					resource.TestCheckResourceAttr(prefix, "tentacle_url", tentacleUrl),
					resource.TestCheckResourceAttr(prefix, "thumbprint", thumbprint),
				),
				Config: testAccListeningTentacleDeploymentTargetBasic(localName, environmentLocalName, environmentName, name, tentacleUrl, thumbprint),
			},
			{
				Check: resource.ComposeTestCheckFunc(
					testAccListeningTentacleDeploymentTargetExists(prefix),
					resource.TestCheckResourceAttr(prefix, "name", newName),
					resource.TestCheckResourceAttr(prefix, "tentacle_url", newTentacleUrl),
					resource.TestCheckResourceAttr(prefix, "thumbprint", newThumbprint),
					resource.TestCheckResourceAttr(prefix, "roles.#", "2"),
					resource.TestCheckResourceAttr(prefix, "is_disabled", "true"),
				),
				Config: testAccListeningTentacleDeploymentTargetUpdate(localName, environmentLocalName, environmentName, newName, newTentacleUrl, newThumbprint),
			},
		},
	})
}

func TestAccOctopusDeployListeningTentacleDeploymentTargetWithTenants(t *testing.T) {
	t.Parallel()
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	prefix := "octopusdeploy_listening_tentacle_deployment_target." + localName

	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	tentacleUrl := "https://example-tentacle.local:10933/"
	thumbprint := "1234567890ABCDEF1234567890ABCDEF12345678"

	environmentLocalName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	environmentName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	tenantLocalName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	tenantName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testAccListeningTentacleDeploymentTargetCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Check: resource.ComposeTestCheckFunc(
					testAccListeningTentacleDeploymentTargetExists(prefix),
					resource.TestCheckResourceAttr(prefix, "name", name),
					resource.TestCheckResourceAttr(prefix, "tenanted_deployment_participation", "TenantedOrUntenanted"),
					resource.TestCheckResourceAttr(prefix, "tenants.#", "1"),
				),
				Config: testAccListeningTentacleDeploymentTargetWithTenants(localName, environmentLocalName, environmentName, tenantLocalName, tenantName, name, tentacleUrl, thumbprint),
			},
		},
	})
}

func TestAccOctopusDeployListeningTentacleDeploymentTargetImport(t *testing.T) {
	t.Parallel()
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	resourceName := "octopusdeploy_listening_tentacle_deployment_target." + localName

	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	tentacleUrl := "https://example-tentacle.local:10933/"
	thumbprint := "1234567890ABCDEF1234567890ABCDEF12345678"

	environmentLocalName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	environmentName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testAccListeningTentacleDeploymentTargetCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccListeningTentacleDeploymentTargetBasic(localName, environmentLocalName, environmentName, name, tentacleUrl, thumbprint),
			},
			{
				ResourceName:      resourceName,
				ImportState:       true,
				ImportStateVerify: true,
				ImportStateVerifyIgnore: []string{
					"has_latest_calamari",
					"health_status",
					"is_in_process",
					"operating_system",
					"shell_name",
					"shell_version",
					"status",
					"status_summary",
					"tentacle_version_details",
					"uri",
					"thumbprint", // Thumbprint may not be returned by API on read
				},
				ImportStateIdFunc: testAccListeningTentacleDeploymentTargetImportStateIdFunc(resourceName),
			},
			{
				// The family imports a target from another space as <space-id>:<machine-id>.
				ResourceName:      resourceName,
				ImportState:       true,
				ImportStateVerify: true,
				ImportStateVerifyIgnore: []string{
					"has_latest_calamari",
					"health_status",
					"is_in_process",
					"operating_system",
					"shell_name",
					"shell_version",
					"status",
					"status_summary",
					"tentacle_version_details",
					"uri",
					"thumbprint",
				},
				ImportStateIdFunc: func(s *terraform.State) (string, error) {
					rs, ok := s.RootModule().Resources[resourceName]
					if !ok {
						return "", fmt.Errorf("Not found: %s", resourceName)
					}
					return "Spaces-1:" + rs.Primary.ID, nil
				},
			},
		},
	})
}

func testAccListeningTentacleDeploymentTargetBasic(localName, environmentLocalName, environmentName, name, tentacleUrl, thumbprint string) string {
	return fmt.Sprintf(`
	resource "octopusdeploy_environment" "%s" {
		name = "%s"
	}

	resource "octopusdeploy_listening_tentacle_deployment_target" "%s" {
		name         = "%s"
		tentacle_url = "%s"
		thumbprint   = "%s"
		environments = [octopusdeploy_environment.%s.id]
		roles        = ["test-role"]
	}`, environmentLocalName, environmentName, localName, name, tentacleUrl, thumbprint, environmentLocalName)
}

func testAccListeningTentacleDeploymentTargetUpdate(localName, environmentLocalName, environmentName, name, tentacleUrl, thumbprint string) string {
	return fmt.Sprintf(`
	resource "octopusdeploy_environment" "%s" {
		name = "%s"
	}

	resource "octopusdeploy_listening_tentacle_deployment_target" "%s" {
		name         = "%s"
		tentacle_url = "%s"
		thumbprint   = "%s"
		environments = [octopusdeploy_environment.%s.id]
		roles        = ["test-role", "web-server"]
		is_disabled  = true
		machine_policy_id = "MachinePolicies-1"
	}`, environmentLocalName, environmentName, localName, name, tentacleUrl, thumbprint, environmentLocalName)
}

func testAccListeningTentacleDeploymentTargetWithTenants(localName, environmentLocalName, environmentName, tenantLocalName, tenantName, name, tentacleUrl, thumbprint string) string {
	return fmt.Sprintf(`
	resource "octopusdeploy_environment" "%s" {
		name = "%s"
	}

	resource "octopusdeploy_tenant" "%s" {
		name = "%s"
	}

	resource "octopusdeploy_listening_tentacle_deployment_target" "%s" {
		name         = "%s"
		tentacle_url = "%s"
		thumbprint   = "%s"
		environments = [octopusdeploy_environment.%s.id]
		roles        = ["test-role"]
		tenanted_deployment_participation = "TenantedOrUntenanted"
		tenants      = [octopusdeploy_tenant.%s.id]
	}`, environmentLocalName, environmentName, tenantLocalName, tenantName, localName, name, tentacleUrl, thumbprint, environmentLocalName, tenantLocalName)
}

func testAccListeningTentacleDeploymentTargetExists(prefix string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		targetID := s.RootModule().Resources[prefix].Primary.ID
		if _, err := machines.GetByID(octoClient, octoClient.GetSpaceID(), targetID); err != nil {
			return err
		}

		return nil
	}
}

func testAccListeningTentacleDeploymentTargetCheckDestroy(s *terraform.State) error {
	for _, rs := range s.RootModule().Resources {
		if rs.Type != "octopusdeploy_listening_tentacle_deployment_target" {
			continue
		}

		if target, err := machines.GetByID(octoClient, octoClient.GetSpaceID(), rs.Primary.ID); err == nil {
			return fmt.Errorf("listening tentacle deployment target (%s) still exists", target.GetID())
		}
	}

	return nil
}

func testAccListeningTentacleDeploymentTargetImportStateIdFunc(resourceName string) resource.ImportStateIdFunc {
	return func(s *terraform.State) (string, error) {
		rs, ok := s.RootModule().Resources[resourceName]
		if !ok {
			return "", fmt.Errorf("Not found: %s", resourceName)
		}

		return rs.Primary.ID, nil
	}
}

// Octopus answers the lists a target carries in an order and a spelling of its own, and
// normalizes the address and the name as it stores them. A configuration that differs
// only in those ways must still plan empty, and the state keeps what was written.
func TestAccOctopusDeployListeningTentacleDeploymentTargetOrderAndSpellingIsNotSignificant(t *testing.T) {
	t.Parallel()
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	prefix := "octopusdeploy_listening_tentacle_deployment_target." + localName

	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	// Roles become tags of a tag set that is shared by the whole space, so the names are
	// unique to this run. Octopus answers them alphabetically, ignoring case.
	roleBase := acctest.RandStringFromCharSet(10, acctest.CharSetAlpha)
	roles := []string{"Zeta-" + roleBase, "alpha-" + roleBase, "Beta-" + roleBase}

	thumbprint := "1234567890ABCDEF1234567890ABCDEF12345678"
	tentacleHost := "Tentacle-" + localName + ".test"

	env1LocalName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	env2LocalName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	tenant1LocalName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	tenant2LocalName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)

	createdURL := "https://" + strings.ToLower(tentacleHost) + ":443"
	updatedURL := "https://other-" + strings.ToLower(localName) + ".test"

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testAccListeningTentacleDeploymentTargetCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccListeningTentacleDeploymentTargetSpelling(localName, env1LocalName, env2LocalName, tenant1LocalName, tenant2LocalName,
					"  "+name+"  ", createdURL, thumbprint, roles, false),
				Check: resource.ComposeTestCheckFunc(
					testAccListeningTentacleDeploymentTargetExists(prefix),
					// Octopus trims the name, and the plan keeps the trimmed spelling.
					resource.TestCheckResourceAttr(prefix, "name", name),
					// Octopus lowercases the host, drops the port that matches the
					// scheme and adds the trailing slash.
					resource.TestCheckResourceAttr(prefix, "tentacle_url", "https://"+strings.ToLower(tentacleHost)+"/"),
					resource.TestCheckResourceAttr(prefix, "thumbprint", thumbprint),
					// The plan keeps the order that was written, not the one Octopus answers.
					testAccListeningTentacleDeploymentTargetListOrder(prefix, "roles", roles...),
					testAccListeningTentacleDeploymentTargetReversedListOrder(prefix, "environments", env2LocalName, env1LocalName),
					testAccListeningTentacleDeploymentTargetReversedListOrder(prefix, "tenants", tenant2LocalName, tenant1LocalName),
					resource.TestCheckResourceAttr(prefix, "tenanted_deployment_participation", "TenantedOrUntenanted"),
					// certificate_signature_algorithm is never stored by Octopus.
					resource.TestCheckResourceAttr(prefix, "certificate_signature_algorithm", ""),
					// Only upgrade_locked of the version block is stored.
					resource.TestCheckResourceAttr(prefix, "tentacle_version_details.0.upgrade_locked", "true"),
					resource.TestCheckResourceAttr(prefix, "tentacle_version_details.0.upgrade_required", "false"),
					resource.TestCheckResourceAttr(prefix, "tentacle_version_details.0.upgrade_suggested", "false"),
					resource.TestCheckResourceAttr(prefix, "tentacle_version_details.0.version", ""),
				),
			},
			{
				Config: testAccListeningTentacleDeploymentTargetSpelling(localName, env1LocalName, env2LocalName, tenant1LocalName, tenant2LocalName,
					name, updatedURL, thumbprint, append(roles, "Gamma-"+roleBase), true),
				Check: resource.ComposeTestCheckFunc(
					testAccListeningTentacleDeploymentTargetExists(prefix),
					resource.TestCheckResourceAttr(prefix, "name", name),
					resource.TestCheckResourceAttr(prefix, "tentacle_url", "https://other-"+strings.ToLower(localName)+".test/"),
					resource.TestCheckResourceAttr(prefix, "is_disabled", "true"),
					resource.TestCheckResourceAttr(prefix, "roles.#", "4"),
				),
			},
		},
	})
}

// The provider refuses during the plan what Octopus refuses during the apply, or changes
// without an error.
func TestAccOctopusDeployListeningTentacleDeploymentTargetRefusesWhatOctopusRefuses(t *testing.T) {
	t.Parallel()
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	envLocalName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	tenantLocalName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	thumbprint := "1234567890ABCDEF1234567890ABCDEF12345678"
	tentacleURL := "https://example-tentacle.local:10933/"

	refused := func(name, url, tp, roles, extra string) string {
		return fmt.Sprintf(`
	resource "octopusdeploy_environment" "%[1]s" {
		name = "refusal environment %[1]s"
	}

	resource "octopusdeploy_tenant" "%[2]s" {
		name = "refusal tenant %[2]s"
	}

	resource "octopusdeploy_listening_tentacle_deployment_target" "%[3]s" {
		name         = %[4]q
		tentacle_url = %[5]q
		thumbprint   = %[6]q
		environments = [octopusdeploy_environment.%[1]s.id]
		roles        = [%[7]s]
		%[8]s
	}
	`, envLocalName, tenantLocalName, localName, name, url, tp, roles, extra)
	}

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testAccListeningTentacleDeploymentTargetCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config:      refused("refusal target", tentacleURL, "NOT-HEX!!", `"test-role"`, ""),
				ExpectError: regexp.MustCompile(`thumbprint must be hexadecimal`),
			},
			{
				Config:      refused("refusal target", "HTTPS://example-tentacle.local:10933/", thumbprint, `"test-role"`, ""),
				ExpectError: regexp.MustCompile(`must be an HTTPS address`),
			},
			{
				Config:      refused("refusal target", "https://", thumbprint, `"test-role"`, ""),
				ExpectError: regexp.MustCompile(`must name a host`),
			},
			{
				Config:      refused("refusal target", tentacleURL, thumbprint, `"a|b"`, ""),
				ExpectError: regexp.MustCompile(`pipe character`),
			},
			{
				Config:      refused("all", tentacleURL, thumbprint, `"test-role"`, ""),
				ExpectError: regexp.MustCompile(`must not be named`),
			},
			{
				Config: refused("refusal target", tentacleURL, thumbprint, `"test-role"`,
					fmt.Sprintf("tenanted_deployment_participation = \"Untenanted\"\n\t\ttenants = [octopusdeploy_tenant.%s.id]", tenantLocalName)),
				ExpectError: regexp.MustCompile(`changes to a tenanted mode`),
			},
			{
				Config:      refused("refusal target", tentacleURL, thumbprint, `"test-role"`, `tenanted_deployment_participation = "Tenanted"`),
				ExpectError: regexp.MustCompile(`without tenants and tenant tags`),
			},
		},
	})
}

// testAccListeningTentacleDeploymentTargetSpelling writes the lists in an order Octopus
// does not answer them in, and the address and the name in a spelling it normalizes.
func testAccListeningTentacleDeploymentTargetSpelling(localName, env1LocalName, env2LocalName, tenant1LocalName, tenant2LocalName, name, tentacleURL, thumbprint string, roles []string, isDisabled bool) string {
	quoted := make([]string, len(roles))
	for i, role := range roles {
		quoted[i] = fmt.Sprintf("%q", role)
	}

	return fmt.Sprintf(`
	resource "octopusdeploy_environment" "%[1]s" {
		name = "spelling environment one %[1]s"
	}

	resource "octopusdeploy_environment" "%[2]s" {
		name = "spelling environment two %[2]s"
	}

	resource "octopusdeploy_tenant" "%[3]s" {
		name = "spelling tenant one %[3]s"
	}

	resource "octopusdeploy_tenant" "%[4]s" {
		name = "spelling tenant two %[4]s"
	}

	resource "octopusdeploy_listening_tentacle_deployment_target" "%[5]s" {
		name         = %[6]q
		tentacle_url = %[7]q
		thumbprint   = %[8]q
		environments = [octopusdeploy_environment.%[2]s.id, octopusdeploy_environment.%[1]s.id]
		roles        = [%[9]s]
		tenanted_deployment_participation = "TenantedOrUntenanted"
		tenants      = [octopusdeploy_tenant.%[4]s.id, octopusdeploy_tenant.%[3]s.id]
		is_disabled  = %[10]t

		certificate_signature_algorithm = "SHA-256"

		tentacle_version_details {
			upgrade_locked    = true
			upgrade_required  = true
			upgrade_suggested = true
			version           = "9.9.9"
		}
	}
	`, env1LocalName, env2LocalName, tenant1LocalName, tenant2LocalName, localName, name, tentacleURL, thumbprint, strings.Join(quoted, ", "), isDisabled)
}

// testAccListeningTentacleDeploymentTargetListOrder says the state holds the members in
// the order they were written, however Octopus answers them.
func testAccListeningTentacleDeploymentTargetListOrder(prefix, attribute string, expected ...string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[prefix]
		if !ok {
			return fmt.Errorf("resource %s not found in the state", prefix)
		}

		for i, want := range expected {
			key := fmt.Sprintf("%s.%d", attribute, i)
			got, ok := rs.Primary.Attributes[key]
			if !ok {
				return fmt.Errorf("attribute %s of %s not found in the state", key, prefix)
			}
			if got != want {
				return fmt.Errorf("attribute %s of %s: expected %q, got %q", key, prefix, want, got)
			}
		}

		return nil
	}
}

// testAccListeningTentacleDeploymentTargetReversedListOrder says the state holds the
// members of a list in the order they were written, resolved from the environment or
// tenant resources the configuration names.
func testAccListeningTentacleDeploymentTargetReversedListOrder(prefix, attribute string, localNames ...string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		ids := make([]string, len(localNames))
		for i, localName := range localNames {
			rs, ok := s.RootModule().Resources[fmt.Sprintf("octopusdeploy_environment.%s", localName)]
			if !ok {
				rs, ok = s.RootModule().Resources[fmt.Sprintf("octopusdeploy_tenant.%s", localName)]
			}
			if !ok {
				return fmt.Errorf("resource %s.%s not found in the state", attribute, localName)
			}
			ids[i] = rs.Primary.ID
		}

		return testAccListeningTentacleDeploymentTargetListOrder(prefix, attribute, ids...)(s)
	}
}
