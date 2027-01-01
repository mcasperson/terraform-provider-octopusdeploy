package octopusdeploy_framework

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/accounts"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal/errors"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	frameworkresource "github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/require"
)

const gcpOpenIDConnectAccountResourceName = "octopusdeploy_gcp_openid_connect_account.test"

// gcpOpenIDConnectAccountHCL describes an account next to an environment and a tenant. The attributes are HCL.
func gcpOpenIDConnectAccountHCL(name string, attributes ...string) string {
	return gcpOpenIDConnectAccountHCLWith(name, strconv.Quote(name), `"octopus-deploy"`, attributes...)
}

// gcpOpenIDConnectAccountHCLWith lets a test replace the name and the audience with HCL of its own,
// to write values that are only known during the apply or that the plan has to refuse.
func gcpOpenIDConnectAccountHCLWith(name, nameHCL, audienceHCL string, attributes ...string) string {
	return fmt.Sprintf(`
resource "octopusdeploy_environment" "test" {
  name = %[1]q
}
resource "octopusdeploy_tenant" "test" {
  name = %[1]q
}
resource "octopusdeploy_gcp_openid_connect_account" "test" {
  depends_on = [octopusdeploy_environment.test, octopusdeploy_tenant.test]
  name       = %[2]s
  audience   = %[3]s
  %[4]s
}
`, name, nameHCL, audienceHCL, strings.Join(attributes, "\n  "))
}

func gcpOpenIDConnectAccountTest(t *testing.T, steps ...resource.TestStep) {
	t.Helper()
	resource.Test(t, resource.TestCase{
		CheckDestroy:             testAccGcpOpenIDConnectAccountCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps:                    steps,
	})
}

func gcpOpenIDConnectAccountAction(action plancheck.ResourceActionType, checks ...plancheck.PlanCheck) resource.ConfigPlanChecks {
	return resource.ConfigPlanChecks{PreApply: append([]plancheck.PlanCheck{plancheck.ExpectResourceAction(gcpOpenIDConnectAccountResourceName, action)}, checks...)}
}

func saveGcpOpenIDConnectAccountID(id *string) resource.TestCheckFunc {
	return resource.TestCheckResourceAttrWith(gcpOpenIDConnectAccountResourceName, "id", func(value string) error {
		*id = value
		return nil
	})
}

func testAccGcpOpenIDConnectAccountCheckDestroy(s *terraform.State) error {
	for _, rs := range s.RootModule().Resources {
		if rs.Type != "octopusdeploy_gcp_openid_connect_account" {
			continue
		}

		spaceID := rs.Primary.Attributes["space_id"]
		if spaceID == "" {
			spaceID = octoClient.GetSpaceID()
		}

		_, err := getGcpOpenIDConnectAccount(octoClient, spaceID, rs.Primary.ID)
		if err == nil {
			return fmt.Errorf("GCP OpenID Connect account (%s) still exists in space %s", rs.Primary.ID, spaceID)
		}
		if !errors.IsNotFound(err) {
			return fmt.Errorf("error retrieving GCP OpenID Connect account: %s", err)
		}
	}
	return nil
}

// limitGcpOpenIDConnectAccountInOctopus points an account at the tenant of the configuration and
// makes it tenanted, in Octopus only, the way an edit in the portal would.
func limitGcpOpenIDConnectAccountInOctopus(t *testing.T, name string, id string) {
	t.Helper()
	tenant := octopusDocument(t, "tenants?partialName="+name, nil)["Items"].([]any)[0].(map[string]any)["Id"]
	octopusDocument(t, "accounts/"+id, func(document map[string]any) {
		document["TenantIds"] = []any{tenant}
		document["TenantedDeploymentParticipation"] = "Tenanted"
	})
}

