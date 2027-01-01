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

const platformHubAwsOIDCAccountAddress = "octopusdeploy_platform_hub_aws_openid_connect_account.test"

// platformHubAwsOIDCAccountHCL describes an account. The attributes are HCL lines; the role ARN
// defaults to a documented example and is replaced when an attribute names it.
func platformHubAwsOIDCAccountHCL(name string, attributes ...string) string {
	roleArn := `"arn:aws:iam::123456789012:role/test"`
	lines := []string{fmt.Sprintf("name = %q", name)}
	for _, attribute := range attributes {
		key, value, found := strings.Cut(attribute, "=")
		if found && strings.TrimSpace(key) == "role_arn" {
			roleArn = strings.TrimSpace(value)
			continue
		}
		lines = append(lines, attribute)
	}
	return fmt.Sprintf(`
resource "octopusdeploy_platform_hub_aws_openid_connect_account" "test" {
  %s
  role_arn = %s
}
`, strings.Join(lines, "\n  "), roleArn)
}

func savePlatformHubAwsOIDCAccountID(id *string) resource.TestCheckFunc {
	return resource.TestCheckResourceAttrWith(platformHubAwsOIDCAccountAddress, "id", func(value string) error {
		*id = value
		return nil
	})
}

// Octopus trims the name, the description, the role ARN and the session duration as it stores
// them and answers the trimmed value; it refuses a blank name, a name over 200 characters, "all"
// in any case, a blank role ARN, a description over 10240 characters, and a session duration that
// is not a whole number; and it stores a text that is a date and time in another form. Every one
// of those ended the apply with an error that named neither the attribute nor the reason, left a
// change on every later plan, or stored a value a deployment could not use. The plan now refuses
// them.
func TestAccPlatformHubAwsOpenIDConnectAccountRefusesWhatOctopusTrimsRefusesOrRewrites(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	steps := []resource.TestStep{
		{
			Config:      platformHubAwsOIDCAccountHCL(" " + name + " "),
			ExpectError: regexp.MustCompile(`Padded\s+AWS\s+OIDC\s+Account\s+Name`),
		},
		{
			Config:      platformHubAwsOIDCAccountHCL("   "),
			ExpectError: regexp.MustCompile(`Blank\s+AWS\s+OIDC\s+Account\s+Name`),
		},
		{
			Config:      platformHubAwsOIDCAccountHCL("all"),
			ExpectError: regexp.MustCompile(`Reserved\s+AWS\s+OIDC\s+Account\s+Name`),
		},
		{
			Config:      platformHubAwsOIDCAccountHCL("ALL"),
			ExpectError: regexp.MustCompile(`Reserved\s+AWS\s+OIDC\s+Account\s+Name`),
		},
		{
			Config:      platformHubAwsOIDCAccountHCL(strings.Repeat("a", 201)),
			ExpectError: regexp.MustCompile(`AWS\s+OIDC\s+Account\s+Name\s+Too\s+Long`),
		},
		{
			Config:      platformHubAwsOIDCAccountHCL("2024-01-01T00:00:00"),
			ExpectError: regexp.MustCompile(`AWS\s+OIDC\s+Account\s+Name\s+Looks\s+Like\s+a\s+Date`),
		},
		{
			Config:      platformHubAwsOIDCAccountHCL(name, `description = " padded "`),
			ExpectError: regexp.MustCompile(`Padded\s+AWS\s+OIDC\s+Account\s+Description`),
		},
		{
			Config:      platformHubAwsOIDCAccountHCL(name, fmt.Sprintf(`description = "%s"`, strings.Repeat("a", 10241))),
			ExpectError: regexp.MustCompile(`AWS\s+OIDC\s+Account\s+Description\s+Too\s+Long`),
		},
		{
			Config:      platformHubAwsOIDCAccountHCL(name, `description = "2024-01-01T00:00:00"`),
			ExpectError: regexp.MustCompile(`AWS\s+OIDC\s+Account\s+Description\s+Looks\s+Like\s+a\s+Date`),
		},
		{
			Config:      platformHubAwsOIDCAccountHCL(name, `role_arn = "   "`),
			ExpectError: regexp.MustCompile(`Blank\s+AWS\s+OIDC\s+Account\s+Role\s+ARN`),
		},
		{
			Config:      platformHubAwsOIDCAccountHCL(name, `role_arn = " arn:aws:iam::123456789012:role/test "`),
			ExpectError: regexp.MustCompile(`Padded\s+AWS\s+OIDC\s+Account\s+Role\s+ARN`),
		},
		{
			Config:      platformHubAwsOIDCAccountHCL(name, `role_arn = "2024-01-01T00:00:00"`),
			ExpectError: regexp.MustCompile(`AWS\s+OIDC\s+Account\s+Role\s+ARN\s+Looks\s+Like\s+a\s+Date`),
		},
		{
			Config:      platformHubAwsOIDCAccountHCL(name, `session_duration = ""`),
			ExpectError: regexp.MustCompile(`Blank\s+AWS\s+OIDC\s+Account\s+Session\s+Duration`),
		},
		{
			Config:      platformHubAwsOIDCAccountHCL(name, `session_duration = " 3600 "`),
			ExpectError: regexp.MustCompile(`Padded\s+AWS\s+OIDC\s+Account\s+Session\s+Duration`),
		},
		{
			Config:      platformHubAwsOIDCAccountHCL(name, `session_duration = "abc"`),
			ExpectError: regexp.MustCompile(`Invalid\s+AWS\s+OIDC\s+Account\s+Session\s+Duration`),
		},
		// An invalid configuration must not be the last one: the final destroy uses the last configuration.
		{Config: "# every refused value above is refused while planning, so nothing was created"},
	}

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testPlatformHubAwsOpenIDConnectAccountCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps:                    steps,
	})
}

