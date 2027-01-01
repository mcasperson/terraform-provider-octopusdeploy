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

const platformHubGcpOpenIDConnectAccountAddress = "octopusdeploy_platform_hub_gcp_openid_connect_account.test"

// platformHubGcpOpenIDConnectAccountHCL describes an account. The attributes are HCL lines; audience defaults to
// the test audience and is replaced when an attribute names it.
func platformHubGcpOpenIDConnectAccountHCL(name string, attributes ...string) string {
	audience := fmt.Sprintf("%q", platformHubGcpOpenIDConnectTestAudience)
	lines := make([]string, 0, len(attributes)+1)
	for _, attribute := range attributes {
		key, value, found := strings.Cut(attribute, "=")
		if found && strings.TrimSpace(key) == "audience" {
			audience = strings.TrimSpace(value)
			continue
		}
		lines = append(lines, attribute)
	}
	return fmt.Sprintf(`
resource "octopusdeploy_platform_hub_gcp_openid_connect_account" "test" {
  name     = %[1]q
  audience = %[2]s
  %[3]s
}
`, name, audience, strings.Join(lines, "\n  "))
}

func savePlatformHubGcpOpenIDConnectAccountID(id *string) resource.TestCheckFunc {
	return resource.TestCheckResourceAttrWith(platformHubGcpOpenIDConnectAccountAddress, "id", func(value string) error {
		*id = value
		return nil
	})
}

// Octopus trims the name, the description and the audience as it stores them and answers the trimmed value;
// it refuses a blank name or audience, a name over 200 characters and "all" in any case, a description over
// 10240 characters, and stores a text that is a date and time in another form. A slug that does not match
// Ensure.SlugRegex is refused, an empty one is replaced by one Octopus derives from the name, and one over
// 210 characters - the length of the Slug column of the PlatformHub.Account table - fails with a 500 rather
// than a validation message. Every one of those ended the apply with an error that named neither the
// attribute nor the reason, or left a change on every later plan. The plan now refuses them.
func TestAccPlatformHubGcpOpenIDConnectAccountRefusesWhatOctopusTrimsRefusesOrRewrites(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	steps := []resource.TestStep{
		{
			Config:      platformHubGcpOpenIDConnectAccountHCL(" " + name + " "),
			ExpectError: regexp.MustCompile(`Padded\s+GCP\s+OpenID\s+Connect\s+Account\s+Name`),
		},
		{
			Config:      platformHubGcpOpenIDConnectAccountHCL("   "),
			ExpectError: regexp.MustCompile(`Blank\s+GCP\s+OpenID\s+Connect\s+Account\s+Name`),
		},
		{
			Config:      platformHubGcpOpenIDConnectAccountHCL("all"),
			ExpectError: regexp.MustCompile(`Reserved\s+GCP\s+OpenID\s+Connect\s+Account\s+Name`),
		},
		{
			Config:      platformHubGcpOpenIDConnectAccountHCL("ALL"),
			ExpectError: regexp.MustCompile(`Reserved\s+GCP\s+OpenID\s+Connect\s+Account\s+Name`),
		},
		{
			Config:      platformHubGcpOpenIDConnectAccountHCL(strings.Repeat("a", 201)),
			ExpectError: regexp.MustCompile(`GCP\s+OpenID\s+Connect\s+Account\s+Name\s+Too\s+Long`),
		},
		{
			Config:      platformHubGcpOpenIDConnectAccountHCL("2024-01-01T00:00:00"),
			ExpectError: regexp.MustCompile(`GCP\s+OpenID\s+Connect\s+Account\s+Name\s+Looks\s+Like\s+a\s+Date`),
		},
		{
			Config:      platformHubGcpOpenIDConnectAccountHCL(name, `description = " padded "`),
			ExpectError: regexp.MustCompile(`Padded\s+GCP\s+OpenID\s+Connect\s+Account\s+Description`),
		},
		{
			Config:      platformHubGcpOpenIDConnectAccountHCL(name, fmt.Sprintf(`description = "%s"`, strings.Repeat("a", 10241))),
			ExpectError: regexp.MustCompile(`GCP\s+OpenID\s+Connect\s+Account\s+Description\s+Too\s+Long`),
		},
		{
			Config:      platformHubGcpOpenIDConnectAccountHCL(name, `description = "2024-01-01T00:00:00"`),
			ExpectError: regexp.MustCompile(`GCP\s+OpenID\s+Connect\s+Account\s+Description\s+Looks\s+Like\s+a\s+Date`),
		},
		{
			Config:      platformHubGcpOpenIDConnectAccountHCL(name, `audience = "   "`),
			ExpectError: regexp.MustCompile(`Blank\s+GCP\s+OpenID\s+Connect\s+Account\s+Audience`),
		},
		{
			Config:      platformHubGcpOpenIDConnectAccountHCL(name, fmt.Sprintf("audience = %q", " "+platformHubGcpOpenIDConnectTestAudience+" ")),
			ExpectError: regexp.MustCompile(`Padded\s+GCP\s+OpenID\s+Connect\s+Account\s+Audience`),
		},
		{
			Config:      platformHubGcpOpenIDConnectAccountHCL(name, `audience = "2024-01-01T00:00:00"`),
			ExpectError: regexp.MustCompile(`GCP\s+OpenID\s+Connect\s+Account\s+Audience\s+Looks\s+Like\s+a\s+Date`),
		},
		{
			Config:      platformHubGcpOpenIDConnectAccountHCL(name, `slug = "My Account"`),
			ExpectError: regexp.MustCompile(`Invalid\s+GCP\s+OpenID\s+Connect\s+Account\s+Slug`),
		},
		{
			Config:      platformHubGcpOpenIDConnectAccountHCL(name, `slug = ""`),
			ExpectError: regexp.MustCompile(`Blank\s+GCP\s+OpenID\s+Connect\s+Account\s+Slug`),
		},
		{
			Config:      platformHubGcpOpenIDConnectAccountHCL(name, fmt.Sprintf(`slug = "%s"`, strings.Repeat("a", 211))),
			ExpectError: regexp.MustCompile(`GCP\s+OpenID\s+Connect\s+Account\s+Slug\s+Too\s+Long`),
		},
		// An invalid configuration must not be the last one: the final destroy uses the last configuration.
		{Config: "# every refused value above is refused while planning, so nothing was created"},
	}

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testPlatformHubGcpOpenIDConnectAccountCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps:                    steps,
	})
}

