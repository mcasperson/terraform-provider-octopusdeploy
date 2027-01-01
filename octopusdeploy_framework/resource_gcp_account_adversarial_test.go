package octopusdeploy_framework

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/accounts"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

const gcpAccountResourceName = "octopusdeploy_gcp_account.test"

// gcpTestKey is the base64 of a JSON service account key, which is what Octopus stores and
// what the account test of Octopus decodes.
const gcpTestKey = "eyJ0eXBlIjoic2VydmljZV9hY2NvdW50IiwicHJvamVjdF9pZCI6InRlc3QtcHJvamVjdCIsInByaXZhdGVfa2V5X2lkIjoidGVzdC1rZXkifQ=="

// gcpAccountHCL describes an account next to an environment and a tenant. The attributes are HCL.
func gcpAccountHCL(name string, attributes ...string) string {
	return gcpAccountHCLWith(name, strconv.Quote(name), strconv.Quote(gcpTestKey), attributes...)
}

// gcpAccountHCLWith lets a test replace the name and the key with HCL of its own, to write
// values that are only known during the apply.
func gcpAccountHCLWith(name, nameHCL, keyHCL string, attributes ...string) string {
	return fmt.Sprintf(`
resource "octopusdeploy_environment" "test" {
  name = %[1]q
}
resource "octopusdeploy_tenant" "test" {
  name = %[1]q
}
resource "octopusdeploy_gcp_account" "test" {
  depends_on = [octopusdeploy_environment.test, octopusdeploy_tenant.test]
  name       = %[2]s
  json_key   = %[3]s
  %[4]s
}
`, name, nameHCL, keyHCL, strings.Join(attributes, "\n  "))
}

func gcpAccountTest(t *testing.T, steps ...resource.TestStep) {
	t.Helper()
	resource.Test(t, resource.TestCase{
		CheckDestroy:             testAccGCPAccountCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps:                    steps,
	})
}

func gcpAccountAction(action plancheck.ResourceActionType, checks ...plancheck.PlanCheck) resource.ConfigPlanChecks {
	return resource.ConfigPlanChecks{PreApply: append([]plancheck.PlanCheck{plancheck.ExpectResourceAction(gcpAccountResourceName, action)}, checks...)}
}

func saveGCPAccountID(id *string) resource.TestCheckFunc {
	return resource.TestCheckResourceAttrWith(gcpAccountResourceName, "id", func(value string) error {
		*id = value
		return nil
	})
}

// limitGCPAccount limits an account to the environment and the tenant of the configuration, in Octopus only.
func limitGCPAccount(t *testing.T, name string, id string) {
	t.Helper()
	member := func(collection string) []any {
		return []any{octopusDocument(t, collection+"?partialName="+name, nil)["Items"].([]any)[0].(map[string]any)["Id"]}
	}
	environments, tenants := member("environments"), member("tenants")
	octopusDocument(t, "accounts/"+id, func(document map[string]any) {
		document["EnvironmentIds"] = environments
		document["TenantIds"] = tenants
		document["TenantedDeploymentParticipation"] = "Tenanted"
	})
}

// An update wrote the limits of the plan, and so opened an account that was limited after it.
func TestAccGCPAccountUpdateKeepsTheLimitsItDoesNotName(t *testing.T) {
	t.Parallel()
	name, id := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha), ""
	holds := func(mode string, environments int, tenants int) resource.TestCheckFunc {
		return func(*terraform.State) error {
			held := octopusDocument(t, "accounts/"+id, nil)
			if held["TenantedDeploymentParticipation"] != mode || len(held["EnvironmentIds"].([]any)) != environments || len(held["TenantIds"].([]any)) != tenants {
				return fmt.Errorf("Octopus holds %v, %v and %v", held["TenantedDeploymentParticipation"], held["EnvironmentIds"], held["TenantIds"])
			}
			return nil
		}
	}
	gcpAccountTest(t,
		resource.TestStep{Config: gcpAccountHCL(name), Check: saveGCPAccountID(&id)},
		resource.TestStep{
			Config: gcpAccountHCL(name, `description = "one"`),
			ConfigPlanChecks: gcpAccountAction(plancheck.ResourceActionUpdate, betweenPlanAndApply(func() error {
				limitGCPAccount(t, name, id)
				return nil
			})),
			Check: holds("Tenanted", 1, 1),
		},
		// Octopus refuses Tenanted without tenants, so the mode has to follow the list.
		resource.TestStep{
			Config: gcpAccountHCL(name, `description = "one"`, `tenants = []`),
			Check:  holds("Untenanted", 1, 0),
		},
		resource.TestStep{
			Config: gcpAccountHCL(name, `description = "one"`, `tenants = []`, `environments = []`),
			Check:  holds("Untenanted", 0, 0),
		},
	)
}

