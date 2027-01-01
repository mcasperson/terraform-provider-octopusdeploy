package octopusdeploy_framework

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/accounts"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/newclient"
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

const genericOidcAccountResourceName = "octopusdeploy_generic_oidc_account.test"

// genericOidcAccountHCL describes an account next to an environment and a tenant. The attributes are HCL.
func genericOidcAccountHCL(name string, attributes ...string) string {
	return genericOidcAccountHCLWith(name, strconv.Quote(name), `"octopus-deploy"`, attributes...)
}

// genericOidcAccountHCLWith lets a test replace the name and the audience with HCL of its own,
// to write values that are only known during the apply or that the plan has to refuse.
func genericOidcAccountHCLWith(name, nameHCL, audienceHCL string, attributes ...string) string {
	return fmt.Sprintf(`
resource "octopusdeploy_environment" "test" {
  name = %[1]q
}
resource "octopusdeploy_tenant" "test" {
  name = %[1]q
}
resource "octopusdeploy_generic_oidc_account" "test" {
  depends_on = [octopusdeploy_environment.test, octopusdeploy_tenant.test]
  name       = %[2]s
  audience   = %[3]s
  %[4]s
}
`, name, nameHCL, audienceHCL, strings.Join(attributes, "\n  "))
}

func genericOidcAccountTest(t *testing.T, steps ...resource.TestStep) {
	t.Helper()
	resource.Test(t, resource.TestCase{
		CheckDestroy:             testAccGenericOidcAccountCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps:                    steps,
	})
}

func genericOidcAccountAction(action plancheck.ResourceActionType, checks ...plancheck.PlanCheck) resource.ConfigPlanChecks {
	return resource.ConfigPlanChecks{PreApply: append([]plancheck.PlanCheck{plancheck.ExpectResourceAction(genericOidcAccountResourceName, action)}, checks...)}
}

func saveGenericOidcAccountID(id *string) resource.TestCheckFunc {
	return resource.TestCheckResourceAttrWith(genericOidcAccountResourceName, "id", func(value string) error {
		*id = value
		return nil
	})
}

func testAccGenericOidcAccountCheckDestroy(s *terraform.State) error {
	for _, rs := range s.RootModule().Resources {
		if rs.Type != "octopusdeploy_generic_oidc_account" {
			continue
		}

		spaceID := rs.Primary.Attributes["space_id"]
		if spaceID == "" {
			spaceID = octoClient.GetSpaceID()
		}

		_, err := getGenericOidcAccount(octoClient, spaceID, rs.Primary.ID)
		if err == nil {
			return fmt.Errorf("Generic OIDC account (%s) still exists in space %s", rs.Primary.ID, spaceID)
		}
		if !errors.IsNotFound(err) {
			return fmt.Errorf("error retrieving Generic OIDC account: %s", err)
		}
	}
	return nil
}

// limitGenericOidcAccountInOctopus points an account at the tenant of the configuration and
// makes it tenanted, in Octopus only, the way an edit in the portal would.
func limitGenericOidcAccountInOctopus(t *testing.T, name string, id string) {
	t.Helper()
	tenant := octopusDocument(t, "tenants?partialName="+name, nil)["Items"].([]any)[0].(map[string]any)["Id"]
	octopusDocument(t, "accounts/"+id, func(document map[string]any) {
		document["TenantIds"] = []any{tenant}
		document["TenantedDeploymentParticipation"] = "Tenanted"
	})
}

