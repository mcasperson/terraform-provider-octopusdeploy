package octopusdeploy_framework

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/require"
)

const platformHubAzureServicePrincipalAccountAddress = "octopusdeploy_platform_hub_azure_service_principal_account.test"

// platformHubAzureServicePrincipalAccountHCL describes an account. The attributes are HCL
// lines; the three ids default to valid GUIDs and are replaced when an attribute names one.
// The password defaults to a valid one and is replaced when an attribute names one.
func platformHubAzureServicePrincipalAccountHCL(name string, attributes ...string) string {
	ids := map[string]string{
		"subscription_id": platformHubAzureServicePrincipalSubscriptionID,
		"application_id":  platformHubAzureServicePrincipalApplicationID,
		"tenant_id":       platformHubAzureServicePrincipalTenantID,
		"password":        "test-password",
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
resource "octopusdeploy_platform_hub_azure_service_principal_account" "test" {
  %s
  subscription_id = %q
  application_id  = %q
  tenant_id       = %q
  password        = %q
}
`, strings.Join(lines, "\n  "), ids["subscription_id"], ids["application_id"], ids["tenant_id"], ids["password"])
}

func savePlatformHubAzureServicePrincipalAccountID(id *string) resource.TestCheckFunc {
	return resource.TestCheckResourceAttrWith(platformHubAzureServicePrincipalAccountAddress, "id", func(value string) error {
		*id = value
		return nil
	})
}

// Octopus trims the name, the description, the three ids, the environment and the two endpoints
// as it stores them and answers the trimmed value; it refuses a blank name, a name over 200
// characters, "all" in any case, a description over 10240 characters, ids that are not GUIDs,
// and a date-like text everywhere. It stores a blank password and makes every Azure sign-in
// with it fail. Every one of those ended the apply with an error that named neither the
// attribute nor the reason, left a change on every later plan, or stored a value a deployment
// could not use. The plan now refuses them.
func TestAccPlatformHubAzureServicePrincipalAccountRefusesWhatOctopusTrimsRefusesOrRewrites(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	steps := []resource.TestStep{
		{
			Config:      platformHubAzureServicePrincipalAccountHCL(" " + name + " "),
			ExpectError: regexp.MustCompile(`Padded\s+Azure\s+Service\s+Principal\s+Account\s+Name`),
		},
		{
			Config:      platformHubAzureServicePrincipalAccountHCL("   "),
			ExpectError: regexp.MustCompile(`Blank\s+Azure\s+Service\s+Principal\s+Account\s+Name`),
		},
		{
			Config:      platformHubAzureServicePrincipalAccountHCL("all"),
			ExpectError: regexp.MustCompile(`Reserved\s+Azure\s+Service\s+Principal\s+Account\s+Name`),
		},
		{
			Config:      platformHubAzureServicePrincipalAccountHCL("ALL"),
			ExpectError: regexp.MustCompile(`Reserved\s+Azure\s+Service\s+Principal\s+Account\s+Name`),
		},
		{
			Config:      platformHubAzureServicePrincipalAccountHCL(strings.Repeat("a", 201)),
			ExpectError: regexp.MustCompile(`Azure\s+Service\s+Principal\s+Account\s+Name\s+Too\s+Long`),
		},
		{
			Config:      platformHubAzureServicePrincipalAccountHCL("2024-01-01T00:00:00"),
			ExpectError: regexp.MustCompile(`Azure\s+Service\s+Principal\s+Account\s+Name\s+Looks\s+Like\s+a\s+Date`),
		},
		{
			Config:      platformHubAzureServicePrincipalAccountHCL(name, `description = " padded "`),
			ExpectError: regexp.MustCompile(`Padded\s+Azure\s+Service\s+Principal\s+Account\s+Description`),
		},
		{
			Config:      platformHubAzureServicePrincipalAccountHCL(name, fmt.Sprintf(`description = "%s"`, strings.Repeat("a", 10241))),
			ExpectError: regexp.MustCompile(`Azure\s+Service\s+Principal\s+Account\s+Description\s+Too\s+Long`),
		},
		{
			Config:      platformHubAzureServicePrincipalAccountHCL(name, `description = "2024-01-01T00:00:00"`),
			ExpectError: regexp.MustCompile(`Azure\s+Service\s+Principal\s+Account\s+Description\s+Looks\s+Like\s+a\s+Date`),
		},
		{
			Config:      platformHubAzureServicePrincipalAccountHCL(name, `subscription_id = "not-a-guid"`),
			ExpectError: regexp.MustCompile(`Invalid\s+Azure\s+Service\s+Principal\s+Account\s+Subscription\s+ID`),
		},
		{
			Config:      platformHubAzureServicePrincipalAccountHCL(name, `application_id = "not-a-guid"`),
			ExpectError: regexp.MustCompile(`Invalid\s+Azure\s+Service\s+Principal\s+Account\s+Application\s+ID`),
		},
		{
			Config:      platformHubAzureServicePrincipalAccountHCL(name, `tenant_id = "not-a-guid"`),
			ExpectError: regexp.MustCompile(`Invalid\s+Azure\s+Service\s+Principal\s+Account\s+Tenant\s+ID`),
		},
		{
			Config:      platformHubAzureServicePrincipalAccountHCL(name, `subscription_id = " 00000000-0000-0000-0000-000000000001 "`),
			ExpectError: regexp.MustCompile(`Padded\s+Azure\s+Service\s+Principal\s+Account\s+Subscription\s+ID`),
		},
		{
			Config:      platformHubAzureServicePrincipalAccountHCL(name, `azure_environment = "   "`),
			ExpectError: regexp.MustCompile(`Blank\s+Azure\s+Service\s+Principal\s+Account\s+Azure\s+Environment`),
		},
		{
			Config:      platformHubAzureServicePrincipalAccountHCL(name, `azure_environment = " AzureCloud "`),
			ExpectError: regexp.MustCompile(`Padded\s+Azure\s+Service\s+Principal\s+Account\s+Azure\s+Environment`),
		},
		{
			Config:      platformHubAzureServicePrincipalAccountHCL(name, `azure_environment = "2024-01-01T00:00:00"`),
			ExpectError: regexp.MustCompile(`Azure\s+Service\s+Principal\s+Account\s+Azure\s+Environment\s+Looks\s+Like\s+a\s+Date`),
		},
		{
			Config:      platformHubAzureServicePrincipalAccountHCL(name, `authentication_endpoint = "   "`),
			ExpectError: regexp.MustCompile(`Blank\s+Azure\s+Service\s+Principal\s+Account\s+Active\s+Directory\s+Endpoint`),
		},
		{
			Config:      platformHubAzureServicePrincipalAccountHCL(name, `authentication_endpoint = " https://login.microsoftonline.com/ "`),
			ExpectError: regexp.MustCompile(`Padded\s+Azure\s+Service\s+Principal\s+Account\s+Active\s+Directory\s+Endpoint`),
		},
		{
			Config:      platformHubAzureServicePrincipalAccountHCL(name, `authentication_endpoint = "2024-01-01T00:00:00"`),
			ExpectError: regexp.MustCompile(`Azure\s+Service\s+Principal\s+Account\s+Active\s+Directory\s+Endpoint\s+Looks\s+Like\s+a\s+Date`),
		},
		{
			Config:      platformHubAzureServicePrincipalAccountHCL(name, `resource_management_endpoint = "   "`),
			ExpectError: regexp.MustCompile(`Blank\s+Azure\s+Service\s+Principal\s+Account\s+Resource\s+Management\s+Endpoint`),
		},
		{
			Config:      platformHubAzureServicePrincipalAccountHCL(name, `resource_management_endpoint = "2024-01-01T00:00:00"`),
			ExpectError: regexp.MustCompile(`Azure\s+Service\s+Principal\s+Account\s+Resource\s+Management\s+Endpoint\s+Looks\s+Like\s+a\s+Date`),
		},
		{
			Config:      platformHubAzureServicePrincipalAccountHCL(name, `password = "   "`),
			ExpectError: regexp.MustCompile(`Blank\s+Azure\s+Service\s+Principal\s+Account\s+Password`),
		},
		{
			Config:      platformHubAzureServicePrincipalAccountHCL(name, `password = "2024-01-01T00:00:00"`),
			ExpectError: regexp.MustCompile(`Azure\s+Service\s+Principal\s+Account\s+Password\s+Looks\s+Like\s+a\s+Date`),
		},
		// An invalid configuration must not be the last one: the final destroy uses the last configuration.
		{Config: "# every refused value above is refused while planning, so nothing was created"},
	}

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testPlatformHubAzureServicePrincipalAccountCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps:                    steps,
	})
}

// Octopus stores a blank password and makes every Azure sign-in with it fail, and it stores a
// password with white space around it exactly as written, so a line break at the end makes the
// credential useless. The plan refuses the first and warns about the second. The test framework
// cannot check warnings, so the validators run directly, and the warning must not print the
// password: Terraform prints the line of the configuration for a diagnostic with a path.
func TestPlatformHubAzureServicePrincipalAccountPasswordWarningDoesNotShowThePassword(t *testing.T) {
	attribute := schemas.PlatformHubAzureServicePrincipalAccountSchema{}.GetResourceSchema().Attributes["password"].(resourceSchema.StringAttribute)
	for value, warnings := range map[string]int{" test-password ": 1, "test-password\n": 1, "test-password": 0} {
		response := validator.StringResponse{}
		for _, check := range attribute.Validators {
			check.ValidateString(context.Background(), validator.StringRequest{Path: path.Root("password"), ConfigValue: types.StringValue(value)}, &response)
		}
		require.False(t, response.Diagnostics.HasError())
		require.Equal(t, warnings, response.Diagnostics.WarningsCount())
		for _, warning := range response.Diagnostics {
			_, hasPath := warning.(diag.DiagnosticWithPath)
			require.False(t, hasPath)
			require.NotContains(t, warning.Summary()+warning.Detail(), "test-password")
		}
	}
}

// The account was deleted in Octopus after the plan was made, and destroying it then failed
// with a 404. An account that is already gone is a successful delete.
func TestAccPlatformHubAzureServicePrincipalAccountDeletedBetweenPlanAndApply(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	id := ""

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testPlatformHubAzureServicePrincipalAccountCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: platformHubAzureServicePrincipalAccountHCL(name, `description = "one"`),
				Check:  savePlatformHubAzureServicePrincipalAccountID(&id),
			},
			{
				Config: "# the account is no longer managed",
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(platformHubAzureServicePrincipalAccountAddress, plancheck.ResourceActionDestroy),
					betweenPlanAndApply(func() error {
						return deletePlatformHubAccount(octoClient, id)
					}),
				}},
			},
		},
	})
}

// The GUIDs, the environment and the two endpoints round-trip through a create and an update
// unchanged, and the plan is empty afterwards. Removing the environment and the endpoints from
// the configuration clears what Octopus holds, because the attributes are not computed: the old
// Optional+Computed schema kept the state value in every plan, so an environment written once
// could never be removed from Terraform.
func TestAccPlatformHubAzureServicePrincipalAccountRoundTrips(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	id := ""
	full := func(description string) string {
		return platformHubAzureServicePrincipalAccountHCL(name,
			`description = `+fmt.Sprintf("%q", description),
			`azure_environment = "AzureCloud"`,
			`authentication_endpoint = "https://login.microsoftonline.com/"`,
			`resource_management_endpoint = "https://management.azure.com/"`)
	}
	minimal := func() string {
		return platformHubAzureServicePrincipalAccountHCL(name, `description = "minimal"`)
	}

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testPlatformHubAzureServicePrincipalAccountCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: full("one"),
				Check: resource.ComposeTestCheckFunc(
					savePlatformHubAzureServicePrincipalAccountID(&id),
					resource.TestCheckResourceAttr(platformHubAzureServicePrincipalAccountAddress, "azure_environment", "AzureCloud"),
					resource.TestCheckResourceAttr(platformHubAzureServicePrincipalAccountAddress, "authentication_endpoint", "https://login.microsoftonline.com/"),
					resource.TestCheckResourceAttr(platformHubAzureServicePrincipalAccountAddress, "resource_management_endpoint", "https://management.azure.com/"),
					func(*terraform.State) error {
						document := platformHubAccountDocument(t, id, nil)
						if document["SubscriptionNumber"] != platformHubAzureServicePrincipalSubscriptionID {
							return fmt.Errorf("Octopus holds %v for the subscription id", document["SubscriptionNumber"])
						}
						if document["ClientId"] != platformHubAzureServicePrincipalApplicationID {
							return fmt.Errorf("Octopus holds %v for the application id", document["ClientId"])
						}
						if document["TenantId"] != platformHubAzureServicePrincipalTenantID {
							return fmt.Errorf("Octopus holds %v for the tenant id", document["TenantId"])
						}
						// Octopus answers the password as {"HasValue": true, "NewValue": null}
						// whatever is stored, so the state cannot show it.
						password, ok := document["Password"].(map[string]any)
						if !ok || password["HasValue"] != true || password["NewValue"] != nil {
							return fmt.Errorf("Octopus holds %v for the password", document["Password"])
						}
						return nil
					}),
			},
			{
				Config: full("two"),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(platformHubAzureServicePrincipalAccountAddress, plancheck.ResourceActionUpdate),
				}},
			},
			{
				Config: full("two"),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(platformHubAzureServicePrincipalAccountAddress, plancheck.ResourceActionNoop),
				}},
			},
			{
				// The environment and the endpoints leave the configuration; what Octopus
				// holds must be cleared, not kept by the state.
				Config: minimal(),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(platformHubAzureServicePrincipalAccountAddress, plancheck.ResourceActionUpdate),
				}},
				Check: func(*terraform.State) error {
					document := platformHubAccountDocument(t, id, nil)
					if document["AzureEnvironment"] != nil {
						return fmt.Errorf("Octopus still holds %v for the environment after it left the configuration", document["AzureEnvironment"])
					}
					if document["ActiveDirectoryEndpointBaseUri"] != nil {
						return fmt.Errorf("Octopus still holds %v for the Active Directory endpoint after it left the configuration", document["ActiveDirectoryEndpointBaseUri"])
					}
					if document["ResourceManagementEndpointBaseUri"] != nil {
						return fmt.Errorf("Octopus still holds %v for the Resource Management endpoint after it left the configuration", document["ResourceManagementEndpointBaseUri"])
					}
					return nil
				},
			},
			{
				Config: minimal(),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(platformHubAzureServicePrincipalAccountAddress, plancheck.ResourceActionNoop),
				}},
			},
		},
	})
}
