package octopusdeploy_framework

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/accounts"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/require"
)

const azureSubscriptionAddress = "octopusdeploy_azure_subscription_account.test"

// azureSubscriptionHCL describes an account next to two environments and a tenant. The attributes are HCL.
func azureSubscriptionHCL(name string, attributes ...string) string {
	return fmt.Sprintf(`
resource "octopusdeploy_environment" "test" {
  count = 2
  name  = "%[1]s ${count.index}"
}
resource "octopusdeploy_tenant" "test" {
  name = "%[1]s"
}
resource "octopusdeploy_azure_subscription_account" "test" {
  depends_on      = [octopusdeploy_environment.test, octopusdeploy_tenant.test]
  subscription_id = "00000000-0000-0000-0000-000000000000"
  %[2]s
}
`, name, strings.Join(attributes, "\n  "))
}

func azureSubscriptionTest(t *testing.T, steps ...resource.TestStep) {
	t.Helper()
	resource.Test(t, resource.TestCase{
		CheckDestroy:             testAccAzureSubscriptionAccountCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps:                    steps,
	})
}

func azureSubscriptionAction(action plancheck.ResourceActionType, checks ...plancheck.PlanCheck) resource.ConfigPlanChecks {
	return resource.ConfigPlanChecks{PreApply: append([]plancheck.PlanCheck{plancheck.ExpectResourceAction(azureSubscriptionAddress, action)}, checks...)}
}

func saveAzureSubscriptionID(id *string) resource.TestCheckFunc {
	return resource.TestCheckResourceAttrWith(azureSubscriptionAddress, "id", func(value string) error {
		*id = value
		return nil
	})
}

// newAzureCertificate answers a management certificate and its thumbprint.
func newAzureCertificate(t *testing.T) (string, string) {
	t.Helper()
	certificate, thumbprint, err := generateCertificate("azure subscription test")
	require.NoError(t, err)
	return certificate, thumbprint
}

func uploadAzureCertificate(t *testing.T, id string, certificate string) {
	t.Helper()
	octopusDocument(t, "accounts/"+id, func(document map[string]any) {
		document["CertificateBytes"] = map[string]any{"HasValue": true, "NewValue": certificate}
	})
}

func holdsAzureCertificate(t *testing.T, id *string, thumbprint *string) resource.TestCheckFunc {
	return func(*terraform.State) error {
		if held := octopusDocument(t, "accounts/"+*id, nil)["CertificateThumbprint"]; held != *thumbprint {
			return fmt.Errorf("Octopus holds the certificate %v, expected %s", held, *thumbprint)
		}
		return nil
	}
}

// An update that names no certificate made Octopus generate another one, and the uploaded one was gone for good. The
// plan and the next refresh showed nothing.
func TestAccAzureSubscriptionAccountUpdateKeepsTheCertificate(t *testing.T) {
	t.Parallel()
	name, id := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha), ""
	first, firstThumbprint := newAzureCertificate(t)
	second, secondThumbprint := newAzureCertificate(t)
	named := fmt.Sprintf("name = %q", name)
	azureSubscriptionTest(t,
		resource.TestStep{Config: azureSubscriptionHCL(name, named), Check: saveAzureSubscriptionID(&id)},
		resource.TestStep{
			PreConfig:        func() { uploadAzureCertificate(t, id, first) },
			Config:           azureSubscriptionHCL(name, named, `description = "one"`),
			ConfigPlanChecks: azureSubscriptionAction(plancheck.ResourceActionUpdate),
			Check:            holdsAzureCertificate(t, &id, &firstThumbprint),
		},
		// A certificate that is uploaded after the plan stays too.
		resource.TestStep{
			Config: azureSubscriptionHCL(name, named, `description = "two"`),
			ConfigPlanChecks: azureSubscriptionAction(plancheck.ResourceActionUpdate, betweenPlanAndApply(func() error {
				uploadAzureCertificate(t, id, second)
				return nil
			})),
			Check: holdsAzureCertificate(t, &id, &secondThumbprint),
		},
		// So does one that is removed from the configuration.
		resource.TestStep{
			Config: azureSubscriptionHCL(name, named, fmt.Sprintf("certificate = %q", first)),
			Check:  holdsAzureCertificate(t, &id, &firstThumbprint),
		},
		resource.TestStep{
			Config: azureSubscriptionHCL(name, named, `certificate = ""`, `description = "three"`),
			Check:  holdsAzureCertificate(t, &id, &firstThumbprint),
		},
	)
}