// An update wrote the limits of the plan, and so opened an account that was limited after it.
func TestAccGcpOpenIDConnectAccountUpdateKeepsUnnamedScope(t *testing.T) {
	t.Parallel()
	name, id := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha), ""
	holds := func(mode string, tenants int) resource.TestCheckFunc {
		return func(*terraform.State) error {
			held := octopusDocument(t, "accounts/"+id, nil)
			if held["TenantedDeploymentParticipation"] != mode || len(held["TenantIds"].([]any)) != tenants {
				return fmt.Errorf("Octopus holds %v and %v", held["TenantedDeploymentParticipation"], held["TenantIds"])
			}
			return nil
		}
	}
	gcpOpenIDConnectAccountTest(t,
		resource.TestStep{Config: gcpOpenIDConnectAccountHCL(name), Check: saveGcpOpenIDConnectAccountID(&id)},
		resource.TestStep{
			Config: gcpOpenIDConnectAccountHCL(name, `description = "one"`),
			ConfigPlanChecks: gcpOpenIDConnectAccountAction(plancheck.ResourceActionUpdate, betweenPlanAndApply(func() error {
				limitGcpOpenIDConnectAccountInOctopus(t, name, id)
				return nil
			})),
			Check: holds("Tenanted", 1),
		},
		// Naming the tenants without the mode removes them, and the mode follows.
		resource.TestStep{
			Config: gcpOpenIDConnectAccountHCL(name, `description = "one"`, `tenants = []`),
			Check:  holds("Untenanted", 0),
		},
	)
}

// A blank audience or name, a date-like text, a claim Octopus reads as JSON metadata or refuses
// with a server error, and the mode combinations Octopus rewrites or refuses all ended in an
// apply-time failure, or worse, in an account that does not hold what the configuration writes.
func TestAccGcpOpenIDConnectAccountRefusesWhilePlanning(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	named := strconv.Quote(name)
	var steps []resource.TestStep
	for _, refused := range [][2]string{
		{"must not be blank", gcpOpenIDConnectAccountHCLWith(name, named, `" "`)},
		{`looks like a\s+date`, gcpOpenIDConnectAccountHCLWith(name, named, `"2024-01-01T00:00:00Z"`)},
		{"must not be blank", gcpOpenIDConnectAccountHCLWith(name, `" "`, `"audience"`)},
		{"none of", gcpOpenIDConnectAccountHCLWith(name, `"All"`, `"audience"`)},
		{"more than 200", gcpOpenIDConnectAccountHCLWith(name, strconv.Quote(strings.Repeat("x", 201)), `"audience"`)},
		{"looks like a date", gcpOpenIDConnectAccountHCLWith(name, `"2024-01-01T00:00:00Z"`, `"audience"`)},
		{"looks like a date", gcpOpenIDConnectAccountHCL(name, `description = "2024-01-01T00:00:00Z"`)},
		{"more than 10240", gcpOpenIDConnectAccountHCL(name, fmt.Sprintf("description = %q", strings.Repeat("x", 10241)))},
		{"JSON format", gcpOpenIDConnectAccountHCL(name, `custom_claims = { "$id" = "team" }`)},
		{"namespace", gcpOpenIDConnectAccountHCL(name, `custom_claims = { "http://octopus.com/team" = "sre" }`)},
		{"namespace", gcpOpenIDConnectAccountHCL(name, `custom_claims = { "xhttps://octopus.com/team" = "sre" }`)},
		{"must not be blank", gcpOpenIDConnectAccountHCL(name, `custom_claims = { "" = "sre" }`)},
		{"date", gcpOpenIDConnectAccountHCL(name, `custom_claims = { team = "2024-01-01T00:00:00Z" }`)},
		{"needs tenants", gcpOpenIDConnectAccountHCL(name, `tenanted_deployment_participation = "Tenanted"`)},
		{"cannot have tenants", gcpOpenIDConnectAccountHCL(name, `tenanted_deployment_participation = "Untenanted"`, `tenants = [octopusdeploy_tenant.test.id]`)},
		{"must not be blank", gcpOpenIDConnectAccountHCL(name, `environments = [""]`)},
		{"must not be blank", gcpOpenIDConnectAccountHCL(name, `tenants = [""]`)},
		{"null elements", gcpOpenIDConnectAccountHCL(name, `environments = [null]`)},
		{"must not be blank", gcpOpenIDConnectAccountHCL(name, `space_id = " "`)},
	} {
		steps = append(steps, resource.TestStep{Config: refused[1], PlanOnly: true, ExpectError: regexp.MustCompile(refused[0])})
	}
	// A value that is only known during the apply is checked again then.
	steps = append(steps,
		resource.TestStep{
			Config:      gcpOpenIDConnectAccountHCLWith(name, named, "terraform_data.test.output") + "resource \"terraform_data\" \"test\" {\n  input = \" \"\n}\n",
			ExpectError: regexp.MustCompile("must not be blank"),
		},
		resource.TestStep{Config: gcpOpenIDConnectAccountHCL(name)},
	)
	gcpOpenIDConnectAccountTest(t, steps...)
}