// The account was deleted in Octopus after the plan was made, and destroying it then failed with a 404. An account that
// is already gone is a successful delete.
func TestAccPlatformHubGcpOpenIDConnectAccountDeletedBetweenPlanAndApply(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	id := ""

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testPlatformHubGcpOpenIDConnectAccountCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: platformHubGcpOpenIDConnectAccountHCL(name, `description = "one"`),
				Check:  savePlatformHubGcpOpenIDConnectAccountID(&id),
			},
			{
				Config: "# the account is no longer managed",
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(platformHubGcpOpenIDConnectAccountAddress, plancheck.ResourceActionDestroy),
					betweenPlanAndApply(func() error {
						return platformhubaccounts.Delete(octoClient, id)
					}),
				}},
			},
		},
	})
}

// The update reads the account back from Octopus rather than keeping the planned values in the state, so the state
// always holds what Octopus holds and the next plan is empty. The checks below also cover the audience, which
// Octopus trims as it maps the request.
func TestAccPlatformHubGcpOpenIDConnectAccountUpdateStoresWhatOctopusHolds(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	id := ""
	config := func(description string) string {
		return platformHubGcpOpenIDConnectAccountHCL(name, fmt.Sprintf("description = %q", description))
	}
	holds := func(description string) resource.TestCheckFunc {
		return func(*terraform.State) error {
			document := platformHubAccountDocument(t, id, nil)
			if document["Description"] != description {
				return fmt.Errorf("Octopus holds %v for the description after the update", document["Description"])
			}
			if document["Audience"] != platformHubGcpOpenIDConnectTestAudience {
				return fmt.Errorf("Octopus holds %v for the audience after the update", document["Audience"])
			}
			return nil
		}
	}

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testPlatformHubGcpOpenIDConnectAccountCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: config("one"),
				Check:  savePlatformHubGcpOpenIDConnectAccountID(&id),
			},
			{
				Config: config("two"),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(platformHubGcpOpenIDConnectAccountAddress, plancheck.ResourceActionUpdate),
				}},
				Check: resource.ComposeTestCheckFunc(
					holds("two"),
					resource.TestCheckResourceAttr(platformHubGcpOpenIDConnectAccountAddress, "description", "two"),
				),
			},
			{
				Config: config("three"),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(platformHubGcpOpenIDConnectAccountAddress, plancheck.ResourceActionUpdate),
				}},
				Check: resource.ComposeTestCheckFunc(
					holds("three"),
					resource.TestCheckResourceAttr(platformHubGcpOpenIDConnectAccountAddress, "description", "three"),
				),
			},
			{
				Config: config("three"),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(platformHubGcpOpenIDConnectAccountAddress, plancheck.ResourceActionNoop),
				}},
			},
		},
	})
}

// The name, the description, the audience and the slug carry the plan-time validators, and every subject key list
// carries the unknown-key warning; the unit tests in the schemas package cover the rules, this checks the wiring of
// the schema itself.
func TestPlatformHubGcpOpenIDConnectAccountSchemaHasTheValidators(t *testing.T) {
	schema := schemas.PlatformHubGcpOpenIDConnectAccountSchema{}.GetResourceSchema()
	for _, attribute := range []string{"name", "description", "audience", "slug"} {
		stringAttribute, ok := schema.Attributes[attribute].(resourceSchema.StringAttribute)
		require.True(t, ok, "%s is not a string attribute", attribute)
		require.NotEmpty(t, stringAttribute.Validators, "%s has no validators", attribute)
	}
	for _, attribute := range []string{"execution_subject_keys", "health_subject_keys", "account_test_subject_keys"} {
		listAttribute, ok := schema.Attributes[attribute].(resourceSchema.ListAttribute)
		require.True(t, ok, "%s is not a list attribute", attribute)
		require.Len(t, listAttribute.Validators, 2, "%s does not carry the null-element and unknown-key validators", attribute)
	}
}