// The client of the provider did not model the health check and the account test subject keys,
// so every update wiped the keys Octopus held, and the update wrote the limits of the plan and
// so opened an account that was limited after it.
func TestAccGenericOidcAccountUpdateKeepsUnnamedScope(t *testing.T) {
	t.Parallel()
	name, id := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha), ""
	holds := func(mode string, tenants int) resource.TestCheckFunc {
		return func(*terraform.State) error {
			held := octopusDocument(t, "accounts/"+id, nil)
			if held["TenantedDeploymentParticipation"] != mode || len(held["TenantIds"].([]any)) != tenants {
				return fmt.Errorf("Octopus holds %v and %v", held["TenantedDeploymentParticipation"], held["TenantIds"])
			}
			// The subject keys the configuration names are sent with every update; the client
			// used to drop them, so every update wiped the keys Octopus held.
			keys, ok := held["HealthCheckSubjectKeys"].([]any)
			if !ok || len(keys) != 2 || keys[0] != "space" || keys[1] != "target" {
				return fmt.Errorf("Octopus holds health subject keys %v", held["HealthCheckSubjectKeys"])
			}
			accountTestKeys, ok := held["AccountTestSubjectKeys"].([]any)
			if !ok || len(accountTestKeys) != 1 || accountTestKeys[0] != "space" {
				return fmt.Errorf("Octopus holds account test subject keys %v", held["AccountTestSubjectKeys"])
			}
			return nil
		}
	}
	genericOidcAccountTest(t,
		resource.TestStep{
			Config: genericOidcAccountHCL(name, `health_subject_keys = ["space", "target"]`, `account_test_subject_keys = ["space"]`),
			Check:  saveGenericOidcAccountID(&id),
		},
		resource.TestStep{
			Config: genericOidcAccountHCL(name, `description = "one"`, `health_subject_keys = ["space", "target"]`, `account_test_subject_keys = ["space"]`),
			ConfigPlanChecks: genericOidcAccountAction(plancheck.ResourceActionUpdate, betweenPlanAndApply(func() error {
				limitGenericOidcAccountInOctopus(t, name, id)
				return nil
			})),
			Check: holds("Tenanted", 1),
		},
		// Naming the tenants without the mode removes them, and the mode follows.
		resource.TestStep{
			Config: genericOidcAccountHCL(name, `description = "one"`, `health_subject_keys = ["space", "target"]`, `account_test_subject_keys = ["space"]`, `tenants = []`),
			Check:  holds("Untenanted", 0),
		},
	)
}

// A blank name, a date-like text, a claim Octopus reads as JSON metadata or refuses with a
// server error, and the mode combinations Octopus rewrites or refuses all ended in an
// apply-time failure, or worse, in an account that does not hold what the configuration writes.
func TestAccGenericOidcAccountRefusesWhilePlanning(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	named := strconv.Quote(name)
	var steps []resource.TestStep
	for _, refused := range [][2]string{
		{`looks like a\s+date`, genericOidcAccountHCLWith(name, named, `"2024-01-01T00:00:00Z"`)},
		{"must not be blank", genericOidcAccountHCLWith(name, `" "`, `"audience"`)},
		{"none of", genericOidcAccountHCLWith(name, `"All"`, `"audience"`)},
		{"more than 200", genericOidcAccountHCLWith(name, strconv.Quote(strings.Repeat("x", 201)), `"audience"`)},
		{"looks like a date", genericOidcAccountHCLWith(name, `"2024-01-01T00:00:00Z"`, `"audience"`)},
		{"looks like a date", genericOidcAccountHCL(name, `description = "2024-01-01T00:00:00Z"`)},
		{"more than 10240", genericOidcAccountHCL(name, fmt.Sprintf("description = %q", strings.Repeat("x", 10241)))},
		{"JSON format", genericOidcAccountHCL(name, `custom_claims = { "$id" = "team" }`)},
		{"namespace", genericOidcAccountHCL(name, `custom_claims = { "http://octopus.com/team" = "sre" }`)},
		{"namespace", genericOidcAccountHCL(name, `custom_claims = { "xhttps://octopus.com/team" = "sre" }`)},
		{"must not be blank", genericOidcAccountHCL(name, `custom_claims = { "" = "sre" }`)},
		{"date", genericOidcAccountHCL(name, `custom_claims = { team = "2024-01-01T00:00:00Z" }`)},
		{"needs tenants", genericOidcAccountHCL(name, `tenanted_deployment_participation = "Tenanted"`)},
		{"cannot have tenants", genericOidcAccountHCL(name, `tenanted_deployment_participation = "Untenanted"`, `tenants = [octopusdeploy_tenant.test.id]`)},
		{"must not be blank", genericOidcAccountHCL(name, `environments = [""]`)},
		{"must not be blank", genericOidcAccountHCL(name, `tenants = [""]`)},
		{"null elements", genericOidcAccountHCL(name, `environments = [null]`)},
		{"must not be blank", genericOidcAccountHCL(name, `space_id = " "`)},
	} {
		steps = append(steps, resource.TestStep{Config: refused[1], PlanOnly: true, ExpectError: regexp.MustCompile(refused[0])})
	}
	// A value that is only known during the apply is checked again then.
	steps = append(steps,
		resource.TestStep{
			Config:      genericOidcAccountHCLWith(name, "terraform_data.test.output", `"audience"`) + "resource \"terraform_data\" \"test\" {\n  input = \" \"\n}\n",
			ExpectError: regexp.MustCompile("must not be blank"),
		},
		resource.TestStep{Config: genericOidcAccountHCL(name)},
	)
	genericOidcAccountTest(t, steps...)
}

