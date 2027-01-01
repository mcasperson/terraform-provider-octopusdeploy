package octopusdeploy_framework

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/platformhubaccounts"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

const platformHubAzureOidcAccountAddress = "octopusdeploy_platform_hub_azure_oidc_account.test"

// platformHubAzureOidcAccountHCL describes an account. The attributes are HCL lines; the
// three ids default to valid GUIDs and are replaced when an attribute names one.
func platformHubAzureOidcAccountHCL(name string, attributes ...string) string {
	ids := map[string]string{
		"subscription_id": platformHubAzureOidcSubscriptionID,
		"application_id":  platformHubAzureOidcApplicationID,
		"tenant_id":       platformHubAzureOidcTenantID,
	}
	lines := []string{fmt.Sprintf("name = %q", name)}
	for _, attribute := range attributes {
		key, value, found := strings.Cut(attribute, "=")
		if found {
			if _, ok := ids[strings.TrimSpace(key)]; ok {
				// The replacement values are written quoted, like any other HCL value.
				ids[strings.TrimSpace(key)] = strings.Trim(strings.TrimSpace(value), `"`)
				continue
			}
		}
		lines = append(lines, attribute)
	}
	return fmt.Sprintf(`
resource "octopusdeploy_platform_hub_azure_oidc_account" "test" {
  %s
  subscription_id = %q
  application_id  = %q
  tenant_id       = %q
}
`, strings.Join(lines, "\n  "), ids["subscription_id"], ids["application_id"], ids["tenant_id"])
}

func savePlatformHubAzureOidcAccountID(id *string) resource.TestCheckFunc {
	return resource.TestCheckResourceAttrWith(platformHubAzureOidcAccountAddress, "id", func(value string) error {
		*id = value
		return nil
	})
}

