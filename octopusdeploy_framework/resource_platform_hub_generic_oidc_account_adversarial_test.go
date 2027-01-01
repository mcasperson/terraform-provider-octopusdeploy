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

const platformHubGenericOidcAccountAddress = "octopusdeploy_platform_hub_generic_oidc_account.test"

// platformHubGenericOidcAccountHCL describes an account. The attributes are HCL lines; audience defaults to a test
// audience and is replaced when an attribute names it.
func platformHubGenericOidcAccountHCL(name string, attributes ...string) string {
	audience := `"api://default"`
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
resource "octopusdeploy_platform_hub_generic_oidc_account" "test" {
  name     = %[1]q
  audience = %[2]s
  %[3]s
}
`, name, audience, strings.Join(lines, "\n  "))
}

func savePlatformHubGenericOidcAccountID(id *string) resource.TestCheckFunc {
	return resource.TestCheckResourceAttrWith(platformHubGenericOidcAccountAddress, "id", func(value string) error {
		*id = value
		return nil
	})
}

// Octopus trims the name, the description and the audience as it stores them and answers the trimmed value; it refuses
// a blank name, a name over 200 characters and "all" in any case, a description over 10240 characters, and stores a
// text that is a date and time in another form. Names are unique across the whole instance, ignoring case - Platform
// Hub accounts are not scoped to a space. Every one of those ended the apply with an error that named neither the
// attribute nor the reason, or left a change on every later plan. The plan now refuses them.
func TestAccPlatformHubGenericOidcAccountRefusesWhatOctopusTrimsRefusesOrRewrites(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	steps := []resource.TestStep{
		{
			Config:      platformHubGenericOidcAccountHCL(" " + name + " "),
			ExpectError: regexp.MustCompile(`Padded\s+Platform\s+Hub\s+Generic\s+OIDC\s+Account\s+Name`),
		},
		{
			Config:      platformHubGenericOidcAccountHCL("   "),
			ExpectError: regexp.MustCompile(`Blank\s+Platform\s+Hub\s+Generic\s+OIDC\s+Account\s+Name`),
		},
		{
			Config:      platformHubGenericOidcAccountHCL("all"),
			ExpectError: regexp.MustCompile(`Reserved\s+Platform\s+Hub\s+Generic\s+OIDC\s+Account\s+Name`),
		},
		{
			Config:      platformHubGenericOidcAccountHCL("ALL"),
			ExpectError: regexp.MustCompile(`Reserved\s+Platform\s+Hub\s+Generic\s+OIDC\s+Account\s+Name`),
		},
		{
			Config:      platformHubGenericOidcAccountHCL(strings.Repeat("a", 201)),
			ExpectError: regexp.MustCompile(`Platform\s+Hub\s+Generic\s+OIDC\s+Account\s+Name\s+Too\s+Long`),
		},
		{
			Config:      platformHubGenericOidcAccountHCL("2024-01-01T00:00:00"),
			ExpectError: regexp.MustCompile(`Platform\s+Hub\s+Generic\s+OIDC\s+Account\s+Name\s+Looks\s+Like\s+a\s+Date`),
		},
		{
			Config:      platformHubGenericOidcAccountHCL(name, `description = " padded "`),
			ExpectError: regexp.MustCompile(`Padded\s+Platform\s+Hub\s+Generic\s+OIDC\s+Account\s+Description`),
		},
		{
			Config:      platformHubGenericOidcAccountHCL(name, fmt.Sprintf(`description = "%s"`, strings.Repeat("a", 10241))),
			ExpectError: regexp.MustCompile(`Platform\s+Hub\s+Generic\s+OIDC\s+Account\s+Description\s+Too\s+Long`),
		},
		{
			Config:      platformHubGenericOidcAccountHCL(name, `description = "2024-01-01T00:00:00"`),
			ExpectError: regexp.MustCompile(`Platform\s+Hub\s+Generic\s+OIDC\s+Account\s+Description\s+Looks\s+Like\s+a\s+Date`),
		},
		{
			Config:      platformHubGenericOidcAccountHCL(name, fmt.Sprintf("audience = %q", " api://default ")),
			ExpectError: regexp.MustCompile(`Padded\s+Platform\s+Hub\s+Generic\s+OIDC\s+Account\s+Audience`),
		},
		{
			Config:      platformHubGenericOidcAccountHCL(name, `audience = "2024-01-01T00:00:00"`),
			ExpectError: regexp.MustCompile(`Platform\s+Hub\s+Generic\s+OIDC\s+Account\s+Audience\s+Looks\s+Like\s+a\s+Date`),
		},
		// An invalid configuration must not be the last one: the final destroy uses the last configuration.
		{Config: "# every refused value above is refused while planning, so nothing was created"},
	}

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testPlatformHubGenericOidcAccountCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps:                    steps,
	})
}

// Unlike the GCP OpenID Connect account, Octopus stores a blank audience for this account type instead of refusing
// it, so the plan accepts one and the account converges on the empty audience Octopus holds.
func TestAccPlatformHubGenericOidcAccountAcceptsABlankAudience(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	id := ""
	config := platformHubGenericOidcAccountHCL(name, `audience = ""`)

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testPlatformHubGenericOidcAccountCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: config,
				Check: resource.ComposeTestCheckFunc(
					savePlatformHubGenericOidcAccountID(&id),
					resource.TestCheckResourceAttr(platformHubGenericOidcAccountAddress, "audience", ""),
				),
			},
			{
				Config: config,
				Check: func(*terraform.State) error {
					document := platformHubAccountDocument(t, id, nil)
					if document["Audience"] != "" {
						return fmt.Errorf("Octopus holds %v for the audience", document["Audience"])
					}
					return nil
				},
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(platformHubGenericOidcAccountAddress, plancheck.ResourceActionNoop),
				}},
			},
		},
	})
}

// The account was deleted in Octopus after the plan was made, and destroying it then failed with a 404. An account
// that is already gone is a successful delete.
func TestAccPlatformHubGenericOidcAccountDeletedBetweenPlanAndApply(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	id := ""

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testPlatformHubGenericOidcAccountCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: platformHubGenericOidcAccountHCL(name, `description = "one"`),
				Check:  savePlatformHubGenericOidcAccountID(&id),
			},
			{
				Config: "# the account is no longer managed",
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(platformHubGenericOidcAccountAddress, plancheck.ResourceActionDestroy),
					betweenPlanAndApply(func() error {
						return platformhubaccounts.Delete(octoClient, id)
					}),
				}},
			},
		},
	})
}

// The update reads the account back from Octopus rather than keeping the planned values in the state, so the state
// always holds what Octopus holds and the next plan is empty.
func TestAccPlatformHubGenericOidcAccountUpdateStoresWhatOctopusHolds(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	id := ""
	config := func(description string) string {
		return platformHubGenericOidcAccountHCL(name, fmt.Sprintf("description = %q", description))
	}
	holds := func(description string) resource.TestCheckFunc {
		return func(*terraform.State) error {
			document := platformHubAccountDocument(t, id, nil)
			if document["Description"] != description {
				return fmt.Errorf("Octopus holds %v for the description after the update", document["Description"])
			}
			if document["Audience"] != "api://default" {
				return fmt.Errorf("Octopus holds %v for the audience after the update", document["Audience"])
			}
			return nil
		}
	}

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testPlatformHubGenericOidcAccountCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: config("one"),
				Check:  savePlatformHubGenericOidcAccountID(&id),
			},
			{
				Config: config("two"),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(platformHubGenericOidcAccountAddress, plancheck.ResourceActionUpdate),
				}},
				Check: resource.ComposeTestCheckFunc(
					holds("two"),
					resource.TestCheckResourceAttr(platformHubGenericOidcAccountAddress, "description", "two"),
				),
			},
			{
				Config: config("three"),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(platformHubGenericOidcAccountAddress, plancheck.ResourceActionUpdate),
				}},
				Check: resource.ComposeTestCheckFunc(
					holds("three"),
					resource.TestCheckResourceAttr(platformHubGenericOidcAccountAddress, "description", "three"),
				),
			},
			{
				Config: config("three"),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(platformHubGenericOidcAccountAddress, plancheck.ResourceActionNoop),
				}},
			},
		},
	})
}

// The modify endpoint replaces the whole document and resets what the request leaves out, and this resource does not
// manage the custom claims or the health check and account test subject keys. An update of the attributes this
// resource manages used to wipe all three; the update now sends back what Octopus holds for them.
func TestAccPlatformHubGenericOidcAccountUpdateKeepsUnmanagedFields(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	id := ""
	config := func(description string) string {
		return platformHubGenericOidcAccountHCL(name, fmt.Sprintf("description = %q", description))
	}
	keeps := func() resource.TestCheckFunc {
		return func(*terraform.State) error {
			document := platformHubAccountDocument(t, id, nil)
			if claims, ok := document["CustomClaims"].(map[string]any); !ok || claims["team"] != "platform" {
				return fmt.Errorf("the update reset the custom claims to %v", document["CustomClaims"])
			}
			if keys, ok := document["HealthCheckSubjectKeys"].([]any); !ok || len(keys) != 2 {
				return fmt.Errorf("the update reset the health check subject keys to %v", document["HealthCheckSubjectKeys"])
			}
			if keys, ok := document["AccountTestSubjectKeys"].([]any); !ok || len(keys) != 2 {
				return fmt.Errorf("the update reset the account test subject keys to %v", document["AccountTestSubjectKeys"])
			}
			return nil
		}
	}

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testPlatformHubGenericOidcAccountCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: config("one"),
				Check:  savePlatformHubGenericOidcAccountID(&id),
			},
			{
				// The account gains the fields this resource does not manage, the way the
				// API or the portal would give them. The modify endpoint answers an empty
				// body, so the account is read again after the write.
				Config: config("one"),
				Check: func(*terraform.State) error {
					platformHubAccountDocument(t, id, func(document map[string]any) {
						document["CustomClaims"] = map[string]any{"team": "platform"}
						document["HealthCheckSubjectKeys"] = []any{"space", "target"}
						document["AccountTestSubjectKeys"] = []any{"space", "account"}
					})
					document := platformHubAccountDocument(t, id, nil)
					if claims, ok := document["CustomClaims"].(map[string]any); !ok || claims["team"] != "platform" {
						return fmt.Errorf("Octopus does not hold the custom claims: %v", document["CustomClaims"])
					}
					return nil
				},
			},
			{
				Config: config("two"),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(platformHubGenericOidcAccountAddress, plancheck.ResourceActionUpdate),
				}},
				Check: resource.ComposeTestCheckFunc(
					keeps(),
					resource.TestCheckResourceAttr(platformHubGenericOidcAccountAddress, "description", "two"),
				),
			},
			{
				Config: config("two"),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(platformHubGenericOidcAccountAddress, plancheck.ResourceActionNoop),
				}},
				Check: keeps(),
			},
		},
	})
}

// The name, the description and the audience carry the plan-time validators, and the subject keys carry the
// null-element and unknown-key warnings; the unit tests in the schemas package cover the rules, this checks the
// wiring of the schema itself.
func TestPlatformHubGenericOidcAccountSchemaHasTheValidators(t *testing.T) {
	schema := schemas.PlatformHubGenericOidcAccountSchema{}.GetResourceSchema()
	for _, attribute := range []string{"name", "description", "audience"} {
		stringAttribute, ok := schema.Attributes[attribute].(resourceSchema.StringAttribute)
		require.True(t, ok, "%s is not a string attribute", attribute)
		require.NotEmpty(t, stringAttribute.Validators, "%s has no validators", attribute)
	}
	setAttribute, ok := schema.Attributes["execution_subject_keys"].(resourceSchema.SetAttribute)
	require.True(t, ok, "execution_subject_keys is not a set attribute")
	require.Len(t, setAttribute.Validators, 2, "execution_subject_keys does not carry the null-element and unknown-key validators")
}
