package octopusdeploy_framework

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/stretchr/testify/require"
)

func usernamePasswordConfig(name, body string) string {
	return fmt.Sprintf("resource \"octopusdeploy_username_password_authentication_configuration\" %q {\n%s\n}\n", name, body)
}

func testUsernamePassword(t *testing.T, steps ...resource.TestStep) {
	TestAccPreCheck(t)
	section := configurationSectionByName(t, "username_password_authentication_configuration")
	before, err := readConfigurationSection(octoClient, section)
	require.NoError(t, err)
	t.Cleanup(func() {
		require.NoError(t, writeConfigurationSection(octoClient, section, before))
	})
	require.NoError(t, writeConfigurationSection(octoClient, section, map[string]any{"Id": section.ID, "IsEnabled": true}))
	resource.Test(t, resource.TestCase{ProtoV6ProviderFactories: ProtoV6ProviderFactories(), Steps: steps})
}

func TestAccUsernamePasswordAuthenticationConfigurationLifecycle(t *testing.T) {
	parallelExclusive(t, "authentication")
	section := configurationSectionByName(t, "username_password_authentication_configuration")
	testUsernamePassword(t,
		resource.TestStep{
			Config: usernamePasswordConfig("test", "is_enabled = false"),
			Check: resource.ComposeTestCheckFunc(
				resource.TestCheckResourceAttr("octopusdeploy_username_password_authentication_configuration.test", "is_enabled", "false"),
				testConfigurationSectionAPI(section, map[string]string{"IsEnabled": "false"}),
			),
		},
		resource.TestStep{
			ResourceName: "octopusdeploy_username_password_authentication_configuration.test",
			ImportState:  true, ImportStateId: section.ID, ImportStateVerify: true,
		},
		resource.TestStep{
			Config: usernamePasswordConfig("test", "is_enabled = true"),
			Check:  testConfigurationSectionAPI(section, map[string]string{"IsEnabled": "true"}),
		},
	)
}

func TestAccUsernamePasswordAuthenticationConfigurationEmptyConfig(t *testing.T) {
	parallelExclusive(t, "authentication")
	section := configurationSectionByName(t, "username_password_authentication_configuration")
	testUsernamePassword(t,
		resource.TestStep{
			Config: usernamePasswordConfig("test", ""),
			Check: resource.ComposeTestCheckFunc(
				resource.TestCheckResourceAttr("octopusdeploy_username_password_authentication_configuration.test", "is_enabled", "true"),
				testConfigurationSectionAPI(section, map[string]string{"IsEnabled": "true"}),
			),
		},
	)
}

func TestAccUsernamePasswordAuthenticationConfigurationOmittedAfterDisable(t *testing.T) {
	parallelExclusive(t, "authentication")
	section := configurationSectionByName(t, "username_password_authentication_configuration")
	testUsernamePassword(t,
		resource.TestStep{Config: usernamePasswordConfig("test", "is_enabled = false")},
		resource.TestStep{
			Config: usernamePasswordConfig("test", ""),
			ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
				plancheck.ExpectResourceAction("octopusdeploy_username_password_authentication_configuration.test", plancheck.ResourceActionNoop),
			}},
			Check: testConfigurationSectionAPI(section, map[string]string{"IsEnabled": "false"}),
		},
	)
}

func TestAccUsernamePasswordAuthenticationConfigurationTwoResourcesDisagree(t *testing.T) {
	parallelExclusive(t, "authentication")
	testUsernamePassword(t,
		resource.TestStep{
			Config:      usernamePasswordConfig("a", "is_enabled = true") + usernamePasswordConfig("b", "is_enabled = false"),
			PlanOnly:    true,
			ExpectError: regexp.MustCompile(`another\s+resource\s+gives\s+is_enabled\s+a\s+different\s+value`),
		},
	)
}

func TestAccUsernamePasswordAuthenticationConfigurationImportWrongIDs(t *testing.T) {
	parallelExclusive(t, "authentication")
	for _, id := range []string{"authentication-usernamepassword ", "Authentication-UsernamePassword", "authentication", "authentication-guest"} {
		t.Run(fmt.Sprintf("id=%q", id), func(t *testing.T) {
			testUsernamePassword(t,
				resource.TestStep{
					Config: usernamePasswordConfig("test", "is_enabled = true"),
				},
				resource.TestStep{
					ResourceName: "octopusdeploy_username_password_authentication_configuration.test",
					ImportState:  true, ImportStateId: id,
					ExpectError: regexp.MustCompile(`unexpected ID for Username and password authentication`),
				},
			)
		})
	}
}

// An out-of-band flip must show as a plan, not be silently adopted: the
// refresh reads what Octopus holds and the next apply restores the config.
func TestAccUsernamePasswordAuthenticationConfigurationOutOfBandChange(t *testing.T) {
	parallelExclusive(t, "authentication")
	section := configurationSectionByName(t, "username_password_authentication_configuration")
	testUsernamePassword(t,
		resource.TestStep{Config: usernamePasswordConfig("test", "is_enabled = false")},
		resource.TestStep{
			PreConfig: func() {
				require.NoError(t, writeConfigurationSection(octoClient, section, map[string]any{"Id": section.ID, "IsEnabled": true}))
			},
			Config: usernamePasswordConfig("test", "is_enabled = false"),
			ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
				plancheck.ExpectResourceAction("octopusdeploy_username_password_authentication_configuration.test", plancheck.ResourceActionUpdate),
			}},
			Check: testConfigurationSectionAPI(section, map[string]string{"IsEnabled": "false"}),
		},
	)
}