// The modify endpoint replaces the account details whole, and the go-octopusdeploy
// platformhubaccounts package does not model the Region and the custom claims Octopus stores with
// an AWS OpenID Connect account, so every provider update used to clear them. The update now reads
// the account and sends the stored region and custom claims back, and reads the account back
// afterwards so the state holds what Octopus stored.
func TestAccPlatformHubAwsOpenIDConnectAccountUpdateKeepsTheRegionAndCustomClaimsItDoesNotName(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	id := ""
	config := func(description string) string {
		return platformHubAwsOIDCAccountHCL(name,
			`description = `+fmt.Sprintf("%q", description),
			`session_duration = "7200"`,
			`execution_subject_keys = ["space", "environment"]`)
	}
	holds := func(description string) resource.TestCheckFunc {
		return func(*terraform.State) error {
			document := platformHubAccountDocument(t, id, nil)
			if document["Region"] != "us-east-2" {
				return fmt.Errorf("Octopus holds %v for the Region after the update", document["Region"])
			}
			claims, ok := document["CustomClaims"].(map[string]any)
			if !ok || claims["foo"] != "bar" {
				return fmt.Errorf("Octopus holds %v for the CustomClaims after the update", document["CustomClaims"])
			}
			if document["SessionDuration"] != "7200" {
				return fmt.Errorf("Octopus holds %v for the SessionDuration after the update", document["SessionDuration"])
			}
			if document["Description"] != description {
				return fmt.Errorf("Octopus holds %v for the description after the update", document["Description"])
			}
			return nil
		}
	}

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testPlatformHubAwsOpenIDConnectAccountCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: config("one"),
				Check: resource.ComposeTestCheckFunc(savePlatformHubAwsOIDCAccountID(&id),
					resource.TestCheckResourceAttr(platformHubAwsOIDCAccountAddress, "session_duration", "7200"),
					func(*terraform.State) error {
						document := platformHubAccountDocument(t, id, nil)
						if document["Region"] != nil {
							return fmt.Errorf("Octopus holds a Region before the test set one: %v", document["Region"])
						}
						return nil
					}),
			},
			{
				// The Region and the custom claims are set in Octopus, where this provider
				// cannot write them.
				PreConfig: func() {
					platformHubAccountDocument(t, id, func(document map[string]any) {
						document["Region"] = "us-east-2"
						document["CustomClaims"] = map[string]any{"foo": "bar"}
					})
				},
				Config: config("two"),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(platformHubAwsOIDCAccountAddress, plancheck.ResourceActionUpdate),
				}},
				Check: holds("two"),
			},
			{
				Config: config("three"),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(platformHubAwsOIDCAccountAddress, plancheck.ResourceActionUpdate),
				}},
				Check: holds("three"),
			},
			{
				Config: config("three"),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(platformHubAwsOIDCAccountAddress, plancheck.ResourceActionNoop),
				}},
			},
		},
	})
}