// Octopus trims the texts, resolves the space without case and collapses repeated IDs. Each of
// these ended in an inconsistent result, with the account left in Octopus, or in a plan that
// never became empty.
func TestAccGcpOpenIDConnectAccountAcceptsOtherSpellings(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	lowered := strings.ToLower(octoClient.GetSpaceID())
	config := gcpOpenIDConnectAccountHCLWith(name, strconv.Quote(" "+name+" "), `" padded-audience "`,
		`description = "  padded description  "`,
		fmt.Sprintf("space_id = %q", lowered),
		`environments = [octopusdeploy_environment.test.id, octopusdeploy_environment.test.id]`,
	)
	gcpOpenIDConnectAccountTest(t,
		resource.TestStep{
			Config: config,
			Check: resource.ComposeTestCheckFunc(
				resource.TestCheckResourceAttr(gcpOpenIDConnectAccountResourceName, "name", " "+name+" "),
				resource.TestCheckResourceAttr(gcpOpenIDConnectAccountResourceName, "audience", " padded-audience "),
				resource.TestCheckResourceAttr(gcpOpenIDConnectAccountResourceName, "description", "  padded description  "),
				resource.TestCheckResourceAttr(gcpOpenIDConnectAccountResourceName, "space_id", lowered),
				resource.TestCheckResourceAttr(gcpOpenIDConnectAccountResourceName, "environments.#", "2"),
			),
		},
		// The next plan is empty: the state keeps the spelling the configuration wrote.
		resource.TestStep{Config: config},
	)
}

// The replacement in another space was created without the limits that only Octopus held,
// and an account in another space could not be imported.
func TestAccGcpOpenIDConnectAccountKeepsItsLimitsInAnotherSpace(t *testing.T) {
	t.Parallel()
	space := NewTestSpace(t)
	name, id := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha), ""
	moved := fmt.Sprintf("space_id = %q", space.ID)
	gcpOpenIDConnectAccountTest(t,
		resource.TestStep{Config: gcpOpenIDConnectAccountHCL(name), Check: saveGcpOpenIDConnectAccountID(&id)},
		resource.TestStep{
			PreConfig:   func() { limitGcpOpenIDConnectAccountInOctopus(t, name, id) },
			Config:      gcpOpenIDConnectAccountHCL(name, moved),
			ExpectError: regexp.MustCompile("would\\s+lose"),
		},
		resource.TestStep{
			Config:           gcpOpenIDConnectAccountHCL(name, moved, `tenants = []`, `tenant_tags = []`),
			ConfigPlanChecks: gcpOpenIDConnectAccountAction(plancheck.ResourceActionReplace),
			Check:            resource.ComposeTestCheckFunc(saveGcpOpenIDConnectAccountID(&id), resource.TestCheckResourceAttr(gcpOpenIDConnectAccountResourceName, "space_id", space.ID)),
		},
		resource.TestStep{
			ResourceName:      gcpOpenIDConnectAccountResourceName,
			ImportState:       true,
			ImportStateIdFunc: func(*terraform.State) (string, error) { return space.ID + ":" + id, nil },
			ImportStateVerify: true,
		},
	)
}

