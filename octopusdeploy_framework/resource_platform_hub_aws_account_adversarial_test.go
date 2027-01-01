package octopusdeploy_framework

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/platformhubaccounts"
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

const platformHubAwsAccountAddress = "octopusdeploy_platform_hub_aws_account.test"

// platformHubAwsAccountHCL describes an account. The attributes are HCL lines; access_key and secret_key default to
// documented examples and are replaced when an attribute names them.
func platformHubAwsAccountHCL(name string, attributes ...string) string {
	accessKey := `"AKIAIOSFODNN7EXAMPLE"`
	secretKey := `"wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY"`
	lines := make([]string, 0, len(attributes)+1)
	for _, attribute := range attributes {
		key, value, found := strings.Cut(attribute, "=")
		switch {
		case found && strings.TrimSpace(key) == "access_key":
			accessKey = strings.TrimSpace(value)
		case found && strings.TrimSpace(key) == "secret_key":
			secretKey = strings.TrimSpace(value)
		default:
			lines = append(lines, attribute)
		}
	}
	return fmt.Sprintf(`
resource "octopusdeploy_platform_hub_aws_account" "test" {
  name       = %[1]q
  access_key = %[2]s
  secret_key = %[3]s
  %[4]s
}
`, name, accessKey, secretKey, strings.Join(lines, "\n  "))
}

// platformHubAccountDocument reads and optionally rewrites a Platform Hub account as Octopus stores it, without the
// client's account types. Platform Hub accounts are system-scoped, so the path holds no space.
func platformHubAccountDocument(t *testing.T, id string, change func(map[string]any)) map[string]any {
	t.Helper()
	path := fmt.Sprintf("/api/platformhub/accounts/%s", id)
	send := func(method string, body io.Reader) map[string]any {
		request, err := http.NewRequest(method, path, body)
		require.NoError(t, err)
		response, err := octoClient.HttpSession().DoRawRequest(request)
		require.NoError(t, err)
		defer response.Body.Close()
		content, err := io.ReadAll(response.Body)
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, response.StatusCode, string(content))
		document := map[string]any{}
		require.NoError(t, json.Unmarshal(content, &document))
		return document
	}
	document := send(http.MethodGet, nil)
	if change == nil {
		return document
	}
	change(document)
	body, err := json.Marshal(document)
	require.NoError(t, err)
	return send(http.MethodPut, strings.NewReader(string(body)))
}

func savePlatformHubAwsAccountID(id *string) resource.TestCheckFunc {
	return resource.TestCheckResourceAttrWith(platformHubAwsAccountAddress, "id", func(value string) error {
		*id = value
		return nil
	})
}

// Octopus trims the name, the access key and the description as it stores them and answers the trimmed value, refuses a
// blank name or access key, a name over 200 characters and "all" in any case, and stores a text that is a date and time
// in another form. Every one of those ended the apply with an error that named neither the attribute nor the reason, or
// left a change on every later plan. The plan now refuses them.
func TestAccPlatformHubAwsAccountRefusesWhatOctopusTrimsRefusesOrRewrites(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	steps := []resource.TestStep{
		{
			Config:      platformHubAwsAccountHCL(" " + name + " "),
			ExpectError: regexp.MustCompile(`Padded\s+AWS\s+Account\s+Name`),
		},
		{
			Config:      platformHubAwsAccountHCL("   "),
			ExpectError: regexp.MustCompile(`Blank\s+AWS\s+Account\s+Name`),
		},
		{
			Config:      platformHubAwsAccountHCL("all"),
			ExpectError: regexp.MustCompile(`Reserved\s+AWS\s+Account\s+Name`),
		},
		{
			Config:      platformHubAwsAccountHCL("ALL"),
			ExpectError: regexp.MustCompile(`Reserved\s+AWS\s+Account\s+Name`),
		},
		{
			Config:      platformHubAwsAccountHCL(strings.Repeat("a", 201)),
			ExpectError: regexp.MustCompile(`AWS\s+Account\s+Name\s+Too\s+Long`),
		},
		{
			Config:      platformHubAwsAccountHCL("2024-01-01T00:00:00"),
			ExpectError: regexp.MustCompile(`AWS\s+Account\s+Name\s+Looks\s+Like\s+a\s+Date`),
		},
		{
			Config:      platformHubAwsAccountHCL(name, `access_key = " AKIAIOSFODNN7EXAMPLE"`),
			ExpectError: regexp.MustCompile(`Padded\s+AWS\s+Account\s+Access\s+Key`),
		},
		{
			Config:      platformHubAwsAccountHCL(name, `access_key = "   "`),
			ExpectError: regexp.MustCompile(`Blank\s+AWS\s+Account\s+Access\s+Key`),
		},
		{
			Config:      platformHubAwsAccountHCL(name, `access_key = "2024-01-01T00:00:00"`),
			ExpectError: regexp.MustCompile(`AWS\s+Account\s+Access\s+Key\s+Looks\s+Like\s+a\s+Date`),
		},
		{
			Config:      platformHubAwsAccountHCL(name, `description = " padded "`),
			ExpectError: regexp.MustCompile(`Padded\s+AWS\s+Account\s+Description`),
		},
		{
			Config:      platformHubAwsAccountHCL(name, fmt.Sprintf(`description = "%s"`, strings.Repeat("a", 10241))),
			ExpectError: regexp.MustCompile(`AWS\s+Account\s+Description\s+Too\s+Long`),
		},
		{
			Config:      platformHubAwsAccountHCL(name, `description = "2024-01-01T00:00:00"`),
			ExpectError: regexp.MustCompile(`AWS\s+Account\s+Description\s+Looks\s+Like\s+a\s+Date`),
		},
		{
			Config:      platformHubAwsAccountHCL(name, `secret_key = "   "`),
			ExpectError: regexp.MustCompile(`Blank\s+AWS\s+Account\s+Secret\s+Key`),
		},
		{
			Config:      platformHubAwsAccountHCL(name, `secret_key = "2024-01-01T00:00:00"`),
			ExpectError: regexp.MustCompile(`AWS\s+Account\s+Secret\s+Key\s+Looks\s+Like\s+a\s+Date`),
		},
		// An invalid configuration must not be the last one: the final destroy uses the last configuration.
		{Config: "# every refused value above is refused while planning, so nothing was created"},
	}

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testPlatformHubAwsAccountCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps:                    steps,
	})
}

