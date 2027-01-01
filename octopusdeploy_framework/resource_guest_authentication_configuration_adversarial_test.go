package octopusdeploy_framework

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/users"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/require"
)

func guestAuthenticationConfig(name, body string) string {
	return fmt.Sprintf("resource \"octopusdeploy_guest_authentication_configuration\" %q {\n%s\n}\n", name, body)
}

// testGuestAuthentication starts from guest login disabled, the state a fresh
// server is in, and puts the settings back as they were found.
func testGuestAuthentication(t *testing.T, steps ...resource.TestStep) {
	TestAccPreCheck(t)
	section := configurationSectionByName(t, "guest_authentication_configuration")
	before, err := readConfigurationSection(octoClient, section)
	require.NoError(t, err)
	t.Cleanup(func() {
		require.NoError(t, writeConfigurationSection(octoClient, section, before))
	})
	require.NoError(t, writeConfigurationSection(octoClient, section, map[string]any{"Id": section.ID, "IsEnabled": false}))
	resource.Test(t, resource.TestCase{ProtoV6ProviderFactories: ProtoV6ProviderFactories(), Steps: steps})
}

// testGuestUserActive checks the built-in guest user account the setting drives:
// enabling creates or enables it, disabling disables it.
func testGuestUserActive(want bool) resource.TestCheckFunc {
	return func(*terraform.State) error {
		user, err := users.GetByID(octoClient, "users-guest")
		if err != nil {
			return fmt.Errorf("reading the guest user: %w", err)
		}
		if user.IsActive != want {
			return fmt.Errorf("the guest user IsActive is %t, expected %t", user.IsActive, want)
		}
		return nil
	}
}

func TestAccGuestAuthenticationConfigurationLifecycle(t *testing.T) {
	parallelExclusive(t, "authentication")
	section := configurationSectionByName(t, "guest_authentication_configuration")
	testGuestAuthentication(t,
		resource.TestStep{
			Config: guestAuthenticationConfig("test", "is_enabled = true"),
			Check: resource.ComposeTestCheckFunc(
				resource.TestCheckResourceAttr("octopusdeploy_guest_authentication_configuration.test", "is_enabled", "true"),
				testConfigurationSectionAPI(section, map[string]string{"IsEnabled": "true"}),
				testGuestUserActive(true),
			),
		},
		resource.TestStep{
			ResourceName: "octopusdeploy_guest_authentication_configuration.test",
			ImportState:  true, ImportStateId: section.ID, ImportStateVerify: true,
		},
		resource.TestStep{
			Config: guestAuthenticationConfig("test", "is_enabled = false"),
			Check: resource.ComposeTestCheckFunc(
				testConfigurationSectionAPI(section, map[string]string{"IsEnabled": "false"}),
				testGuestUserActive(false),
			),
		},
	)
}

func TestAccGuestAuthenticationConfigurationEmptyConfig(t *testing.T) {
	parallelExclusive(t, "authentication")
	section := configurationSectionByName(t, "guest_authentication_configuration")
	testGuestAuthentication(t,
		resource.TestStep{
			Config: guestAuthenticationConfig("test", ""),
			Check: resource.ComposeTestCheckFunc(
				resource.TestCheckResourceAttr("octopusdeploy_guest_authentication_configuration.test", "is_enabled", "false"),
				testConfigurationSectionAPI(section, map[string]string{"IsEnabled": "false"}),
			),
		},
	)
}

func TestAccGuestAuthenticationConfigurationOmittedAfterEnable(t *testing.T) {
	parallelExclusive(t, "authentication")
	section := configurationSectionByName(t, "guest_authentication_configuration")
	testGuestAuthentication(t,
		resource.TestStep{Config: guestAuthenticationConfig("test", "is_enabled = true")},
		resource.TestStep{
			Config: guestAuthenticationConfig("test", ""),
			ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
				plancheck.ExpectResourceAction("octopusdeploy_guest_authentication_configuration.test", plancheck.ResourceActionNoop),
			}},
			Check: testConfigurationSectionAPI(section, map[string]string{"IsEnabled": "true"}),
		},
	)
}

func TestAccGuestAuthenticationConfigurationTwoResourcesDisagree(t *testing.T) {
	parallelExclusive(t, "authentication")
	testGuestAuthentication(t,
		resource.TestStep{
			Config:      guestAuthenticationConfig("a", "is_enabled = true") + guestAuthenticationConfig("b", "is_enabled = false"),
			PlanOnly:    true,
			ExpectError: regexp.MustCompile(`another\s+resource\s+gives\s+is_enabled\s+a\s+different\s+value`),
		},
	)
}

func TestAccGuestAuthenticationConfigurationImportWrongIDs(t *testing.T) {
	parallelExclusive(t, "authentication")
	for _, id := range []string{"authentication-guest ", "Authentication-Guest", "authentication", "authentication-usernamepassword"} {
		t.Run(fmt.Sprintf("id=%q", id), func(t *testing.T) {
			testGuestAuthentication(t,
				resource.TestStep{
					Config: guestAuthenticationConfig("test", "is_enabled = false"),
				},
				resource.TestStep{
					ResourceName: "octopusdeploy_guest_authentication_configuration.test",
					ImportState:  true, ImportStateId: id,
					ExpectError: regexp.MustCompile(`unexpected ID for Guest authentication`),
				},
			)
		})
	}
}

