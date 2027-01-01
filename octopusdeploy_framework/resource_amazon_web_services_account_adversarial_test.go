package octopusdeploy_framework

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/accounts"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	frameworkresource "github.com/hashicorp/terraform-plugin-framework/resource"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/require"
)

const awsAccountAddress = "octopusdeploy_aws_account.test"

// awsAccountHCL describes an account next to two environments and two tenants. The attributes are HCL.
func awsAccountHCL(name string, attributes ...string) string {
	return fmt.Sprintf(`
resource "octopusdeploy_environment" "test" {
  count = 2
  name  = "%[1]s ${count.index}"
}
resource "octopusdeploy_tenant" "test" {
  count = 2
  name  = "%[1]s ${count.index}"
}
resource "octopusdeploy_aws_account" "test" {
  depends_on = [octopusdeploy_environment.test, octopusdeploy_tenant.test]
  access_key = "AKIA"
  %[2]s
}
`, name, strings.Join(attributes, "\n  "))
}

func awsAccountTest(t *testing.T, steps ...resource.TestStep) {
	t.Helper()
	resource.Test(t, resource.TestCase{
		CheckDestroy:             testAmazonWebServicesAccountCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps:                    steps,
	})
}

func awsAccountAction(action plancheck.ResourceActionType, checks ...plancheck.PlanCheck) resource.ConfigPlanChecks {
	return resource.ConfigPlanChecks{PreApply: append([]plancheck.PlanCheck{plancheck.ExpectResourceAction(awsAccountAddress, action)}, checks...)}
}

func saveAwsAccountID(id *string) resource.TestCheckFunc {
	return resource.TestCheckResourceAttrWith(awsAccountAddress, "id", func(value string) error {
		*id = value
		return nil
	})
}

// An update of something else removed the tenants the configuration does not name. That also turned a Tenanted account
// into one for deployments without a tenant.
func TestAccAwsAccountUpdateKeepsTheTenantsItDoesNotName(t *testing.T) {
	t.Parallel()
	name, id := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha), ""
	account := fmt.Sprintf("name = %q\n secret_key = \"s\"", name)
	var tenants []any
	holds := func(mode string, count int) resource.TestCheckFunc {
		return func(*terraform.State) error {
			held := octopusDocument(t, "accounts/"+id, nil)
			if held["TenantedDeploymentParticipation"] != mode || len(held["TenantIds"].([]any)) != count {
				return fmt.Errorf("Octopus holds %v for %v", held["TenantedDeploymentParticipation"], held["TenantIds"])
			}
			tenants = held["TenantIds"].([]any)
			return nil
		}
	}
	awsAccountTest(t,
		resource.TestStep{
			Config: awsAccountHCL(name, account, `tenants = [octopusdeploy_tenant.test[0].id]`),
			Check:  resource.ComposeTestCheckFunc(saveAwsAccountID(&id), holds("Tenanted", 1)),
		},
		resource.TestStep{
			Config:           awsAccountHCL(name, account, `description = "one"`),
			ConfigPlanChecks: awsAccountAction(plancheck.ResourceActionUpdate),
			Check:            holds("Tenanted", 1),
		},
		// A tenant that is added after the plan stays too.
		resource.TestStep{
			Config: awsAccountHCL(name, account, `description = "two"`),
			ConfigPlanChecks: awsAccountAction(plancheck.ResourceActionUpdate, betweenPlanAndApply(func() error {
				other := octopusDocument(t, "tenants?partialName="+name, nil)["Items"].([]any)
				octopusDocument(t, "accounts/"+id, func(document map[string]any) {
					for _, tenant := range other {
						if tenantID := tenant.(map[string]any)["Id"]; tenantID != tenants[0] {
							document["TenantIds"] = append(document["TenantIds"].([]any), tenantID)
						}
					}
				})
				return nil
			})),
			Check: holds("Tenanted", 2),
		},
		// Naming the mode or an empty list removes them, and the plan says so.
		resource.TestStep{
			Config:           awsAccountHCL(name, account, `tenanted_deployment_participation = "Untenanted"`),
			ConfigPlanChecks: awsAccountAction(plancheck.ResourceActionUpdate),
			Check:            resource.ComposeTestCheckFunc(holds("Untenanted", 0), resource.TestCheckResourceAttr(awsAccountAddress, "tenants.#", "0")),
		},
	)
}