// Octopus stores a secret of only white space and answers nothing about it, and it stores a secret with white space
// around it exactly as written, so requests signed with it are refused. The plan refuses the first and warns about the
// second. The test framework cannot check warnings, so the validators run directly, and the warning must not print the
// secret: Terraform prints the line of the configuration for a diagnostic with a path.
func TestPlatformHubAwsAccountSecretWarningDoesNotShowTheSecret(t *testing.T) {
	attribute := schemas.PlatformHubAwsAccountSchema{}.GetResourceSchema().Attributes["secret_key"].(resourceSchema.StringAttribute)
	for value, warnings := range map[string]int{" wJalrXUtnFEMI ": 1, "wJalrXUtnFEMI\n": 1, "wJalrXUtnFEMI": 0} {
		response := validator.StringResponse{}
		for _, check := range attribute.Validators {
			check.ValidateString(context.Background(), validator.StringRequest{Path: path.Root("secret_key"), ConfigValue: types.StringValue(value)}, &response)
		}
		require.False(t, response.Diagnostics.HasError())
		require.Equal(t, warnings, response.Diagnostics.WarningsCount())
		for _, warning := range response.Diagnostics {
			_, hasPath := warning.(diag.DiagnosticWithPath)
			require.False(t, hasPath)
			require.NotContains(t, warning.Summary()+warning.Detail(), "wJalrXUtnFEMI")
		}
	}
}

// The modify endpoint replaces the account details whole, and the client library does not model the Region Octopus
// stores with an AWS account, so every provider update used to clear it. The update now reads the account and sends the
// stored Region back.
func TestAccPlatformHubAwsAccountUpdateKeepsTheRegionItDoesNotName(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	id := ""
	config := func(description string) string {
		return platformHubAwsAccountHCL(name, fmt.Sprintf("description = %q", description))
	}
	holds := func(description string) resource.TestCheckFunc {
		return func(*terraform.State) error {
			document := platformHubAccountDocument(t, id, nil)
			if document["Region"] != "us-east-2" {
				return fmt.Errorf("Octopus holds %v for the Region after the update", document["Region"])
			}
			if document["Description"] != description {
				return fmt.Errorf("Octopus holds %v for the description after the update", document["Description"])
			}
			return nil
		}
	}

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testPlatformHubAwsAccountCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: config("one"),
				Check: resource.ComposeTestCheckFunc(savePlatformHubAwsAccountID(&id), func(*terraform.State) error {
					document := platformHubAccountDocument(t, id, nil)
					if document["Region"] != nil {
						return fmt.Errorf("Octopus holds a Region before the test set one: %v", document["Region"])
					}
					return nil
				}),
			},
			{
				// The Region is set in Octopus, where this provider cannot write it.
				PreConfig: func() {
					platformHubAccountDocument(t, id, func(document map[string]any) { document["Region"] = "us-east-2" })
				},
				Config: config("two"),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(platformHubAwsAccountAddress, plancheck.ResourceActionUpdate),
				}},
				Check: holds("two"),
			},
			{
				Config: config("three"),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(platformHubAwsAccountAddress, plancheck.ResourceActionUpdate),
				}},
				Check: holds("three"),
			},
			{
				Config: config("three"),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(platformHubAwsAccountAddress, plancheck.ResourceActionNoop),
				}},
			},
		},
	})
}

// The account was deleted in Octopus after the plan was made, and destroying it then failed with a 404. An account that
// is already gone is a successful delete.
func TestAccPlatformHubAwsAccountDeletedBetweenPlanAndApply(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	id := ""

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testPlatformHubAwsAccountCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: platformHubAwsAccountHCL(name, `description = "one"`),
				Check:  savePlatformHubAwsAccountID(&id),
			},
			{
				Config: "# the account is no longer managed",
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(platformHubAwsAccountAddress, plancheck.ResourceActionDestroy),
					betweenPlanAndApply(func() error {
						return platformhubaccounts.Delete(octoClient, id)
					}),
				}},
			},
		},
	})
}