// The account was deleted in Octopus after the plan was made, and destroying it then failed with a
// 404. An account that is already gone is a successful delete.
func TestAccPlatformHubAwsOpenIDConnectAccountDeletedBetweenPlanAndApply(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	id := ""

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testPlatformHubAwsOpenIDConnectAccountCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: platformHubAwsOIDCAccountHCL(name, `description = "one"`),
				Check:  savePlatformHubAwsOIDCAccountID(&id),
			},
			{
				Config: "# the account is no longer managed",
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(platformHubAwsOIDCAccountAddress, plancheck.ResourceActionDestroy),
					betweenPlanAndApply(func() error {
						return platformhubaccounts.Delete(octoClient, id)
					}),
				}},
			},
		},
	})
}

// A session duration and subject keys that are valid round-trip through a create and an update
// unchanged, and the plan is empty afterwards. The session duration is stored by Octopus as text
// and only parsed when it assumes the role, so the provider must send back what the configuration
// names rather than let Octopus substitute its own default.
func TestAccPlatformHubAwsOpenIDConnectAccountSessionDurationAndSubjectKeysRoundTrip(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testPlatformHubAwsOpenIDConnectAccountCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: platformHubAwsOIDCAccountHCL(name,
					`session_duration = "7200"`,
					`execution_subject_keys = ["space", "project-group"]`,
					`health_subject_keys = ["space", "target"]`,
					`account_test_subject_keys = ["space", "account"]`),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(platformHubAwsOIDCAccountAddress, "session_duration", "7200"),
					resource.TestCheckTypeSetElemAttr(platformHubAwsOIDCAccountAddress, "execution_subject_keys.*", "project-group"),
					resource.TestCheckTypeSetElemAttr(platformHubAwsOIDCAccountAddress, "health_subject_keys.*", "target"),
					resource.TestCheckTypeSetElemAttr(platformHubAwsOIDCAccountAddress, "account_test_subject_keys.*", "account"),
				),
			},
			{
				Config: platformHubAwsOIDCAccountHCL(name,
					`session_duration = "7200"`,
					`execution_subject_keys = ["space", "project-group"]`,
					`health_subject_keys = ["space", "target"]`,
					`account_test_subject_keys = ["space", "account"]`,
					`description = "added on the second apply"`),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(platformHubAwsOIDCAccountAddress, plancheck.ResourceActionUpdate),
				}},
				Check: resource.TestCheckResourceAttr(platformHubAwsOIDCAccountAddress, "session_duration", "7200"),
			},
			{
				Config: platformHubAwsOIDCAccountHCL(name,
					`session_duration = "7200"`,
					`execution_subject_keys = ["space", "project-group"]`,
					`health_subject_keys = ["space", "target"]`,
					`account_test_subject_keys = ["space", "account"]`,
					`description = "added on the second apply"`),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(platformHubAwsOIDCAccountAddress, plancheck.ResourceActionNoop),
				}},
			},
		},
	})
}