// Octopus trims the name, the description, the three ids, the audience, the environment and
// the two endpoints as it stores them and answers the trimmed value; it refuses a blank name,
// a name over 200 characters, "all" in any case, a description over 10240 characters, ids
// that are not GUIDs, a blank audience, a blank environment or endpoint, and a date-like text
// everywhere. Every one of those ended the apply with an error that named neither the
// attribute nor the reason, left a change on every later plan, or stored a value a deployment
// could not use. The plan now refuses them.
func TestAccPlatformHubAzureOidcAccountRefusesWhatOctopusTrimsRefusesOrRewrites(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	steps := []resource.TestStep{
		{
			Config:      platformHubAzureOidcAccountHCL(" " + name + " "),
			ExpectError: regexp.MustCompile(`Padded\s+Azure\s+OIDC\s+Account\s+Name`),
		},
		{
			Config:      platformHubAzureOidcAccountHCL("   "),
			ExpectError: regexp.MustCompile(`Blank\s+Azure\s+OIDC\s+Account\s+Name`),
		},
		{
			Config:      platformHubAzureOidcAccountHCL("all"),
			ExpectError: regexp.MustCompile(`Reserved\s+Azure\s+OIDC\s+Account\s+Name`),
		},
		{
			Config:      platformHubAzureOidcAccountHCL("ALL"),
			ExpectError: regexp.MustCompile(`Reserved\s+Azure\s+OIDC\s+Account\s+Name`),
		},
		{
			Config:      platformHubAzureOidcAccountHCL(strings.Repeat("a", 201)),
			ExpectError: regexp.MustCompile(`Azure\s+OIDC\s+Account\s+Name\s+Too\s+Long`),
		},
		{
			Config:      platformHubAzureOidcAccountHCL("2024-01-01T00:00:00"),
			ExpectError: regexp.MustCompile(`Azure\s+OIDC\s+Account\s+Name\s+Looks\s+Like\s+a\s+Date`),
		},
		{
			Config:      platformHubAzureOidcAccountHCL(name, `description = " padded "`),
			ExpectError: regexp.MustCompile(`Padded\s+Azure\s+OIDC\s+Account\s+Description`),
		},
		{
			Config:      platformHubAzureOidcAccountHCL(name, fmt.Sprintf(`description = "%s"`, strings.Repeat("a", 10241))),
			ExpectError: regexp.MustCompile(`Azure\s+OIDC\s+Account\s+Description\s+Too\s+Long`),
		},
		{
			Config:      platformHubAzureOidcAccountHCL(name, `description = "2024-01-01T00:00:00"`),
			ExpectError: regexp.MustCompile(`Azure\s+OIDC\s+Account\s+Description\s+Looks\s+Like\s+a\s+Date`),
		},
		{
			Config:      platformHubAzureOidcAccountHCL(name, `subscription_id = "not-a-guid"`),
			ExpectError: regexp.MustCompile(`Invalid\s+Azure\s+OIDC\s+Account\s+Subscription\s+ID`),
		},
		{
			Config:      platformHubAzureOidcAccountHCL(name, `application_id = "not-a-guid"`),
			ExpectError: regexp.MustCompile(`Invalid\s+Azure\s+OIDC\s+Account\s+Application\s+ID`),
		},
		{
			Config:      platformHubAzureOidcAccountHCL(name, `tenant_id = "not-a-guid"`),
			ExpectError: regexp.MustCompile(`Invalid\s+Azure\s+OIDC\s+Account\s+Tenant\s+ID`),
		},
		{
			Config:      platformHubAzureOidcAccountHCL(name, `subscription_id = " 00000000-0000-0000-0000-000000000001 "`),
			ExpectError: regexp.MustCompile(`Padded\s+Azure\s+OIDC\s+Account\s+Subscription\s+ID`),
		},
		{
			Config:      platformHubAzureOidcAccountHCL(name, `audience = "   "`),
			ExpectError: regexp.MustCompile(`Blank\s+Azure\s+OIDC\s+Account\s+Audience`),
		},
		{
			Config:      platformHubAzureOidcAccountHCL(name, `audience = " api://AzureADTokenExchange "`),
			ExpectError: regexp.MustCompile(`Padded\s+Azure\s+OIDC\s+Account\s+Audience`),
		},
		{
			Config:      platformHubAzureOidcAccountHCL(name, `audience = "2024-01-01T00:00:00"`),
			ExpectError: regexp.MustCompile(`Azure\s+OIDC\s+Account\s+Audience\s+Looks\s+Like\s+a\s+Date`),
		},
		{
			Config:      platformHubAzureOidcAccountHCL(name, `azure_environment = "   "`),
			ExpectError: regexp.MustCompile(`Blank\s+Azure\s+OIDC\s+Account\s+Azure\s+Environment`),
		},
		{
			Config:      platformHubAzureOidcAccountHCL(name, `azure_environment = " AzureCloud "`),
			ExpectError: regexp.MustCompile(`Padded\s+Azure\s+OIDC\s+Account\s+Azure\s+Environment`),
		},
		{
			Config:      platformHubAzureOidcAccountHCL(name, `authentication_endpoint = "   "`),
			ExpectError: regexp.MustCompile(`Blank\s+Azure\s+OIDC\s+Account\s+Active\s+Directory\s+Endpoint`),
		},
		{
			Config:      platformHubAzureOidcAccountHCL(name, `authentication_endpoint = " https://login.microsoftonline.com/ "`),
			ExpectError: regexp.MustCompile(`Padded\s+Azure\s+OIDC\s+Account\s+Active\s+Directory\s+Endpoint`),
		},
		{
			Config:      platformHubAzureOidcAccountHCL(name, `resource_management_endpoint = "   "`),
			ExpectError: regexp.MustCompile(`Blank\s+Azure\s+OIDC\s+Account\s+Resource\s+Management\s+Endpoint`),
		},
		{
			Config:      platformHubAzureOidcAccountHCL(name, `authentication_endpoint = "2024-01-01T00:00:00"`),
			ExpectError: regexp.MustCompile(`Azure\s+OIDC\s+Account\s+Active\s+Directory\s+Endpoint\s+Looks\s+Like\s+a\s+Date`),
		},
		{
			Config:      platformHubAzureOidcAccountHCL(name, `resource_management_endpoint = "2024-01-01T00:00:00"`),
			ExpectError: regexp.MustCompile(`Azure\s+OIDC\s+Account\s+Resource\s+Management\s+Endpoint\s+Looks\s+Like\s+a\s+Date`),
		},
		// An invalid configuration must not be the last one: the final destroy uses the last configuration.
		{Config: "# every refused value above is refused while planning, so nothing was created"},
	}

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testPlatformHubAzureOidcAccountCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps:                    steps,
	})
}