// A destroy of an account that Octopus no longer holds failed with its 404. The account is
// deleted in Octopus after the plan has read it and before the destroy is applied.
func TestAccGcpOpenIDConnectAccountDeletedBeforeTheDestroy(t *testing.T) {
	t.Parallel()
	name, id := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha), ""
	gcpOpenIDConnectAccountTest(t,
		resource.TestStep{Config: gcpOpenIDConnectAccountHCL(name), Check: saveGcpOpenIDConnectAccountID(&id)},
		resource.TestStep{
			Config: fmt.Sprintf("resource \"octopusdeploy_environment\" \"other\" {\n  name = %[1]q\n}\n", name+" other"),
			ConfigPlanChecks: gcpOpenIDConnectAccountAction(plancheck.ResourceActionDestroy, betweenPlanAndApply(func() error {
				return accounts.DeleteByID(octoClient, octoClient.GetSpaceID(), id)
			})),
		},
	)
}

// An empty list of environments opens the account, so the plan has to say so. The test framework
// cannot check warnings, so the plan is exercised directly.
func TestGcpOpenIDConnectAccountWarnsWhenItLosesItsEnvironments(t *testing.T) {
	ctx := context.Background()
	schema := schemas.GcpOpenIDConnectAccountSchema{}.GetResourceSchema()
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
		(&gcpOpenIDConnectAccountResource{}).ModifyPlan(ctx, frameworkresource.ModifyPlanRequest{
			Config: tfsdk.Config{Raw: account(test.planned), Schema: schema},
			Plan:   plan,
			State:  tfsdk.State{Raw: account(test.held), Schema: schema},
		}, &response)
		require.Empty(t, response.Diagnostics.Errors())
		require.Equal(t, test.warns, response.Diagnostics.WarningsCount() > 0, "%v -> %v", test.held, test.planned)
	}
}

// A subject key list whose valid keys Octopus leaves out - tenant and runbook for a deployment
// without a tenant, target during cloud target discovery - mints a token with an empty subject,
// which authorises more than the configuration suggests.
func TestGcpOpenIDConnectAccountWarnsAboutAnEmptySubject(t *testing.T) {
	ctx := context.Background()
	schema := schemas.GcpOpenIDConnectAccountSchema{}.GetResourceSchema()
	objectType := schema.Type().TerraformType(ctx).(tftypes.Object)
	list := func(values ...string) tftypes.Value {
		elements := make([]tftypes.Value, 0, len(values))
		for _, value := range values {
			elements = append(elements, tftypes.NewValue(tftypes.String, value))
		}
		return tftypes.NewValue(tftypes.List{ElementType: tftypes.String}, elements)
	}
	account := func(execution, health tftypes.Value) tftypes.Value {
		values := map[string]tftypes.Value{}
		for attribute, attributeType := range objectType.AttributeTypes {
			values[attribute] = tftypes.NewValue(attributeType, nil)
		}
		values["execution_subject_keys"] = execution
		values["health_subject_keys"] = health
		return tftypes.NewValue(objectType, values)
	}
	null := tftypes.NewValue(tftypes.List{ElementType: tftypes.String}, nil)

	for _, test := range []struct {
		execution, health tftypes.Value
		warnings          int
	}{
		{list("tenant"), null, 1},
		{list("runbook"), null, 1},
		{list("tenant", "runbook"), null, 1},
		{list("space", "tenant"), null, 0},
		{null, list("target"), 1},
		{null, list("space", "target"), 0},
		{null, null, 0},
		{null, list("bogus"), 0},
	} {
		plan := tfsdk.Plan{Raw: account(test.execution, test.health), Schema: schema}
		response := frameworkresource.ModifyPlanResponse{Plan: plan}
		(&gcpOpenIDConnectAccountResource{}).ModifyPlan(ctx, frameworkresource.ModifyPlanRequest{
			Config: tfsdk.Config{Raw: account(test.execution, test.health), Schema: schema},
			Plan:   plan,
		}, &response)
		require.Empty(t, response.Diagnostics.Errors())
		require.Equal(t, test.warnings, response.Diagnostics.WarningsCount(), "%v, %v", test.execution, test.health)
	}
}