// Octopus trims the texts, resolves the space without case and collapses repeated IDs. Each of
// these ended in an inconsistent result, with the account left in Octopus, or in a plan that
// never became empty.
func TestAccGenericOidcAccountAcceptsOtherSpellings(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	lowered := strings.ToLower(octoClient.GetSpaceID())
	config := genericOidcAccountHCLWith(name, strconv.Quote(" "+name+" "), `" padded-audience "`,
		`description = "  padded description  "`,
		fmt.Sprintf("space_id = %q", lowered),
		`environments = [octopusdeploy_environment.test.id, octopusdeploy_environment.test.id]`,
	)
	genericOidcAccountTest(t,
		resource.TestStep{
			Config: config,
			Check: resource.ComposeTestCheckFunc(
				resource.TestCheckResourceAttr(genericOidcAccountResourceName, "name", " "+name+" "),
				resource.TestCheckResourceAttr(genericOidcAccountResourceName, "audience", " padded-audience "),
				resource.TestCheckResourceAttr(genericOidcAccountResourceName, "description", "  padded description  "),
				resource.TestCheckResourceAttr(genericOidcAccountResourceName, "space_id", lowered),
				resource.TestCheckResourceAttr(genericOidcAccountResourceName, "environments.#", "2"),
			),
		},
		// The next plan is empty: the state keeps the spelling the configuration wrote.
		resource.TestStep{Config: config},
	)
}

// The replacement in another space was created without the limits that only Octopus held,
// and an account in another space could not be imported.
func TestAccGenericOidcAccountKeepsItsLimitsInAnotherSpace(t *testing.T) {
	t.Parallel()
	space := NewTestSpace(t)
	name, id := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha), ""
	moved := fmt.Sprintf("space_id = %q", space.ID)
	genericOidcAccountTest(t,
		resource.TestStep{Config: genericOidcAccountHCL(name), Check: saveGenericOidcAccountID(&id)},
		resource.TestStep{
			PreConfig:   func() { limitGenericOidcAccountInOctopus(t, name, id) },
			Config:      genericOidcAccountHCL(name, moved),
			ExpectError: regexp.MustCompile("would\\s+lose"),
		},
		resource.TestStep{
			Config:           genericOidcAccountHCL(name, moved, `tenants = []`, `tenant_tags = []`),
			ConfigPlanChecks: genericOidcAccountAction(plancheck.ResourceActionReplace),
			Check:            resource.ComposeTestCheckFunc(saveGenericOidcAccountID(&id), resource.TestCheckResourceAttr(genericOidcAccountResourceName, "space_id", space.ID)),
		},
		resource.TestStep{
			ResourceName:      genericOidcAccountResourceName,
			ImportState:       true,
			ImportStateIdFunc: func(*terraform.State) (string, error) { return space.ID + ":" + id, nil },
			ImportStateVerify: true,
		},
	)
}

