package octopusdeploy_framework

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/platformhubaccounts"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/require"
)

const platformHubGcpAccountAddress = "octopusdeploy_platform_hub_gcp_account.test"

// platformHubGcpAccountHCL describes an account. The attributes are HCL lines; json_key defaults to
// the base64 encoding of a test key file and is replaced when an attribute names it.
func platformHubGcpAccountHCL(name string, attributes ...string) string {
	jsonKey := `"eyJ0eXBlIjoic2VydmljZV9hY2NvdW50IiwicHJvamVjdF9pZCI6InRlc3QtcHJvamVjdCJ9"`
	lines := make([]string, 0, len(attributes)+1)
	for _, attribute := range attributes {
		key, value, found := strings.Cut(attribute, "=")
		if found && strings.TrimSpace(key) == "json_key" {
			jsonKey = strings.TrimSpace(value)
			continue
		}
		lines = append(lines, attribute)
	}
	return fmt.Sprintf(`
resource "octopusdeploy_platform_hub_gcp_account" "test" {
  name     = %[1]q
  json_key = %[2]s
  %[3]s
}
`, name, jsonKey, strings.Join(lines, "\n  "))
}

func savePlatformHubGcpAccountID(id *string) resource.TestCheckFunc {
	return resource.TestCheckResourceAttrWith(platformHubGcpAccountAddress, "id", func(value string) error {
		*id = value
		return nil
	})
}

// Octopus trims the name and the description as it stores them and answers the trimmed value, refuses a
// blank name, a name over 200 characters and "all" in any case, a description over 10240 characters,
// and stores a text that is a date and time in another form - measured for this account type as well.
// A blank json_key stores and the account test then fails, and a date-like json_key is stored in
// another form. Every one of those ended the apply with an error that named neither the attribute nor
// the reason, or left a change on every later plan. The plan now refuses them.
func TestAccPlatformHubGcpAccountRefusesWhatOctopusTrimsRefusesOrRewrites(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	steps := []resource.TestStep{
		{
			Config:      platformHubGcpAccountHCL(" " + name + " "),
			ExpectError: regexp.MustCompile(`Padded\s+GCP\s+Account\s+Name`),
		},
		{
			Config:      platformHubGcpAccountHCL("   "),
			ExpectError: regexp.MustCompile(`Blank\s+GCP\s+Account\s+Name`),
		},
		{
			Config:      platformHubGcpAccountHCL("all"),
			ExpectError: regexp.MustCompile(`Reserved\s+GCP\s+Account\s+Name`),
		},
		{
			Config:      platformHubGcpAccountHCL("ALL"),
			ExpectError: regexp.MustCompile(`Reserved\s+GCP\s+Account\s+Name`),
		},
		{
			Config:      platformHubGcpAccountHCL(strings.Repeat("a", 201)),
			ExpectError: regexp.MustCompile(`GCP\s+Account\s+Name\s+Too\s+Long`),
		},
		{
			Config:      platformHubGcpAccountHCL("2024-01-01T00:00:00"),
			ExpectError: regexp.MustCompile(`GCP\s+Account\s+Name\s+Looks\s+Like\s+a\s+Date`),
		},
		{
			Config:      platformHubGcpAccountHCL(name, `description = " padded "`),
			ExpectError: regexp.MustCompile(`Padded\s+GCP\s+Account\s+Description`),
		},
		{
			Config:      platformHubGcpAccountHCL(name, fmt.Sprintf(`description = "%s"`, strings.Repeat("a", 10241))),
			ExpectError: regexp.MustCompile(`GCP\s+Account\s+Description\s+Too\s+Long`),
		},
		{
			Config:      platformHubGcpAccountHCL(name, `description = "2024-01-01T00:00:00"`),
			ExpectError: regexp.MustCompile(`GCP\s+Account\s+Description\s+Looks\s+Like\s+a\s+Date`),
		},
		{
			Config:      platformHubGcpAccountHCL(name, `json_key = "   "`),
			ExpectError: regexp.MustCompile(`Blank\s+GCP\s+Account\s+json_key`),
		},
		{
			Config:      platformHubGcpAccountHCL(name, `json_key = "2024-01-01T00:00:00"`),
			ExpectError: regexp.MustCompile(`GCP\s+Account\s+json_key\s+Looks\s+Like\s+a\s+Date`),
		},
		// An invalid configuration must not be the last one: the final destroy uses the last configuration.
		{Config: "# every refused value above is refused while planning, so nothing was created"},
	}

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testPlatformHubGcpAccountCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps:                    steps,
	})
}

// The account was deleted in Octopus after the plan was made, and destroying it then failed with a 404. An account that
// is already gone is a successful delete.
func TestAccPlatformHubGcpAccountDeletedBetweenPlanAndApply(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	id := ""

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testPlatformHubGcpAccountCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: platformHubGcpAccountHCL(name, `description = "one"`),
				Check:  savePlatformHubGcpAccountID(&id),
			},
			{
				Config: "# the account is no longer managed",
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(platformHubGcpAccountAddress, plancheck.ResourceActionDestroy),
					betweenPlanAndApply(func() error {
						return platformhubaccounts.Delete(octoClient, id)
					}),
				}},
			},
		},
	})
}

// The client library answers the update with the account it was given, so the state used to hold the
// planned values rather than what Octopus stored. Octopus trims the name and the description as it
// stores them; the plan refuses padded values, but the update now reads the account back regardless,
// so the state always holds what Octopus holds and the next plan is empty.
func TestAccPlatformHubGcpAccountUpdateStoresWhatOctopusHolds(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	id := ""
	config := func(description string) string {
		return platformHubGcpAccountHCL(name, fmt.Sprintf("description = %q", description))
	}
	holds := func(description string) resource.TestCheckFunc {
		return func(*terraform.State) error {
			document := platformHubAccountDocument(t, id, nil)
			if document["Description"] != description {
				return fmt.Errorf("Octopus holds %v for the description after the update", document["Description"])
			}
			return nil
		}
	}

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testPlatformHubGcpAccountCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: config("one"),
				Check:  savePlatformHubGcpAccountID(&id),
			},
			{
				Config: config("two"),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(platformHubGcpAccountAddress, plancheck.ResourceActionUpdate),
				}},
				Check: resource.ComposeTestCheckFunc(
					holds("two"),
					resource.TestCheckResourceAttr(platformHubGcpAccountAddress, "description", "two"),
				),
			},
			{
				Config: config("three"),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(platformHubGcpAccountAddress, plancheck.ResourceActionUpdate),
				}},
				Check: resource.ComposeTestCheckFunc(
					holds("three"),
					resource.TestCheckResourceAttr(platformHubGcpAccountAddress, "description", "three"),
				),
			},
			{
				Config: config("three"),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(platformHubGcpAccountAddress, plancheck.ResourceActionNoop),
				}},
			},
		},
	})
}

// The schema validators are attached to the json_key attribute, and the key is sensitive: no
// diagnostic for it may carry an attribute path - Terraform prints the line of the configuration for
// one, and that line holds the key - nor print the key. The unit tests in the schemas package cover
// the rules; this checks the wiring of the schema itself.
func TestPlatformHubGcpAccountJsonKeySchemaHasTheValidator(t *testing.T) {
	attribute := schemas.PlatformHubGcpAccountSchema{}.GetResourceSchema().Attributes["json_key"].(resourceSchema.StringAttribute)
	require.NotEmpty(t, attribute.Validators)
	require.True(t, attribute.Sensitive)
	require.True(t, attribute.Required)
}