// The update replaces the whole account, so the tenants, the tags and the mode the configuration
// leaves out are sent back as Octopus holds them now rather than as the old plan holds them.
func TestKeepUnnamedGcpOpenIDConnectAccount(t *testing.T) {
	current := &gcpOpenIDConnectAccount{
		TenantIDs:                       []string{"Tenants-1"},
		TenantTags:                      []string{"set/tag"},
		TenantedDeploymentParticipation: "Tenanted",
	}

	// The configuration leaves everything out: the request answers what Octopus holds.
	request := &gcpOpenIDConnectAccountRequest{}
	keepUnnamedGcpOpenIDConnectAccount(request, current, accountLimits{})
	require.Equal(t, []string{"Tenants-1"}, request.TenantIDs)
	require.Equal(t, []string{"set/tag"}, request.TenantTags)
	require.Equal(t, "Tenanted", request.TenantedDeploymentParticipation)

	// The configuration names the tenants: they stay as written, the tags are kept, and the mode
	// follows the members.
	request = &gcpOpenIDConnectAccountRequest{TenantIDs: []string{"Tenants-2"}}
	keepUnnamedGcpOpenIDConnectAccount(request, current, accountLimits{Tenants: types.ListValueMust(types.StringType, []attr.Value{types.StringValue("Tenants-2")})})
	require.Equal(t, []string{"Tenants-2"}, request.TenantIDs)
	require.Equal(t, []string{"set/tag"}, request.TenantTags)
	require.Equal(t, "Tenanted", request.TenantedDeploymentParticipation)

	// An Untenanted configuration drops the members it does not name and keeps the mode.
	request = &gcpOpenIDConnectAccountRequest{TenantedDeploymentParticipation: "Untenanted"}
	keepUnnamedGcpOpenIDConnectAccount(request, current, accountLimits{Mode: types.StringValue("Untenanted")})
	require.Empty(t, request.TenantIDs)
	require.Empty(t, request.TenantTags)
	require.Equal(t, "Untenanted", request.TenantedDeploymentParticipation)

	// No members anywhere: the mode Octopus forces is Untenanted.
	request = &gcpOpenIDConnectAccountRequest{}
	keepUnnamedGcpOpenIDConnectAccount(request, &gcpOpenIDConnectAccount{}, accountLimits{})
	require.Equal(t, "Untenanted", request.TenantedDeploymentParticipation)
}

// Octopus trims the texts, answers the space in its own case and keeps the scopes as sets that
// ignore case, so the read keeps the spelling of the state where Octopus holds the same value.
func TestFlattenGcpOpenIDConnectAccountKeepsConfiguredSpellings(t *testing.T) {
	account := &gcpOpenIDConnectAccount{
		ID:                              "Accounts-24",
		Name:                            "padded",
		Description:                     "desc",
		SpaceID:                         "Spaces-1",
		Slug:                            "padded",
		TenantedDeploymentParticipation: "Tenanted",
		EnvironmentIDs:                  []string{"Environments-1"},
		TenantIDs:                       []string{"Tenants-1"},
		TenantTags:                      []string{"TagSet/Tag"},
		AccountType:                     schemas.GcpOpenIDConnectAccountType,
		Audience:                        "audience",
		TokenLifetimeSeconds:            "3600",
	}
	model := schemas.GcpOpenIDConnectAccountResourceModel{
		SpaceID:     types.StringValue("spaces-1"),
		Name:        types.StringValue(" padded "),
		Description: types.StringValue(" desc "),
		Audience:    types.StringValue(" audience "),
		Environments: types.ListValueMust(types.StringType, []attr.Value{
			types.StringValue("environments-1"), types.StringValue("environments-1"),
		}),
		TenantTags: types.ListValueMust(types.StringType, []attr.Value{types.StringValue("tagset/tag")}),
	}

	require.False(t, flattenGcpOpenIDConnectAccount(account, &model).HasError())
	require.Equal(t, "spaces-1", model.SpaceID.ValueString())
	require.Equal(t, " padded ", model.Name.ValueString())
	require.Equal(t, " desc ", model.Description.ValueString())
	require.Equal(t, " audience ", model.Audience.ValueString())
	require.Len(t, model.Environments.Elements(), 2)
	require.Equal(t, "environments-1", model.Environments.Elements()[0].(types.String).ValueString())
	require.Equal(t, "tagset/tag", model.TenantTags.Elements()[0].(types.String).ValueString())
	// A collection the state never held answers what Octopus holds.
	require.Equal(t, []string{"Tenants-1"}, util.ExpandStringList(model.Tenants))
}
