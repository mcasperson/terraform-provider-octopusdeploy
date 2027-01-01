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

const platformHubUsernamePasswordAccountAddress = "octopusdeploy_platform_hub_username_password_account.test"

// platformHubUsernamePasswordAccountHCL describes an account; the username and password
// default to valid values and are replaced when an attribute names one.
func platformHubUsernamePasswordAccountHCL(name string, attributes ...string) string {
	ids := map[string]string{"username": "testuser", "password": "test-password"}
	lines := []string{fmt.Sprintf("name = %q", name)}
	for _, attribute := range attributes {
		key, value, found := strings.Cut(attribute, "=")
		if found {
			if _, ok := ids[strings.TrimSpace(key)]; ok {
				ids[strings.TrimSpace(key)] = strings.Trim(strings.TrimSpace(value), `"`)
				continue
			}
		}
		lines = append(lines, attribute)
	}
	return fmt.Sprintf(`
resource "octopusdeploy_platform_hub_username_password_account" "test" {
  %s
  username = %q
  password = %q
}
`, strings.Join(lines, "\n  "), ids["username"], ids["password"])
}

func savePlatformHubUsernamePasswordAccountID(id *string) resource.TestCheckFunc {
	return resource.TestCheckResourceAttrWith(platformHubUsernamePasswordAccountAddress, "id", func(value string) error {
		*id = value
		return nil
	})
}

// Octopus trims the name, the description and the username as it stores them and answers the
// trimmed value, refuses a blank name or username, a name over 200 characters, "all" in any
// case, and a description over 10240 characters, and stores a date-like text in another form.
// It also stores a blank password. Every one of those reached apply as an opaque error, an
// inconsistent result, or a permanent plan diff; the plan now refuses them.
func TestAccPlatformHubUsernamePasswordAccountRefusesWhatOctopusTrimsRefusesOrRewrites(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	steps := []resource.TestStep{
		{Config: platformHubUsernamePasswordAccountHCL(" " + name + " "), ExpectError: regexp.MustCompile(`Padded\s+Platform\s+Hub\s+Username-Password\s+Account\s+Name`)},
		{Config: platformHubUsernamePasswordAccountHCL("   "), ExpectError: regexp.MustCompile(`Blank\s+Platform\s+Hub\s+Username-Password\s+Account\s+Name`)},
		{Config: platformHubUsernamePasswordAccountHCL("all"), ExpectError: regexp.MustCompile(`Reserved\s+Platform\s+Hub\s+Username-Password\s+Account\s+Name`)},
		{Config: platformHubUsernamePasswordAccountHCL("ALL"), ExpectError: regexp.MustCompile(`Reserved\s+Platform\s+Hub\s+Username-Password\s+Account\s+Name`)},
		{Config: platformHubUsernamePasswordAccountHCL(strings.Repeat("a", 201)), ExpectError: regexp.MustCompile(`Platform\s+Hub\s+Username-Password\s+Account\s+Name\s+Too\s+Long`)},
		{Config: platformHubUsernamePasswordAccountHCL("2024-01-01T00:00:00"), ExpectError: regexp.MustCompile(`Platform\s+Hub\s+Username-Password\s+Account\s+Name\s+Looks\s+Like\s+a\s+Date`)},
		{Config: platformHubUsernamePasswordAccountHCL(name, `description = " padded "`), ExpectError: regexp.MustCompile(`Padded\s+Platform\s+Hub\s+Username-Password\s+Account\s+Description`)},
		{Config: platformHubUsernamePasswordAccountHCL(name, fmt.Sprintf(`description = "%s"`, strings.Repeat("a", 10241))), ExpectError: regexp.MustCompile(`Platform\s+Hub\s+Username-Password\s+Account\s+Description\s+Too\s+Long`)},
		{Config: platformHubUsernamePasswordAccountHCL(name, `description = "2024-01-01T00:00:00"`), ExpectError: regexp.MustCompile(`Platform\s+Hub\s+Username-Password\s+Account\s+Description\s+Looks\s+Like\s+a\s+Date`)},
		{Config: platformHubUsernamePasswordAccountHCL(name, `username = "   "`), ExpectError: regexp.MustCompile(`Blank\s+Platform\s+Hub\s+Username-Password\s+Account\s+Username`)},
		{Config: platformHubUsernamePasswordAccountHCL(name, `username = " testuser "`), ExpectError: regexp.MustCompile(`Padded\s+Platform\s+Hub\s+Username-Password\s+Account\s+Username`)},
		{Config: platformHubUsernamePasswordAccountHCL(name, `username = "2024-01-01T00:00:00"`), ExpectError: regexp.MustCompile(`Platform\s+Hub\s+Username-Password\s+Account\s+Username\s+Looks\s+Like\s+a\s+Date`)},
		{Config: platformHubUsernamePasswordAccountHCL(name, `password = "   "`), ExpectError: regexp.MustCompile(`Blank\s+Platform\s+Hub\s+Username-Password\s+Account\s+Password`)},
		{Config: platformHubUsernamePasswordAccountHCL(name, `password = ""`), ExpectError: regexp.MustCompile(`Blank\s+Platform\s+Hub\s+Username-Password\s+Account\s+Password`)},
		{Config: platformHubUsernamePasswordAccountHCL(name, `password = "2024-01-01T00:00:00"`), ExpectError: regexp.MustCompile(`Platform\s+Hub\s+Username-Password\s+Account\s+Password\s+Looks\s+Like\s+a\s+Date`)},
		// An invalid configuration must not be the last one: the final destroy uses the last configuration.
		{Config: "# every refused value above is refused while planning, so nothing was created"},
	}
	resource.Test(t, resource.TestCase{
		CheckDestroy:             testPlatformHubUsernamePasswordAccountCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps:                    steps,
	})
}