// Octopus trims the texts, ignores the case of IDs, and drops repeated ones. Each of these ended in an inconsistent
// result, with the account left in Octopus.
func TestAccAwsAccountKeepsTheConfiguredSpelling(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	config := awsAccountHCL(name,
		fmt.Sprintf("name = \"  %s \"\n secret_key = \"s\"", name),
		`description = "  text\n"`,
		`region = " us-east-2 "`,
		`space_id = "spaces-1"`,
		`environments = [lower(octopusdeploy_environment.test[1].id), octopusdeploy_environment.test[0].id, octopusdeploy_environment.test[1].id]`,
		`tenants = [lower(octopusdeploy_tenant.test[0].id), octopusdeploy_tenant.test[0].id]`,
	)
	config = strings.Replace(config, `"AKIA"`, `"AKIA\n"`, 1)
	empty := awsAccountHCL(name, fmt.Sprintf("name = %q\n secret_key = \"s\"", name), `region = ""`, `description = "  "`, `environments = []`, `tenants = []`)
	awsAccountTest(t,
		resource.TestStep{Config: config, Check: resource.TestCheckResourceAttr(awsAccountAddress, "environments.#", "3")},
		resource.TestStep{Config: config, ConfigPlanChecks: awsAccountAction(plancheck.ResourceActionNoop)},
		resource.TestStep{Config: empty, Check: resource.TestCheckResourceAttr(awsAccountAddress, "region", "")},
		resource.TestStep{Config: empty, ConfigPlanChecks: awsAccountAction(plancheck.ResourceActionNoop)},
	)
}

func TestAccAwsAccountRefusesValuesWhilePlanning(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	named := fmt.Sprintf("name = %q", name)
	var steps []resource.TestStep
	for _, refused := range []struct{ message, attributes string }{
		{"must not be blank", "name = \"  \"\n secret_key = \"s\""},
		{"none of", "name = \"All\"\n secret_key = \"s\""},
		{"at most 200", fmt.Sprintf("name = %q\n secret_key = \"s\"", strings.Repeat("x", 201))},
		{"must not be blank", named + "\n secret_key = \" \""},
		{"must not be blank", named + "\n secret_key = \"s\"\n space_id = \"\""},
		{"null elements", named + "\n secret_key = \"s\"\n environments = [null]"},
		{"must not be blank", named + "\n secret_key = \"s\"\n tenant_tags = [\"\"]"},
		{"needs tenants", named + "\n secret_key = \"s\"\n tenanted_deployment_participation = \"Tenanted\""},
		{"cannot have tenants", named + "\n secret_key = \"s\"\n tenanted_deployment_participation = \"Untenanted\"\n tenants = [\"Tenants-1\"]"},
	} {
		steps = append(steps, resource.TestStep{Config: awsAccountHCL(name, refused.attributes), PlanOnly: true, ExpectError: regexp.MustCompile(refused.message)})
	}
	awsAccountTest(t, append(steps, resource.TestStep{Config: awsAccountHCL(name, named, `secret_key = "s"`)})...)
}

// A changed space_id was sent as an update, which Octopus refuses each time. An account in another space could not be imported.
func TestAccAwsAccountMovesToAnotherSpace(t *testing.T) {
	t.Parallel()
	space := NewTestSpace(t)
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	account := fmt.Sprintf("name = %q\n secret_key = \"s\"", name)
	moved := awsAccountHCL(name, account, fmt.Sprintf("space_id = %q\n tenants = []", space.ID))
	awsAccountTest(t,
		resource.TestStep{Config: awsAccountHCL(name, account, `tenants = [octopusdeploy_tenant.test[0].id]`)},
		resource.TestStep{
			Config:      awsAccountHCL(name, account, fmt.Sprintf("space_id = %q", space.ID)),
			ExpectError: regexp.MustCompile("would lose the limits"),
		},
		resource.TestStep{
			Config:           moved,
			ConfigPlanChecks: awsAccountAction(plancheck.ResourceActionReplace),
			Check:            resource.TestCheckResourceAttr(awsAccountAddress, "space_id", space.ID),
		},
		resource.TestStep{
			Config:                  moved,
			ResourceName:            awsAccountAddress,
			ImportState:             true,
			ImportStateVerify:       true,
			ImportStateVerifyIgnore: []string{"secret_key"},
			ImportStateIdFunc: func(state *terraform.State) (string, error) {
				return space.ID + ":" + state.RootModule().Resources[awsAccountAddress].Primary.ID, nil
			},
		},
	)
}

// The state has no secret after an import. With ignore_changes, each update then asked Octopus to remove it, which it refuses.
func TestAccAwsAccountImportedWithoutItsSecretCanBeUpdated(t *testing.T) {
	t.Parallel()
	name, id := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha), ""
	config := func(description string) string {
		return fmt.Sprintf(`
resource "octopusdeploy_aws_account" "test" {
  name        = %q
  access_key  = "AKIA"
  secret_key  = "placeholder"
  description = %q
  lifecycle { ignore_changes = [secret_key] }
}`, name, description)
	}
	awsAccountTest(t,
		resource.TestStep{
			PreConfig: func() {
				account, err := accounts.NewAmazonWebServicesAccount(name, "AKIA", core.NewSensitiveValue("secret"))
				require.NoError(t, err)
				created, err := accounts.Add(octoClient, account)
				require.NoError(t, err)
				id = created.GetID()
			},
			Config:             config("one"),
			ResourceName:       awsAccountAddress,
			ImportState:        true,
			ImportStatePersist: true,
			ImportStateIdFunc:  func(*terraform.State) (string, error) { return id, nil },
		},
		resource.TestStep{
			Config:           config("two"),
			ConfigPlanChecks: awsAccountAction(plancheck.ResourceActionUpdate),
			Check:            resource.TestCheckResourceAttr(awsAccountAddress, "description", "two"),
		},
	)
}