// An out-of-band flip must show as a plan, not be silently adopted: the
// refresh reads what Octopus holds and the next apply restores the config.
func TestAccGuestAuthenticationConfigurationOutOfBandChange(t *testing.T) {
	parallelExclusive(t, "authentication")
	section := configurationSectionByName(t, "guest_authentication_configuration")
	testGuestAuthentication(t,
		resource.TestStep{Config: guestAuthenticationConfig("test", "is_enabled = true")},
		resource.TestStep{
			PreConfig: func() {
				require.NoError(t, writeConfigurationSection(octoClient, section, map[string]any{"Id": section.ID, "IsEnabled": false}))
			},
			Config: guestAuthenticationConfig("test", "is_enabled = true"),
			ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
				plancheck.ExpectResourceAction("octopusdeploy_guest_authentication_configuration.test", plancheck.ResourceActionUpdate),
			}},
			Check: resource.ComposeTestCheckFunc(
				testConfigurationSectionAPI(section, map[string]string{"IsEnabled": "true"}),
				testGuestUserActive(true),
			),
		},
	)
}

// The Users API can rename the guest account, but never back to `guest`,
// which is reserved. The renamed account is orphaned: disabling guest login
// no longer disables it, and re-enabling is refused while it exists, because
// the new account takes the id `users-guest` the orphaned one holds.
func TestAccGuestAuthenticationConfigurationRenamingOrphansTheAccount(t *testing.T) {
	parallelExclusive(t, "authentication")
	TestAccPreCheck(t)
	section := configurationSectionByName(t, "guest_authentication_configuration")
	before, err := readConfigurationSection(octoClient, section)
	require.NoError(t, err)
	require.NoError(t, writeConfigurationSection(octoClient, section, map[string]any{"Id": section.ID, "IsEnabled": false}))
	t.Cleanup(func() {
		// An orphaned renamed account blocks the re-enable, so remove it first.
		if user, err := users.GetByID(octoClient, "users-guest"); err == nil && user.Username != "guest" {
			require.NoError(t, octoClient.Users.DeleteByID(user.GetID()))
		}
		require.NoError(t, writeConfigurationSection(octoClient, section, before))
	})
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: guestAuthenticationConfig("test", "is_enabled = true"),
				Check:  testGuestUserActive(true),
			},
			{
				PreConfig: func() {
					user, err := users.GetByID(octoClient, "users-guest")
					require.NoError(t, err)
					user.Username = "guest-orphan-test"
					_, err = users.Update(octoClient, user)
					require.NoError(t, err)
				},
				Config: guestAuthenticationConfig("test", "is_enabled = false"),
				Check: func(*terraform.State) error {
					user, err := users.GetByID(octoClient, "users-guest")
					if err != nil {
						return fmt.Errorf("reading the orphaned account: %w", err)
					}
					if user.Username != "guest-orphan-test" || !user.IsActive {
						return fmt.Errorf("expected the renamed account to still exist and be active, got %q active=%t", user.Username, user.IsActive)
					}
					return nil
				},
			},
			{
				Config:      guestAuthenticationConfig("test", "is_enabled = true"),
				ExpectError: regexp.MustCompile(`duplicate key|PRIMARY KEY`),
			},
		},
	})
}

// Deleting the guest user through the Users API is allowed, and leaves the
// setting enabled while the sign-in is broken: the login is refused and the
// well-known API key stops working. Writing the setting again recreates the
// account, so the next apply of a configuration that keeps it on heals the
// server rather than reporting a difference.
func TestAccGuestAuthenticationConfigurationRecreatesADeletedGuestUser(t *testing.T) {
	parallelExclusive(t, "authentication")
	section := configurationSectionByName(t, "guest_authentication_configuration")
	testGuestAuthentication(t,
		resource.TestStep{
			Config: guestAuthenticationConfig("test", "is_enabled = true"),
			Check:  testGuestUserActive(true),
		},
		resource.TestStep{
			PreConfig: func() {
				require.NoError(t, octoClient.Users.DeleteByID("users-guest"))
			},
			Config: guestAuthenticationConfig("test", "is_enabled = false"),
			Check: resource.ComposeTestCheckFunc(
				testConfigurationSectionAPI(section, map[string]string{"IsEnabled": "false"}),
				func(*terraform.State) error {
					if _, err := users.GetByID(octoClient, "users-guest"); err == nil {
						return fmt.Errorf("the guest user should be gone, but it reads back")
					}
					return nil
				},
			),
		},
		resource.TestStep{
			Config: guestAuthenticationConfig("test", "is_enabled = true"),
			Check: resource.ComposeTestCheckFunc(
				testConfigurationSectionAPI(section, map[string]string{"IsEnabled": "true"}),
				testGuestUserActive(true),
			),
		},
	)
}