// A destroy of an account that Octopus no longer holds failed with its 404. The account is
// deleted in Octopus after the plan has read it and before the destroy is applied.
func TestAccGenericOidcAccountDeletedBeforeTheDestroy(t *testing.T) {
	t.Parallel()
	name, id := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha), ""
	genericOidcAccountTest(t,
		resource.TestStep{Config: genericOidcAccountHCL(name), Check: saveGenericOidcAccountID(&id)},
		resource.TestStep{
			Config: fmt.Sprintf("resource \"octopusdeploy_environment\" \"other\" {\n  name = %[1]q\n}\n", name+" other"),
			ConfigPlanChecks: genericOidcAccountAction(plancheck.ResourceActionDestroy, betweenPlanAndApply(func() error {
				return accounts.DeleteByID(octoClient, octoClient.GetSpaceID(), id)
			})),
		},
	)
}

// An empty list of environments opens the account, so the plan has to say so. The test framework
// cannot check warnings, so the plan is exercised directly.
func TestGenericOidcAccountWarnsWhenItLosesItsEnvironments(t *testing.T) {
	ctx := context.Background()
	schema := schemas.GenericOidcAccountSchema{}.GetResourceSchema()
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
		(&genericOidcAccountResource{}).ModifyPlan(ctx, frameworkresource.ModifyPlanRequest{
			Config: tfsdk.Config{Raw: account(test.planned), Schema: schema},
			Plan:   plan,
			State:  tfsdk.State{Raw: account(test.held), Schema: schema},
		}, &response)
		require.Empty(t, response.Diagnostics.Errors())
		require.Equal(t, test.warns, response.Diagnostics.WarningsCount() > 0, "%v -> %v", test.held, test.planned)
	}
}

// A subject key list whose valid keys Octopus leaves out - tenant and runbook for a deployment
// without a tenant, target during target discovery - mints a token with an empty subject,
// which authorises more than the configuration suggests.
func TestGenericOidcAccountWarnsAboutAnEmptySubject(t *testing.T) {
	ctx := context.Background()
	schema := schemas.GenericOidcAccountSchema{}.GetResourceSchema()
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
		(&genericOidcAccountResource{}).ModifyPlan(ctx, frameworkresource.ModifyPlanRequest{
			Config: tfsdk.Config{Raw: account(test.execution, test.health), Schema: schema},
			Plan:   plan,
		}, &response)
		require.Empty(t, response.Diagnostics.Errors())
		require.Equal(t, test.warnings, response.Diagnostics.WarningsCount(), "%v, %v", test.execution, test.health)
	}
}