// A blank environment was dropped, which left an account for every environment. A key, a
// name or a description that looks like a date was stored in another form.
func TestAccGCPAccountRefusesWhilePlanning(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	var steps []resource.TestStep
	for _, refused := range [][2]string{
		{"must not be blank", `environments = [""]`},
		{"must not be blank", `tenant_tags = [""]`},
		{"must not be blank", gcpAccountHCLWith(name, strconv.Quote(name), `" "`)},
		{`looks like a\s+date`, gcpAccountHCLWith(name, strconv.Quote(name), `"2024-01-01T00:00:00Z"`)},
		{"looks like a date", `description = "2024-01-01T00:00:00Z"`},
		{"to not be any of", gcpAccountHCLWith(name, `"all"`, strconv.Quote(gcpTestKey))},
		{"to not be an empty string or whitespace", gcpAccountHCLWith(name, `" "`, strconv.Quote(gcpTestKey))},
		{`is\s+Untenanted`, "tenanted_deployment_participation = \"Untenanted\"\n tenants = [octopusdeploy_tenant.test.id]"},
		{`is\s+Tenanted`, `tenanted_deployment_participation = "Tenanted"`},
	} {
		config := refused[1]
		if !strings.Contains(config, "resource ") {
			config = gcpAccountHCL(name, refused[1])
		}
		steps = append(steps, resource.TestStep{Config: config, PlanOnly: true, ExpectError: regexp.MustCompile(refused[0])})
	}
	// Values that are only known during the apply are checked again.
	steps = append(steps,
		resource.TestStep{
			Config:      gcpAccountHCLWith(name, strconv.Quote(name), strconv.Quote(gcpTestKey), `environments = [terraform_data.test.output]`) + "resource \"terraform_data\" \"test\" {\n  input = \"\"\n}\n",
			ExpectError: regexp.MustCompile("must not be blank"),
		},
		resource.TestStep{
			Config:      gcpAccountHCLWith(name, strconv.Quote(name), "terraform_data.test.output") + "resource \"terraform_data\" \"test\" {\n  input = \"2024-01-01T00:00:00Z\"\n}\n",
			ExpectError: regexp.MustCompile("looks like a date"),
		},
		resource.TestStep{Config: gcpAccountHCL(name)},
	)
	gcpAccountTest(t, steps...)
}

// These never reached an empty plan.
func TestAccGCPAccountAcceptsOtherSpellings(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	config := gcpAccountHCL(name, `description = " padded "`,
		fmt.Sprintf("space_id = %q", strings.ToLower(octoClient.GetSpaceID())),
		`environments = [octopusdeploy_environment.test.id, lower(octopusdeploy_environment.test.id)]`,
		`tenants = [upper(octopusdeploy_tenant.test.id)]`)
	gcpAccountTest(t, resource.TestStep{Config: config})
}

// An imported account with ignore_changes for the key could not be updated: Octopus refuses
// a write that clears the key.
func TestAccGCPAccountKeepsAnUnknownKey(t *testing.T) {
	t.Parallel()
	name, id := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha), ""
	ignored := "lifecycle {\n    ignore_changes = [json_key]\n  }"
	forgotten := strings.Replace(gcpAccountHCL(name, `description = "one"`, ignored), `resource "octopusdeploy_gcp_account" "test"`, `resource "octopusdeploy_gcp_account" "other"`, 1)
	gcpAccountTest(t,
		resource.TestStep{Config: gcpAccountHCL(name), Check: saveGCPAccountID(&id)},
		// The state forgets the account, and imports it again without its key.
		resource.TestStep{
			Config: strings.Split(forgotten, `resource "octopusdeploy_gcp_account"`)[0] + "removed {\n  from = octopusdeploy_gcp_account.test\n  lifecycle {\n    destroy = false\n  }\n}\n",
		},
		resource.TestStep{
			ResourceName:       gcpAccountResourceName,
			Config:             gcpAccountHCL(name, ignored),
			ImportState:        true,
			ImportStateIdFunc:  func(*terraform.State) (string, error) { return id, nil },
			ImportStatePersist: true,
		},
		resource.TestStep{
			Config:           gcpAccountHCL(name, ignored, `description = "two"`),
			ConfigPlanChecks: gcpAccountAction(plancheck.ResourceActionUpdate),
			Check:            resource.TestCheckNoResourceAttr(gcpAccountResourceName, "json_key"),
			// The key Octopus holds must not change: the update keeps it.
		},
	)
}

// The replacement in another space was created without the limits that only Octopus held,
// and an account in another space could not be imported.
func TestAccGCPAccountKeepsItsLimitsInAnotherSpace(t *testing.T) {
	t.Parallel()
	space := NewTestSpace(t)
	name, id := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha), ""
	moved := fmt.Sprintf("space_id = %q", space.ID)
	gcpAccountTest(t,
		resource.TestStep{Config: gcpAccountHCL(name), Check: saveGCPAccountID(&id)},
		resource.TestStep{
			PreConfig:   func() { limitGCPAccount(t, name, id) },
			Config:      gcpAccountHCL(name, moved),
			ExpectError: regexp.MustCompile("would\\s+lose"),
		},
		resource.TestStep{
			Config:           gcpAccountHCL(name, moved, `environments = []`, `tenants = []`, `tenant_tags = []`),
			ConfigPlanChecks: gcpAccountAction(plancheck.ResourceActionReplace),
			Check:            resource.ComposeTestCheckFunc(saveGCPAccountID(&id), resource.TestCheckResourceAttr(gcpAccountResourceName, "space_id", space.ID)),
		},
		resource.TestStep{
			ResourceName:            gcpAccountResourceName,
			ImportState:             true,
			ImportStateIdFunc:       func(*terraform.State) (string, error) { return space.ID + ":" + id, nil },
			ImportStateVerify:       true,
			ImportStateVerifyIgnore: []string{"json_key"},
		},
	)
}

// A destroy of an account that Octopus no longer holds failed with its 404. The account is
// deleted in Octopus after the plan has read it and before the destroy is applied.
func TestAccGCPAccountDeletedBeforeTheDestroy(t *testing.T) {
	t.Parallel()
	name, id := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha), ""
	gcpAccountTest(t,
		resource.TestStep{Config: gcpAccountHCL(name), Check: saveGCPAccountID(&id)},
		resource.TestStep{
			Config: fmt.Sprintf("resource \"octopusdeploy_environment\" \"other\" {\n  name = %[1]q\n}\n", name+" other"),
			ConfigPlanChecks: gcpAccountAction(plancheck.ResourceActionDestroy, betweenPlanAndApply(func() error {
				return accounts.DeleteByID(octoClient, octoClient.GetSpaceID(), id)
			})),
		},
	)
}