// The modify endpoint replaces the account details whole, and the go-octopusdeploy
// platformhubaccounts package does not model the custom claims Octopus stores with an Azure
// OpenID Connect account, so every provider update used to clear them. The update now reads
// the account and sends the stored claims back, and reads the account back afterwards so the
// state holds what Octopus stored.
func TestAccPlatformHubAzureOidcAccountUpdateKeepsTheCustomClaimsItDoesNotName(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	id := ""
	config := func(description string) string {
		return platformHubAzureOidcAccountHCL(name,
			`description = `+fmt.Sprintf("%q", description),
			`execution_subject_keys = ["space", "environment"]`)
	}
	holds := func(description string) resource.TestCheckFunc {
		return func(*terraform.State) error {
			document := platformHubAccountDocument(t, id, nil)
			claims, ok := document["CustomClaims"].(map[string]any)
			if !ok || claims["foo"] != "bar" {
				return fmt.Errorf("Octopus holds %v for the CustomClaims after the update", document["CustomClaims"])
			}
			if document["Description"] != description {
				return fmt.Errorf("Octopus holds %v for the description after the update", document["Description"])
			}
			return nil
		}
	}

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testPlatformHubAzureOidcAccountCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: config("one"),
				Check: resource.ComposeTestCheckFunc(savePlatformHubAzureOidcAccountID(&id),
					func(*terraform.State) error {
						document := platformHubAccountDocument(t, id, nil)
						if document["CustomClaims"] != nil && len(document["CustomClaims"].(map[string]any)) != 0 {
							return fmt.Errorf("Octopus holds claims before the test set one: %v", document["CustomClaims"])
						}
						return nil
					}),
			},
			{
				// The custom claims are set in Octopus, where this provider cannot
				// write them.
				PreConfig: func() {
					platformHubAccountDocument(t, id, func(document map[string]any) {
						document["CustomClaims"] = map[string]any{"foo": "bar"}
					})
				},
				Config: config("two"),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(platformHubAzureOidcAccountAddress, plancheck.ResourceActionUpdate),
				}},
				Check: holds("two"),
			},
			{
				Config: config("three"),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(platformHubAzureOidcAccountAddress, plancheck.ResourceActionUpdate),
				}},
				Check: holds("three"),
			},
			{
				Config: config("three"),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(platformHubAzureOidcAccountAddress, plancheck.ResourceActionNoop),
				}},
			},
		},
	})
}

// The account was deleted in Octopus after the plan was made, and destroying it then failed
// with a 404. An account that is already gone is a successful delete.
func TestAccPlatformHubAzureOidcAccountDeletedBetweenPlanAndApply(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	id := ""

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testPlatformHubAzureOidcAccountCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: platformHubAzureOidcAccountHCL(name, `description = "one"`),
				Check:  savePlatformHubAzureOidcAccountID(&id),
			},
			{
				Config: "# the account is no longer managed",
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(platformHubAzureOidcAccountAddress, plancheck.ResourceActionDestroy),
					betweenPlanAndApply(func() error {
						return platformhubaccounts.Delete(octoClient, id)
					}),
				}},
			},
		},
	})
}