// The update replaces the whole account, so the environments, the tenants, the tenant tags and
// the mode the configuration leaves out are sent back as Octopus holds them now rather than as
// the old plan holds them.
func TestKeepUnnamedGenericOidcAccount(t *testing.T) {
	current := &genericOidcAccount{
		EnvironmentIDs:                  []string{"Environments-1"},
		TenantIDs:                       []string{"Tenants-1"},
		TenantTags:                      []string{"set/tag"},
		TenantedDeploymentParticipation: "Tenanted",
	}

	// The configuration leaves everything out: the request answers what Octopus holds.
	request := &genericOidcAccountRequest{}
	keepUnnamedGenericOidcAccount(request, current, accountLimits{})
	require.Equal(t, []string{"Environments-1"}, request.EnvironmentIDs)
	require.Equal(t, []string{"Tenants-1"}, request.TenantIDs)
	require.Equal(t, []string{"set/tag"}, request.TenantTags)
	require.Equal(t, "Tenanted", request.TenantedDeploymentParticipation)

	// The configuration names the tenants: they stay as written, the tags are kept, and the mode
	// follows the members.
	request = &genericOidcAccountRequest{TenantIDs: []string{"Tenants-2"}}
	keepUnnamedGenericOidcAccount(request, current, accountLimits{Tenants: types.ListValueMust(types.StringType, []attr.Value{types.StringValue("Tenants-2")})})
	require.Equal(t, []string{"Tenants-2"}, request.TenantIDs)
	require.Equal(t, []string{"set/tag"}, request.TenantTags)
	require.Equal(t, "Tenanted", request.TenantedDeploymentParticipation)

	// An Untenanted configuration drops the members it does not name and keeps the mode, but
	// the environments are independent of the mode and stay.
	request = &genericOidcAccountRequest{TenantedDeploymentParticipation: "Untenanted"}
	keepUnnamedGenericOidcAccount(request, current, accountLimits{Mode: types.StringValue("Untenanted")})
	require.Equal(t, []string{"Environments-1"}, request.EnvironmentIDs)
	require.Empty(t, request.TenantIDs)
	require.Empty(t, request.TenantTags)
	require.Equal(t, "Untenanted", request.TenantedDeploymentParticipation)

	// The configuration names the environments: they stay as written.
	request = &genericOidcAccountRequest{EnvironmentIDs: []string{"Environments-2"}}
	keepUnnamedGenericOidcAccount(request, current, accountLimits{Environments: types.ListValueMust(types.StringType, []attr.Value{types.StringValue("Environments-2")})})
	require.Equal(t, []string{"Environments-2"}, request.EnvironmentIDs)

	// No members anywhere: the mode Octopus forces is Untenanted.
	request = &genericOidcAccountRequest{}
	keepUnnamedGenericOidcAccount(request, &genericOidcAccount{}, accountLimits{})
	require.Equal(t, "Untenanted", request.TenantedDeploymentParticipation)
}