func TestAccAwsAccountDeletedBeforeTheDestroy(t *testing.T) {
	t.Parallel()
	name, id := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha), ""
	awsAccountTest(t,
		resource.TestStep{
			Config: testAmazonWebServicesAccountMinimal("test", name, "AKIA", "s"),
			Check:  saveAwsAccountID(&id),
		},
		resource.TestStep{
			Config: fmt.Sprintf("resource \"octopusdeploy_environment\" \"other\" {\n name = %q\n}", name),
			ConfigPlanChecks: awsAccountAction(plancheck.ResourceActionDestroy, betweenPlanAndApply(func() error {
				return accounts.DeleteByID(octoClient, octoClient.GetSpaceID(), id)
			})),
		},
	)
}

// An empty list of environments opens the account, so the plan has to say so. The test framework cannot check warnings.
func TestAwsAccountWarnsWhenItLosesItsEnvironments(t *testing.T) {
	ctx := context.Background()
	schema := schemas.AmazonWebServicesAccountSchema{}.GetResourceSchema()
	objectType := schema.Type().TerraformType(ctx).(tftypes.Object)
	list := func(values ...string) tftypes.Value {
		elements := make([]tftypes.Value, 0, len(values))
		for _, value := range values {
			elements = append(elements, tftypes.NewValue(tftypes.String, value))
		}
		return tftypes.NewValue(tftypes.List{ElementType: tftypes.String}, elements)
	}
	account := func(environments tftypes.Value) tftypes.Value {
		values := map[string]tftypes.Value{}
		for attribute, attributeType := range objectType.AttributeTypes {
			values[attribute] = tftypes.NewValue(attributeType, nil)
		}
		for attribute, value := range map[string]string{"id": "Accounts-1", "space_id": "Spaces-1", "tenanted_deployment_participation": "Untenanted"} {
			values[attribute] = tftypes.NewValue(tftypes.String, value)
		}
		values["environments"] = environments
		return tftypes.NewValue(objectType, values)
	}
	null := tftypes.NewValue(tftypes.List{ElementType: tftypes.String}, nil)
	unknown := tftypes.NewValue(tftypes.List{ElementType: tftypes.String}, tftypes.UnknownValue)

	for _, test := range []struct {
		held, planned tftypes.Value
		warns         bool
	}{
		{list("Environments-1"), list(), true},
		{list("Environments-1"), null, true},
		{list("Environments-1"), list("Environments-2"), false},
		{list("Environments-1"), unknown, false},
		{list(), null, false},
	} {
		plan := tfsdk.Plan{Raw: account(test.planned), Schema: schema}
		response := frameworkresource.ModifyPlanResponse{Plan: plan}
		(&amazonWebServicesAccountResource{}).ModifyPlan(ctx, frameworkresource.ModifyPlanRequest{
			Config: tfsdk.Config{Raw: account(test.planned), Schema: schema},
			Plan:   plan,
			State:  tfsdk.State{Raw: account(test.held), Schema: schema},
		}, &response)
		require.Empty(t, response.Diagnostics.Errors())
		require.Equal(t, test.warns, response.Diagnostics.WarningsCount() > 0, "%v -> %v", test.held, test.planned)
	}
}

// Terraform prints the line of the configuration for a diagnostic with a path, and that line can hold the secret.
func TestAwsAccountSecretWarningDoesNotShowTheSecret(t *testing.T) {
	attribute := schemas.AmazonWebServicesAccountSchema{}.GetResourceSchema().Attributes["secret_key"].(resourceSchema.StringAttribute)
	for value, warnings := range map[string]int{"hidden\n": 1, " hidden": 1, "hidden": 0} {
		response := validator.StringResponse{}
		for _, check := range attribute.Validators {
			check.ValidateString(context.Background(), validator.StringRequest{Path: path.Root("secret_key"), ConfigValue: types.StringValue(value)}, &response)
		}
		require.False(t, response.Diagnostics.HasError())
		require.Equal(t, warnings, response.Diagnostics.WarningsCount())
		for _, warning := range response.Diagnostics {
			_, hasPath := warning.(diag.DiagnosticWithPath)
			require.False(t, hasPath)
			require.NotContains(t, warning.Summary()+warning.Detail(), "hidden")
		}
	}
}

func TestAccountTenantedMode(t *testing.T) {
	either, tenanted, untenanted := core.TenantedDeploymentModeTenantedOrUntenanted, core.TenantedDeploymentModeTenanted, core.TenantedDeploymentModeUntenanted
	got := []core.TenantedDeploymentMode{
		accountTenantedMode(either, true), accountTenantedMode(either, false),
		accountTenantedMode(tenanted, true), accountTenantedMode(tenanted, false),
		accountTenantedMode(untenanted, true), accountTenantedMode(untenanted, false),
	}
	require.Equal(t, []core.TenantedDeploymentMode{either, either, tenanted, untenanted, tenanted, untenanted}, got)
}