// Octopus never returns the certificate, so one that was replaced there was not shown.
func TestAccAzureSubscriptionAccountRestoresTheCertificate(t *testing.T) {
	t.Parallel()
	name, id := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha), ""
	first, firstThumbprint := newAzureCertificate(t)
	second, secondThumbprint := newAzureCertificate(t)
	config := func(certificate string) string {
		return azureSubscriptionHCL(name, fmt.Sprintf("name = %q\n certificate = %q", name, certificate))
	}
	azureSubscriptionTest(t,
		resource.TestStep{Config: config(first), Check: saveAzureSubscriptionID(&id)},
		resource.TestStep{Config: config(first), ConfigPlanChecks: azureSubscriptionAction(plancheck.ResourceActionNoop)},
		resource.TestStep{
			PreConfig:        func() { uploadAzureCertificate(t, id, second) },
			Config:           config(first),
			ConfigPlanChecks: azureSubscriptionAction(plancheck.ResourceActionUpdate),
			Check:            holdsAzureCertificate(t, &id, &firstThumbprint),
		},
		resource.TestStep{
			Config:           config(second),
			ConfigPlanChecks: azureSubscriptionAction(plancheck.ResourceActionUpdate),
			Check:            holdsAzureCertificate(t, &id, &secondThumbprint),
		},
	)
}

// A thumbprint in another spelling ended in an inconsistent result, with the account left in Octopus. One that does not
// match is refused before an update writes anything.
func TestAccAzureSubscriptionAccountComparesTheThumbprint(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	certificate, thumbprint := newAzureCertificate(t)
	config := func(expected string, more ...string) string {
		attributes := []string{fmt.Sprintf("name = %q", name), fmt.Sprintf("certificate_thumbprint = %q", expected)}
		return azureSubscriptionHCL(name, append(attributes, more...)...)
	}
	named := fmt.Sprintf("certificate = %q", certificate)
	spelled := strings.ToLower(thumbprint[:2] + ":" + thumbprint[2:])
	azureSubscriptionTest(t,
		resource.TestStep{Config: config(spelled, named)},
		resource.TestStep{Config: config(spelled, named), ConfigPlanChecks: azureSubscriptionAction(plancheck.ResourceActionNoop)},
		resource.TestStep{Config: config("AAAA", `description = "refused"`), ExpectError: regexp.MustCompile("another thumbprint")},
		resource.TestStep{
			Config:           config(thumbprint, named),
			ConfigPlanChecks: azureSubscriptionAction(plancheck.ResourceActionUpdate),
			Check:            resource.TestCheckResourceAttr(azureSubscriptionAddress, "description", ""),
		},
	)
}

// An update of something else removed the limits that somebody added in Octopus after the plan.
func TestAccAzureSubscriptionAccountUpdateKeepsTheLimits(t *testing.T) {
	t.Parallel()
	name, id := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha), ""
	named := fmt.Sprintf("name = %q", name)
	holds := func(environments, tenants int, mode string) resource.TestCheckFunc {
		return func(*terraform.State) error {
			held := octopusDocument(t, "accounts/"+id, nil)
			if len(held["EnvironmentIds"].([]any)) != environments || len(held["TenantIds"].([]any)) != tenants || held["TenantedDeploymentParticipation"] != mode {
				return fmt.Errorf("Octopus holds %v, %v and %v", held["EnvironmentIds"], held["TenantIds"], held["TenantedDeploymentParticipation"])
			}
			return nil
		}
	}
	azureSubscriptionTest(t,
		resource.TestStep{Config: azureSubscriptionHCL(name, named), Check: saveAzureSubscriptionID(&id)},
		resource.TestStep{
			Config: azureSubscriptionHCL(name, named, `description = "one"`),
			ConfigPlanChecks: azureSubscriptionAction(plancheck.ResourceActionUpdate, betweenPlanAndApply(func() error {
				first := func(collection string) any {
					return octopusDocument(t, collection+"?partialName="+name, nil)["Items"].([]any)[0].(map[string]any)["Id"]
				}
				octopusDocument(t, "accounts/"+id, func(document map[string]any) {
					document["EnvironmentIds"] = []any{first("environments")}
					document["TenantIds"] = []any{first("tenants")}
					document["TenantedDeploymentParticipation"] = "Tenanted"
				})
				return nil
			})),
			Check: holds(1, 1, "Tenanted"),
		},
		resource.TestStep{
			Config:           azureSubscriptionHCL(name, named, `tenants = []`, `environments = []`),
			ConfigPlanChecks: azureSubscriptionAction(plancheck.ResourceActionUpdate),
			Check:            holds(0, 0, "Untenanted"),
		},
	)
}

// Octopus trims the texts, ignores the case of IDs, and drops repeated ones. Each of these ended in an inconsistent
// result, with the account left in Octopus.
func TestAccAzureSubscriptionAccountKeepsTheConfiguredSpelling(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	config := azureSubscriptionHCL(name,
		fmt.Sprintf("name = \"  %s \"", name),
		`description = "  text\n"`,
		`space_id = "spaces-1"`,
		`environments = [lower(octopusdeploy_environment.test[1].id), octopusdeploy_environment.test[0].id, octopusdeploy_environment.test[1].id]`,
		`tenants = [lower(octopusdeploy_tenant.test.id), octopusdeploy_tenant.test.id]`,
	)
	azureSubscriptionTest(t,
		resource.TestStep{Config: config, Check: resource.TestCheckResourceAttr(azureSubscriptionAddress, "environments.#", "3")},
		resource.TestStep{Config: config, ConfigPlanChecks: azureSubscriptionAction(plancheck.ResourceActionNoop)},
	)
}