// Octopus trims the texts, answers the space in its own case and keeps the scopes as sets that
// ignore case, so the read keeps the spelling of the state where Octopus holds the same value.
func TestFlattenGenericOidcAccountKeepsConfiguredSpellings(t *testing.T) {
	account := &genericOidcAccount{
		ID:                              "Accounts-24",
		Name:                            "padded",
		Description:                     "desc",
		SpaceID:                         "Spaces-1",
		Slug:                            "padded",
		TenantedDeploymentParticipation: "Tenanted",
		EnvironmentIDs:                  []string{"Environments-1"},
		TenantIDs:                       []string{"Tenants-1"},
		TenantTags:                      []string{"TagSet/Tag"},
		AccountType:                     schemas.GenericOidcAccountType,
		Audience:                        "audience",
		ExecutionSubjectKeys:            []string{"space"},
		HealthSubjectKeys:               []string{"space"},
		AccountTestSubjectKeys:          []string{"space"},
		CustomClaims:                    map[string]string{"team": "sre"},
	}
	model := schemas.GenericOidcAccountResourceModel{
		SpaceID:     types.StringValue("spaces-1"),
		Name:        types.StringValue(" padded "),
		Description: types.StringValue(" desc "),
		Audience:    types.StringValue(" audience "),
		Environments: types.ListValueMust(types.StringType, []attr.Value{
			types.StringValue("environments-1"), types.StringValue("environments-1"),
		}),
		TenantTags: types.ListValueMust(types.StringType, []attr.Value{types.StringValue("tagset/tag")}),
	}

	flattenGenericOidcAccount(account, &model)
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

// Octopus cannot tell an omitted value from an empty one, and the schema of these attributes is
// not computed, so an empty answer keeps the shape the author wrote: a null stays null and an
// empty collection stays empty.
func TestFlattenGenericOidcAccountKeepsConfiguredShapes(t *testing.T) {
	empty := &genericOidcAccount{ID: "Accounts-24", AccountType: schemas.GenericOidcAccountType}

	model := schemas.GenericOidcAccountResourceModel{}
	flattenGenericOidcAccount(empty, &model)
	require.True(t, model.ExecutionSubjectKeys.IsNull())
	require.True(t, model.HealthSubjectKeys.IsNull())
	require.True(t, model.AccountTestSubjectKeys.IsNull())
	require.True(t, model.Audience.IsNull())
	require.True(t, model.CustomClaims.IsNull())

	model = schemas.GenericOidcAccountResourceModel{
		Audience:             types.StringValue(""),
		ExecutionSubjectKeys: types.ListValueMust(types.StringType, []attr.Value{}),
		CustomClaims:         types.MapValueMust(types.StringType, map[string]attr.Value{}),
	}
	flattenGenericOidcAccount(empty, &model)
	require.Equal(t, "", model.Audience.ValueString())
	require.False(t, model.Audience.IsNull())
	require.Equal(t, 0, len(model.ExecutionSubjectKeys.Elements()))
	require.False(t, model.ExecutionSubjectKeys.IsNull())
	require.Equal(t, 0, len(model.CustomClaims.Elements()))
	require.False(t, model.CustomClaims.IsNull())
}

func TestResolveGenericOidcAccountSpaceID(t *testing.T) {
	client := newclient.NewClientS(&newclient.HttpSession{}, "Spaces-7")

	require.Equal(t, "Spaces-7", resolveGenericOidcAccountSpaceID(client, types.StringNull()))
	require.Equal(t, "Spaces-7", resolveGenericOidcAccountSpaceID(client, types.StringValue("")))
	require.Equal(t, "Spaces-9", resolveGenericOidcAccountSpaceID(client, types.StringValue("Spaces-9")))
}

func TestGenericOidcAccountPaths(t *testing.T) {
	require.Equal(t, "/api/Spaces-1/accounts", genericOidcAccountsPath("Spaces-1"))
	require.Equal(t, "/api/Spaces-1/accounts/Accounts-24", genericOidcAccountPath("Spaces-1", "Accounts-24"))
	// A space or an ID carrying a slash or a query cannot point the request at another route.
	require.Equal(t, "/api/Spaces-1%2F..%2Fconfiguration/accounts", genericOidcAccountsPath("Spaces-1/../configuration"))
}

func TestExpandGenericOidcAccount(t *testing.T) {
	model := schemas.GenericOidcAccountResourceModel{
		Name:        types.StringValue("oidc account"),
		Audience:    types.StringValue("audience"),
		Description: types.StringValue("desc"),
		Environments: types.ListValueMust(types.StringType, []attr.Value{
			types.StringValue("Environments-1"),
		}),
		ExecutionSubjectKeys: types.ListValueMust(types.StringType, []attr.Value{
			types.StringValue("space"),
		}),
		CustomClaims: types.MapValueMust(types.StringType, map[string]attr.Value{"team": types.StringValue("sre")}),
	}
	model.ID = types.StringValue("Accounts-24")

	request := expandGenericOidcAccount(model)
	require.Equal(t, schemas.GenericOidcAccountType, request.AccountType)
	require.Equal(t, "Accounts-24", request.ID)
	require.Equal(t, "oidc account", request.Name)
	require.Equal(t, "audience", request.Audience)
	require.Equal(t, []string{"space"}, request.ExecutionSubjectKeys)
	require.Equal(t, []string{"Environments-1"}, request.EnvironmentIDs)
	require.Equal(t, map[string]string{"team": "sre"}, request.CustomClaims)

	// A plan that has no identifier yet - a creation - sends none, so the identifier of
	// another document cannot be carried into it.
	request = expandGenericOidcAccount(schemas.GenericOidcAccountResourceModel{Name: types.StringValue("n")})
	require.Empty(t, request.ID)
}