// The GUIDs, the audience, the subject keys and the isolated-environment endpoints round-trip
// through a create and an update unchanged, and the plan is empty afterwards. Removing the
// environment from the configuration clears the one Octopus holds, because the attribute is
// not computed: the old Optional+Computed schema kept the state value in every plan, so an
// environment written once could never be removed from Terraform.
func TestAccPlatformHubAzureOidcAccountRoundTrips(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	id := ""
	full := func(description string) string {
		return platformHubAzureOidcAccountHCL(name,
			`description = `+fmt.Sprintf("%q", description),
			`audience = "api://AzureADTokenExchange"`,
			`execution_subject_keys = ["space", "project-group"]`,
			`health_subject_keys = ["space", "target"]`,
			`account_test_subject_keys = ["space", "account"]`,
			`azure_environment = "AzureCloud"`,
			`authentication_endpoint = "https://login.microsoftonline.com/"`,
			`resource_management_endpoint = "https://management.azure.com/"`)
	}
	minimal := func() string {
		return platformHubAzureOidcAccountHCL(name, `description = "minimal"`)
	}

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testPlatformHubAzureOidcAccountCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: full("one"),
				Check: resource.ComposeTestCheckFunc(
					savePlatformHubAzureOidcAccountID(&id),
					resource.TestCheckResourceAttr(platformHubAzureOidcAccountAddress, "audience", "api://AzureADTokenExchange"),
					resource.TestCheckResourceAttr(platformHubAzureOidcAccountAddress, "azure_environment", "AzureCloud"),
					resource.TestCheckResourceAttr(platformHubAzureOidcAccountAddress, "authentication_endpoint", "https://login.microsoftonline.com/"),
					resource.TestCheckResourceAttr(platformHubAzureOidcAccountAddress, "resource_management_endpoint", "https://management.azure.com/"),
					resource.TestCheckTypeSetElemAttr(platformHubAzureOidcAccountAddress, "execution_subject_keys.*", "project-group"),
					func(*terraform.State) error {
						document := platformHubAccountDocument(t, id, nil)
						if document["SubscriptionNumber"] != platformHubAzureOidcSubscriptionID {
							return fmt.Errorf("Octopus holds %v for the subscription id", document["SubscriptionNumber"])
						}
						if document["ClientId"] != platformHubAzureOidcApplicationID {
							return fmt.Errorf("Octopus holds %v for the application id", document["ClientId"])
						}
						if document["TenantId"] != platformHubAzureOidcTenantID {
							return fmt.Errorf("Octopus holds %v for the tenant id", document["TenantId"])
						}
						keys, ok := document["DeploymentSubjectKeys"].([]any)
						if !ok || len(keys) != 2 {
							return fmt.Errorf("Octopus holds %v for the deployment subject keys", document["DeploymentSubjectKeys"])
						}
						return nil
					}),
			},
			{
				Config: full("two"),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(platformHubAzureOidcAccountAddress, plancheck.ResourceActionUpdate),
				}},
			},
			{
				Config: full("two"),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(platformHubAzureOidcAccountAddress, plancheck.ResourceActionNoop),
				}},
			},
			{
				// The environment and the endpoints leave the configuration; the
				// environment Octopus holds must be cleared, not kept by the state.
				Config: minimal(),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(platformHubAzureOidcAccountAddress, plancheck.ResourceActionUpdate),
				}},
				Check: func(*terraform.State) error {
					document := platformHubAccountDocument(t, id, nil)
					if document["AzureEnvironment"] != nil {
						return fmt.Errorf("Octopus still holds %v for the environment after it left the configuration", document["AzureEnvironment"])
					}
					return nil
				},
			},
			{
				Config: minimal(),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(platformHubAzureOidcAccountAddress, plancheck.ResourceActionNoop),
				}},
			},
		},
	})
}