func TestAccAzureSubscriptionAccountRefusesValuesWhilePlanning(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	named := fmt.Sprintf("name = %q", name)
	cloud := func(endpoint, suffix string) string {
		return fmt.Sprintf("%s\n azure_environment = \"AzureUSGovernment\"\n management_endpoint = %q\n storage_endpoint_suffix = %q", named, endpoint, suffix)
	}
	var steps []resource.TestStep
	for _, refused := range []struct{ message, attributes string }{
		{"must not be blank", `name = "  "`},
		{"none of", `name = "All"`},
		{"looks like a date", `name = "2024-01-01T00:00:00Z"`},
		{"at most 47 characters", fmt.Sprintf("name = %q", strings.Repeat("x", 48))},
		{"must not contain a comma", `name = "Production, EU"`},
		{"looks like a date", named + "\n description = \"2024-01-01T00:00:00Z\""},
		{"only white space", named + "\n certificate = \" \""},
		{"must not be blank", named + "\n space_id = \"\""},
		{"null elements", named + "\n environments = [null]"},
		{"must not be blank", named + "\n environments = [\"\"]"},
		{"needs tenants", named + "\n tenanted_deployment_participation = \"Tenanted\""},
		{"cannot have tenants", named + "\n tenanted_deployment_participation = \"Untenanted\"\n tenants = [\"Tenants-1\"]"},
		{"cannot be used", cloud("not a uri", "core.usgovcloudapi.net")},
		{"cannot be used", cloud("https://user:password@example.org/", "core.usgovcloudapi.net")},
		{"must be a host name", cloud("https://management.core.usgovcloudapi.net/", "https://core.usgovcloudapi.net/")},
	} {
		steps = append(steps, resource.TestStep{Config: azureSubscriptionHCL(name, refused.attributes), PlanOnly: true, ExpectError: regexp.MustCompile(refused.message)})
	}
	azureSubscriptionTest(t, append(steps, resource.TestStep{Config: azureSubscriptionHCL(name, named)})...)
}

// With a certificate, Octopus does not put the name into one, so the limits of a generated certificate do not apply.
func TestAccAzureSubscriptionAccountNameWithACertificate(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	certificate, _ := newAzureCertificate(t)
	long := name + `, "EU" + \ ` + strings.Repeat("x", 48)
	azureSubscriptionTest(t,
		resource.TestStep{Config: azureSubscriptionHCL(name, fmt.Sprintf("name = %q\n certificate = %q", long, certificate))},
		// The account keeps its certificate, so it can be updated without naming it.
		resource.TestStep{Config: azureSubscriptionHCL(name, fmt.Sprintf("name = %q\n description = \"kept\"", long))},
	)
}

// A changed space_id was sent as an update, which Octopus refuses each time. An account in another space could not be imported.
func TestAccAzureSubscriptionAccountMovesToAnotherSpace(t *testing.T) {
	t.Parallel()
	space := NewTestSpace(t)
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	named := fmt.Sprintf("name = %q", name)
	moved := azureSubscriptionHCL(name, named, fmt.Sprintf("space_id = %q\n environments = []", space.ID))
	azureSubscriptionTest(t,
		resource.TestStep{Config: azureSubscriptionHCL(name, named, `environments = [octopusdeploy_environment.test[0].id]`)},
		resource.TestStep{
			Config:      azureSubscriptionHCL(name, named, fmt.Sprintf("space_id = %q", space.ID)),
			ExpectError: regexp.MustCompile("would lose the limits"),
		},
		resource.TestStep{
			Config:           moved,
			ConfigPlanChecks: azureSubscriptionAction(plancheck.ResourceActionReplace),
			Check:            resource.TestCheckResourceAttr(azureSubscriptionAddress, "space_id", space.ID),
		},
		resource.TestStep{
			Config:            moved,
			ResourceName:      azureSubscriptionAddress,
			ImportState:       true,
			ImportStateVerify: true,
			ImportStateIdFunc: func(state *terraform.State) (string, error) {
				return space.ID + ":" + state.RootModule().Resources[azureSubscriptionAddress].Primary.ID, nil
			},
		},
	)
}

func TestAccAzureSubscriptionAccountDeletedBeforeTheDestroy(t *testing.T) {
	t.Parallel()
	name, id := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha), ""
	azureSubscriptionTest(t,
		resource.TestStep{Config: azureSubscriptionHCL(name, fmt.Sprintf("name = %q", name)), Check: saveAzureSubscriptionID(&id)},
		resource.TestStep{
			Config: fmt.Sprintf("resource \"octopusdeploy_environment\" \"other\" {\n name = \"%s other\"\n}", name),
			ConfigPlanChecks: azureSubscriptionAction(plancheck.ResourceActionDestroy, betweenPlanAndApply(func() error {
				return accounts.DeleteByID(octoClient, octoClient.GetSpaceID(), id)
			})),
		},
	)
}