// A padded password is stored exactly as written, so a line break at the end makes the
// credential useless. The plan warns about it, and the warning must not print the password:
// Terraform prints the line of the configuration for a diagnostic with a path.
func TestPlatformHubUsernamePasswordAccountPasswordWarningDoesNotShowThePassword(t *testing.T) {
	attribute := schemas.PlatformHubUsernamePasswordAccountSchema{}.GetResourceSchema().Attributes["password"].(resourceSchema.StringAttribute)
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
func TestAccPlatformHubUsernamePasswordAccountDeletedBetweenPlanAndApply(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	id := ""
	resource.Test(t, resource.TestCase{
		CheckDestroy:             testPlatformHubUsernamePasswordAccountCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{Config: platformHubUsernamePasswordAccountHCL(name, `description = "one"`), Check: savePlatformHubUsernamePasswordAccountID(&id)},
			{
				Config: "# the account is no longer managed",
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(platformHubUsernamePasswordAccountAddress, plancheck.ResourceActionDestroy),
					betweenPlanAndApply(func() error { return deletePlatformHubAccount(octoClient, id) }),
				}},
			},
		},
	})
}

// Create, update and a no-op re-plan round-trip, and Octopus answers the password as
// {"HasValue": true, "NewValue": null} whatever is stored, so the state keeps the configured
// one. Names are unique across the whole instance ignoring case, so a second account with the
// same name in another case is refused by Octopus.
func TestAccPlatformHubUsernamePasswordAccountRoundTrips(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	id := ""
	resource.Test(t, resource.TestCase{
		CheckDestroy:             testPlatformHubUsernamePasswordAccountCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: platformHubUsernamePasswordAccountHCL(name, `description = "one"`, `username = "firstuser"`),
				Check: resource.ComposeTestCheckFunc(
					savePlatformHubUsernamePasswordAccountID(&id),
					resource.TestCheckResourceAttr(platformHubUsernamePasswordAccountAddress, "username", "firstuser"),
					func(*terraform.State) error {
						document := platformHubAccountDocument(t, id, nil)
						if document["Username"] != "firstuser" {
							return fmt.Errorf("Octopus holds %v for the username", document["Username"])
						}
						password, ok := document["Password"].(map[string]any)
						if !ok || password["HasValue"] != true || password["NewValue"] != nil {
							return fmt.Errorf("Octopus holds %v for the password", document["Password"])
						}
						return nil
					}),
			},
			{
				Config: platformHubUsernamePasswordAccountHCL(name, `description = "two"`, `username = "seconduser"`, `password = "second-password"`),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(platformHubUsernamePasswordAccountAddress, plancheck.ResourceActionUpdate),
				}},
			},
			{
				Config: platformHubUsernamePasswordAccountHCL(name, `description = "two"`, `username = "seconduser"`, `password = "second-password"`),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(platformHubUsernamePasswordAccountAddress, plancheck.ResourceActionNoop),
				}},
			},
			{
				// A second account with the same name in another case is refused by
				// Octopus, because Platform Hub account names are unique ignoring case.
				Config: platformHubUsernamePasswordAccountHCL(name, `description = "two"`, `username = "seconduser"`, `password = "second-password"`) + `
resource "octopusdeploy_platform_hub_username_password_account" "duplicate" {
  name        = "` + strings.ToUpper(name) + `"
  description = "two"
  username    = "seconduser"
  password    = "second-password"
}`,
				ExpectError: regexp.MustCompile(`already\s+been\s+used`),
			},
		},
	})
}
