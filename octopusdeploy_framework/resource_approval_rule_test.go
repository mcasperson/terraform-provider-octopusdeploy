package octopusdeploy_framework

import (
	"context"
	"fmt"
	"regexp"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/newclient"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/require"
)

func TestAccApprovalRuleScopedById(t *testing.T) {
	t.Parallel()
	resourceID := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	ruleName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	rulePrefix := "octopusdeploy_approval_rule." + resourceID

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccApprovalRuleScopedByIdConfig(resourceID, ruleName, "Approvals before production"),
				Check: resource.ComposeTestCheckFunc(
					testAccApprovalRuleExists(rulePrefix),
					resource.TestCheckResourceAttr(rulePrefix, "name", ruleName),
					resource.TestCheckResourceAttr(rulePrefix, "description", "Approvals before production"),
					resource.TestCheckResourceAttr(rulePrefix, "scoping_strategy", "Id"),
					resource.TestCheckResourceAttr(rulePrefix, "id_scopes.#", "1"),
					resource.TestCheckTypeSetElemAttrPair(rulePrefix, "id_scopes.*.project_id", "octopusdeploy_project."+resourceID, "id"),
					resource.TestCheckTypeSetElemAttrPair(rulePrefix, "id_scopes.*.environment_ids.*", "octopusdeploy_environment."+resourceID, "id"),
					resource.TestCheckResourceAttr(rulePrefix, "tag_scopes.#", "0"),
					resource.TestCheckResourceAttr(rulePrefix, "tenant_approval_strategy", "PerRelease"),
					resource.TestCheckResourceAttr(rulePrefix, "deployment_approval_strategy", "PerRelease"),
					resource.TestCheckResourceAttr(rulePrefix, "minimum_approvers_required", "2"),
					resource.TestCheckResourceAttr(rulePrefix, "allow_self_approval", "false"),
					resource.TestCheckResourceAttr(rulePrefix, "is_disabled", "false"),
					resource.TestCheckResourceAttr(rulePrefix, "approving_team_ids.#", "1"),
					resource.TestCheckTypeSetElemAttrPair(rulePrefix, "approving_team_ids.*", "octopusdeploy_team."+resourceID+"_a", "id"),
					resource.TestCheckResourceAttrSet(rulePrefix, "id"),
					resource.TestCheckResourceAttrSet(rulePrefix, "space_id"),
				),
			},
			{
				Config: testAccApprovalRuleScopedByIdUpdatedConfig(resourceID, ruleName),
				Check: resource.ComposeTestCheckFunc(
					testAccApprovalRuleExists(rulePrefix),
					resource.TestCheckResourceAttr(rulePrefix, "description", "Updated approval rule"),
					resource.TestCheckResourceAttr(rulePrefix, "tenant_approval_strategy", "PerTenant"),
					resource.TestCheckResourceAttr(rulePrefix, "deployment_approval_strategy", "PerDeployment"),
					resource.TestCheckResourceAttr(rulePrefix, "minimum_approvers_required", "3"),
					resource.TestCheckResourceAttr(rulePrefix, "allow_self_approval", "true"),
					resource.TestCheckResourceAttr(rulePrefix, "is_disabled", "true"),
					resource.TestCheckResourceAttr(rulePrefix, "approving_team_ids.#", "2"),
				),
			},
			{
				ResourceName:      rulePrefix,
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func TestAccApprovalRuleScopedByTag(t *testing.T) {
	t.Parallel()
	resourceID := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	rulePrefix := "octopusdeploy_approval_rule." + resourceID

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccApprovalRuleScopedByTagConfig(resourceID),
				Check: resource.ComposeTestCheckFunc(
					testAccApprovalRuleExists(rulePrefix),
					resource.TestCheckResourceAttr(rulePrefix, "scoping_strategy", "Tag"),
					resource.TestCheckResourceAttr(rulePrefix, "tag_scopes.#", "1"),
					// Octopus stores tags as TagSets-{id}/Tags-{id}, which is the ID
					// of the octopusdeploy_tag resource rather than its canonical
					// name, so the state must hold the ID form.
					resource.TestCheckTypeSetElemAttrPair(rulePrefix, "tag_scopes.*.project_tags.*", "octopusdeploy_tag."+resourceID+"_project", "id"),
					resource.TestCheckTypeSetElemAttrPair(rulePrefix, "tag_scopes.*.environment_tags.*", "octopusdeploy_tag."+resourceID+"_environment", "id"),
					resource.TestCheckResourceAttr(rulePrefix, "id_scopes.#", "0"),
					resource.TestCheckResourceAttr(rulePrefix, "minimum_approvers_required", "1"),
				),
			},
			{
				ResourceName:      rulePrefix,
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func TestAccApprovalRuleSwitchesScopingStrategy(t *testing.T) {
	t.Parallel()
	resourceID := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	rulePrefix := "octopusdeploy_approval_rule." + resourceID

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccApprovalRuleScopedByIdConfig(resourceID, resourceID, "Scoped by ids before the switch"),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(rulePrefix, "scoping_strategy", "Id"),
					resource.TestCheckResourceAttr(rulePrefix, "id_scopes.#", "1"),
					resource.TestCheckResourceAttr(rulePrefix, "tag_scopes.#", "0"),
				),
			},
			// The id scopes are dropped from the configuration and replaced by tag
			// scopes, so the stored strategy has to follow without leaving a
			// difference behind on the next plan.
			{
				Config: testAccApprovalRuleScopedByTagWithFixturesConfig(resourceID),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(rulePrefix, "scoping_strategy", "Tag"),
					resource.TestCheckResourceAttr(rulePrefix, "tag_scopes.#", "1"),
					resource.TestCheckResourceAttr(rulePrefix, "id_scopes.#", "0"),
				),
			},
		},
	})
}

func TestAccApprovalRuleDisabledWithoutScopes(t *testing.T) {
	t.Parallel()
	resourceID := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	rulePrefix := "octopusdeploy_approval_rule." + resourceID

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccApprovalRuleDisabledWithoutScopesConfig(resourceID),
				Check: resource.ComposeTestCheckFunc(
					testAccApprovalRuleExists(rulePrefix),
					resource.TestCheckResourceAttr(rulePrefix, "is_disabled", "true"),
					resource.TestCheckResourceAttr(rulePrefix, "scoping_strategy", "Tag"),
					resource.TestCheckResourceAttr(rulePrefix, "tag_scopes.#", "0"),
					resource.TestCheckResourceAttr(rulePrefix, "id_scopes.#", "0"),
				),
			},
		},
	})
}

// TestAccApprovalRuleScopeOrderIsNotSignificant covers the collections Octopus
// keeps in tables of its own: the scopes of a rule, the environments inside a
// scope and the teams that may approve. Writing the same members in another
// order must not plan a change, and the order Octopus answers them in must not
// leak into the next plan.
func TestAccApprovalRuleScopeOrderIsNotSignificant(t *testing.T) {
	t.Parallel()
	resourceID := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	rulePrefix := "octopusdeploy_approval_rule." + resourceID

	checkBothEnvironments := resource.ComposeTestCheckFunc(
		resource.TestCheckResourceAttr(rulePrefix, "id_scopes.#", "1"),
		resource.TestCheckTypeSetElemAttrPair(rulePrefix, "id_scopes.*.environment_ids.*", "octopusdeploy_environment."+resourceID+"_first", "id"),
		resource.TestCheckTypeSetElemAttrPair(rulePrefix, "id_scopes.*.environment_ids.*", "octopusdeploy_environment."+resourceID+"_second", "id"),
		resource.TestCheckResourceAttr(rulePrefix, "approving_team_ids.#", "2"),
		resource.TestCheckTypeSetElemAttrPair(rulePrefix, "approving_team_ids.*", "octopusdeploy_team."+resourceID+"_a", "id"),
		resource.TestCheckTypeSetElemAttrPair(rulePrefix, "approving_team_ids.*", "octopusdeploy_team."+resourceID+"_b", "id"),
	)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccApprovalRuleScopeOrderConfig(resourceID, "second", "first", "b", "a"),
				Check:  checkBothEnvironments,
			},
			{
				// The same environments and teams, written the other way round.
				Config: testAccApprovalRuleScopeOrderConfig(resourceID, "first", "second", "a", "b"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(rulePrefix, plancheck.ResourceActionNoop),
					},
				},
				Check: checkBothEnvironments,
			},
			{
				// Dropping one of the environments is a real change.
				Config: testAccApprovalRuleSingleEnvironmentScopeConfig(resourceID),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(rulePrefix, plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(rulePrefix, "id_scopes.#", "1"),
					resource.TestCheckTypeSetElemAttrPair(rulePrefix, "id_scopes.*.environment_ids.*", "octopusdeploy_environment."+resourceID+"_second", "id"),
				),
			},
			{
				// Nothing is left to settle.
				Config: testAccApprovalRuleSingleEnvironmentScopeConfig(resourceID),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(rulePrefix, plancheck.ResourceActionNoop),
					},
				},
			},
		},
	})
}

func TestAccApprovalRuleRejectsMissingApprovers(t *testing.T) {
	t.Parallel()
	resourceID := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccApprovalRuleWithoutApproversConfig(resourceID),
				// Terraform wraps long diagnostics, so the pattern must tolerate
				// the line break inside the server's message.
				ExpectError: regexp.MustCompile(`(?s)At least one\s+approver must be specified`),
			},
		},
	})
}

func TestAccApprovalRuleRejectsEnabledRuleWithoutScopes(t *testing.T) {
	t.Parallel()
	resourceID := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config:      testAccApprovalRuleEnabledWithoutScopesConfig(resourceID),
				ExpectError: regexp.MustCompile("must have at least one scope"),
			},
		},
	})
}

func TestAccApprovalRuleRejectsContradictingScopingStrategy(t *testing.T) {
	t.Parallel()
	resourceID := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config:      testAccApprovalRuleWithContradictingStrategyConfig(resourceID),
				ExpectError: regexp.MustCompile("requires at least one tag scope"),
			},
		},
	})
}

func TestAccApprovalRuleRejectsBothScopeTypes(t *testing.T) {
	t.Parallel()
	resourceID := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config:      testAccApprovalRuleWithBothScopeTypesConfig(resourceID),
				ExpectError: regexp.MustCompile("tag_scopes or id_scopes, but not both"),
			},
		},
	})
}

func TestAccApprovalRuleValidatesScopingStrategy(t *testing.T) {
	t.Parallel()
	resourceID := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config:      testAccApprovalRuleWithInvalidScopingStrategyConfig(resourceID),
				ExpectError: regexp.MustCompile("scoping_strategy"),
			},
		},
	})
}

func TestExpandApprovalRule(t *testing.T) {
	model := schemas.ApprovalRuleResourceModel{
		Name:                       types.StringValue("Production gate"),
		Description:                types.StringValue("Two approvers before production"),
		TenantApprovalStrategy:     types.StringValue("PerTenant"),
		DeploymentApprovalStrategy: types.StringValue("PerDeployment"),
		MinimumApproversRequired:   types.Int64Value(3),
		AllowSelfApproval:          types.BoolValue(true),
		IsDisabled:                 types.BoolValue(true),
		ApprovingUserIDs:           util.BuildStringSetOrEmpty([]string{"Users-1"}),
		ApprovingTeamIDs:           util.BuildStringSetOrEmpty([]string{"Teams-1"}),
		ScopingStrategy:            types.StringValue("Id"),
		IdScopes:                   testApprovalRuleIdScopes("Projects-1", "Environments-1"),
		TagScopes:                  types.SetNull(types.ObjectType{AttrTypes: schemas.ApprovalRuleResourceTagScopeObjectType()}),
	}

	request, diags := expandApprovalRule(context.Background(), &model)
	require.False(t, diags.HasError())

	require.Equal(t, "Production gate", request.Name)
	require.Equal(t, "Two approvers before production", request.Description)
	require.Equal(t, "Id", request.ScopingStrategy)
	require.Equal(t, "PerTenant", request.TenantApprovalStrategy)
	require.Equal(t, "PerDeployment", request.DeploymentApprovalStrategy)
	require.Equal(t, int64(3), request.MinimumApproversRequired)
	require.True(t, request.AllowSelfApproval)
	require.True(t, request.IsDisabled)
	require.Equal(t, []string{"Users-1"}, request.ApprovingUserIDs)
	require.Equal(t, []string{"Teams-1"}, request.ApprovingTeamIDs)
	require.Empty(t, request.TagScopes)
	require.Len(t, request.IdScopes, 1)
	require.Equal(t, "Projects-1", request.IdScopes[0].ProjectID)
	require.Equal(t, []string{"Environments-1"}, request.IdScopes[0].EnvironmentIDs)
}

func TestExpandApprovalRuleTagScopes(t *testing.T) {
	model := schemas.ApprovalRuleResourceModel{
		Name: types.StringValue("Production gate"),
		TagScopes: types.SetValueMust(
			types.ObjectType{AttrTypes: schemas.ApprovalRuleResourceTagScopeObjectType()},
			[]attr.Value{
				types.ObjectValueMust(schemas.ApprovalRuleResourceTagScopeObjectType(), map[string]attr.Value{
					"project_tags":     util.BuildStringSetOrEmpty([]string{"TagSets-1/Tags-1"}),
					"environment_tags": util.BuildStringSetOrEmpty([]string{"TagSets-2/Tags-2", "TagSets-2/Tags-3"}),
				}),
			},
		),
	}

	request, diags := expandApprovalRule(context.Background(), &model)
	require.False(t, diags.HasError())

	require.Len(t, request.TagScopes, 1)
	require.Equal(t, []string{"TagSets-1/Tags-1"}, request.TagScopes[0].ProjectTags)
	require.ElementsMatch(t, []string{"TagSets-2/Tags-2", "TagSets-2/Tags-3"}, request.TagScopes[0].EnvironmentTags)
	require.Empty(t, request.IdScopes)

	// The strategy follows the populated scope list when the configuration
	// leaves scoping_strategy unset.
	require.Equal(t, schemas.ApprovalRuleScopingStrategyTag, request.ScopingStrategy)
}

func TestResolveApprovalRuleScopingStrategy(t *testing.T) {
	require.Equal(t, schemas.ApprovalRuleScopingStrategyId, resolveApprovalRuleScopingStrategy(types.StringValue("Id"), 0, 1))
	require.Equal(t, schemas.ApprovalRuleScopingStrategyTag, resolveApprovalRuleScopingStrategy(types.StringValue("Tag"), 1, 0))

	// An unset attribute follows whichever scope list the configuration populated.
	require.Equal(t, schemas.ApprovalRuleScopingStrategyId, resolveApprovalRuleScopingStrategy(types.StringNull(), 0, 2))
	require.Equal(t, schemas.ApprovalRuleScopingStrategyTag, resolveApprovalRuleScopingStrategy(types.StringUnknown(), 2, 0))

	// Octopus defaults a scopeless rule to tag scoping, and rejects an empty
	// strategy, so that is what the provider sends when nothing is populated.
	require.Equal(t, schemas.ApprovalRuleScopingStrategyTag, resolveApprovalRuleScopingStrategy(types.StringNull(), 0, 0))
}

func TestValidateApprovalRuleScopes(t *testing.T) {
	require.NoError(t, validateApprovalRuleScopes(schemas.ApprovalRuleScopingStrategyTag, 1, 0))
	require.NoError(t, validateApprovalRuleScopes(schemas.ApprovalRuleScopingStrategyId, 0, 1))
	require.NoError(t, validateApprovalRuleScopes(schemas.ApprovalRuleScopingStrategyTag, 0, 0))

	// Octopus keeps the list matching the strategy and discards the other one,
	// which Terraform can only report as an inconsistent result.
	require.Error(t, validateApprovalRuleScopes(schemas.ApprovalRuleScopingStrategyTag, 1, 1))
	require.Error(t, validateApprovalRuleScopes(schemas.ApprovalRuleScopingStrategyId, 1, 0))
	require.Error(t, validateApprovalRuleScopes(schemas.ApprovalRuleScopingStrategyTag, 0, 1))
}

func TestFlattenApprovalRule(t *testing.T) {
	rule := &approvalRule{
		ID:                         "ApprovalRules-1",
		SpaceID:                    "Spaces-1",
		Name:                       "Production gate",
		Description:                "Two approvers before production",
		ScopingStrategy:            "Tag",
		TenantApprovalStrategy:     "PerTenant",
		DeploymentApprovalStrategy: "PerDeployment",
		TagScopes: []approvalRuleTagScope{
			{ProjectTags: []string{"TagSets-1/Tags-1"}, EnvironmentTags: []string{"TagSets-2/Tags-2"}},
		},
		MinimumApproversRequired: 3,
		AllowSelfApproval:        true,
		IsDisabled:               true,
		ApprovingUserIDs:         []string{"Users-1"},
		ApprovingTeamIDs:         []string{"Teams-1"},
	}

	var model schemas.ApprovalRuleResourceModel
	var diags diag.Diagnostics
	flattenApprovalRule(rule, &model, &diags)
	require.False(t, diags.HasError())

	require.Equal(t, "ApprovalRules-1", model.ID.ValueString())
	require.Equal(t, "Spaces-1", model.SpaceID.ValueString())
	require.Equal(t, "Production gate", model.Name.ValueString())
	require.Equal(t, "Two approvers before production", model.Description.ValueString())
	require.Equal(t, "Tag", model.ScopingStrategy.ValueString())
	require.Equal(t, "PerTenant", model.TenantApprovalStrategy.ValueString())
	require.Equal(t, "PerDeployment", model.DeploymentApprovalStrategy.ValueString())
	require.Equal(t, int64(3), model.MinimumApproversRequired.ValueInt64())
	require.True(t, model.AllowSelfApproval.ValueBool())
	require.True(t, model.IsDisabled.ValueBool())
	require.Equal(t, []string{"Users-1"}, util.ExpandStringSet(model.ApprovingUserIDs))
	require.Equal(t, []string{"Teams-1"}, util.ExpandStringSet(model.ApprovingTeamIDs))

	require.Len(t, model.TagScopes.Elements(), 1)

	tagScope, ok := model.TagScopes.Elements()[0].(types.Object)
	require.True(t, ok)
	require.Equal(t, []string{"TagSets-1/Tags-1"}, expandApprovalRuleStrings(tagScope.Attributes()["project_tags"].(types.Set)))
	require.Equal(t, []string{"TagSets-2/Tags-2"}, expandApprovalRuleStrings(tagScope.Attributes()["environment_tags"].(types.Set)))

	require.Empty(t, model.IdScopes.Elements())
}

func TestFlattenApprovalRuleForDataSource(t *testing.T) {
	rule := &approvalRule{
		ID:                       "ApprovalRules-1",
		SpaceID:                  "Spaces-1",
		Name:                     "Production gate",
		ScopingStrategy:          "Id",
		MinimumApproversRequired: 2,
		IdScopes: []approvalRuleIdScope{
			{ProjectID: "Projects-1", EnvironmentIDs: []string{"Environments-1"}},
		},
		ApprovingUserIDs: []string{"Users-1"},
	}

	value, diags := flattenApprovalRuleForDataSource(rule)
	require.False(t, diags.HasError())

	object, ok := value.(types.Object)
	require.True(t, ok)
	require.Equal(t, types.StringValue("ApprovalRules-1"), object.Attributes()["id"])
	require.Equal(t, types.StringValue("Production gate"), object.Attributes()["name"])
	require.Equal(t, types.Int64Value(2), object.Attributes()["minimum_approvers_required"])

	idScopes, ok := object.Attributes()["id_scopes"].(types.List)
	require.True(t, ok)
	require.Len(t, idScopes.Elements(), 1)
}

func TestApprovalRulePaths(t *testing.T) {
	require.Equal(t, "/api/Spaces-1/approvalrules", approvalRulesPath("Spaces-1"))
	require.Equal(t, "/api/Spaces-1/approvalrules/ApprovalRules-1", approvalRulePath("Spaces-1", "ApprovalRules-1"))
}

func TestResolveApprovalRuleSpaceID(t *testing.T) {
	client := newclient.NewClientS(&newclient.HttpSession{}, "Spaces-7")

	require.Equal(t, "Spaces-7", resolveApprovalRuleSpaceID(client, types.StringNull()))
	require.Equal(t, "Spaces-7", resolveApprovalRuleSpaceID(client, types.StringValue("")))
	require.Equal(t, "Spaces-9", resolveApprovalRuleSpaceID(client, types.StringValue("Spaces-9")))
}

func TestFilterApprovalRules(t *testing.T) {
	rules := []*approvalRule{
		{ID: "ApprovalRules-1", Name: "Production gate"},
		{ID: "ApprovalRules-2", Name: "Production gate archive"},
		{ID: "ApprovalRules-3", Name: "Data centre move"},
	}

	require.Len(t, filterApprovalRules(rules, nil, "", ""), 3)

	// The name filter is an exact match, so it must not pick up the archive.
	exact := filterApprovalRules(rules, nil, "Production gate", "")
	require.Len(t, exact, 1)
	require.Equal(t, "ApprovalRules-1", exact[0].ID)

	partial := filterApprovalRules(rules, nil, "", "production")
	require.Len(t, partial, 2)

	byID := filterApprovalRules(rules, []string{"ApprovalRules-3"}, "", "")
	require.Len(t, byID, 1)
	require.Equal(t, "ApprovalRules-3", byID[0].ID)

	require.Empty(t, filterApprovalRules(rules, nil, "missing", ""))
}

func TestPageApprovalRules(t *testing.T) {
	rules := []*approvalRule{
		{ID: "ApprovalRules-1"},
		{ID: "ApprovalRules-2"},
		{ID: "ApprovalRules-3"},
	}

	require.Len(t, pageApprovalRules(rules, 0, 0), 3)
	require.Len(t, pageApprovalRules(rules, 1, 0), 2)
	require.Len(t, pageApprovalRules(rules, 0, 2), 2)
	require.Len(t, pageApprovalRules(rules, 2, 2), 1)
	require.Empty(t, pageApprovalRules(rules, 5, 2))
}

// testApprovalRuleIdScopes builds the id_scopes attribute of a resource model
// with a single project and environment.
func testApprovalRuleIdScopes(projectID string, environmentID string) types.Set {
	return types.SetValueMust(
		types.ObjectType{AttrTypes: schemas.ApprovalRuleResourceIdScopeObjectType()},
		[]attr.Value{
			types.ObjectValueMust(schemas.ApprovalRuleResourceIdScopeObjectType(), map[string]attr.Value{
				"project_id":      types.StringValue(projectID),
				"environment_ids": util.BuildStringSetOrEmpty([]string{environmentID}),
			}),
		},
	)
}

func testAccApprovalRuleExists(name string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[name]
		if !ok {
			return fmt.Errorf("not found: %s", name)
		}

		if rs.Primary.ID == "" {
			return fmt.Errorf("no ID is set")
		}

		if _, err := getApprovalRule(octoClient, octoClient.GetSpaceID(), rs.Primary.ID); err != nil {
			return fmt.Errorf("error retrieving approval rule: %s", err)
		}

		return nil
	}
}

// testAccApprovalRuleProjectFixtures provides the project and environment an id
// scope refers to. Octopus requires every environment in an id scope to belong
// to a phase of one of the project's lifecycles, which is why the project uses
// the default lifecycle of the space.
func testAccApprovalRuleProjectFixtures(resourceID string) string {
	return fmt.Sprintf(`
data "octopusdeploy_lifecycles" "default" {
  ids          = null
  partial_name = "Default Lifecycle"
  skip         = 0
  take         = 1
}

resource "octopusdeploy_project_group" "%[1]s" {
  name = "%[1]s"
}

resource "octopusdeploy_project" "%[1]s" {
  lifecycle_id     = data.octopusdeploy_lifecycles.default.lifecycles[0].id
  name             = "%[1]s"
  project_group_id = octopusdeploy_project_group.%[1]s.id
}

resource "octopusdeploy_environment" "%[1]s" {
  name = "%[1]s"
}
`, resourceID)
}

func testAccApprovalRuleTagFixtures(resourceID string) string {
	return fmt.Sprintf(`
resource "octopusdeploy_tag_set" "%[1]s_project" {
  name   = "%[1]s-project"
  scopes = ["Project"]
  type   = "MultiSelect"
}

resource "octopusdeploy_tag" "%[1]s_project" {
  name       = "APAC"
  color      = "#333333"
  tag_set_id = octopusdeploy_tag_set.%[1]s_project.id
}

resource "octopusdeploy_tag_set" "%[1]s_environment" {
  name   = "%[1]s-environment"
  scopes = ["Environment"]
  type   = "MultiSelect"
}

resource "octopusdeploy_tag" "%[1]s_environment" {
  name       = "Sydney"
  color      = "#333333"
  tag_set_id = octopusdeploy_tag_set.%[1]s_environment.id
}
`, resourceID)
}

// testAccApprovalRuleTeams provides two teams with stable names, so an update
// can change the rule's approvers without renaming anything.
func testAccApprovalRuleTeams(resourceID string) string {
	return fmt.Sprintf(`
resource "octopusdeploy_team" "%[1]s_a" {
  name = "%[1]s-a"
}

resource "octopusdeploy_team" "%[1]s_b" {
  name = "%[1]s-b"
}
`, resourceID)
}

// testAccApprovalRuleTwoEnvironmentFixtures provides a project with two
// environments and two teams, so the order of the members of each of the rule's
// collections can be varied without changing what the rule holds.
func testAccApprovalRuleTwoEnvironmentFixtures(resourceID string) string {
	return fmt.Sprintf(`
data "octopusdeploy_lifecycles" "default" {
  ids          = null
  partial_name = "Default Lifecycle"
  skip         = 0
  take         = 1
}

resource "octopusdeploy_project_group" "%[1]s" {
  name = "%[1]s"
}

resource "octopusdeploy_project" "%[1]s" {
  lifecycle_id     = data.octopusdeploy_lifecycles.default.lifecycles[0].id
  name             = "%[1]s"
  project_group_id = octopusdeploy_project_group.%[1]s.id
}

resource "octopusdeploy_environment" "%[1]s_first" {
  name = "%[1]s first"
}

resource "octopusdeploy_environment" "%[1]s_second" {
  name = "%[1]s second"
}

resource "octopusdeploy_team" "%[1]s_a" {
  name = "%[1]s-a"
}

resource "octopusdeploy_team" "%[1]s_b" {
  name = "%[1]s-b"
}
`, resourceID)
}

func testAccApprovalRuleScopeOrderConfig(resourceID, firstEnvironment, secondEnvironment, firstTeam, secondTeam string) string {
	return testAccApprovalRuleTwoEnvironmentFixtures(resourceID) + fmt.Sprintf(`
resource "octopusdeploy_approval_rule" "%[1]s" {
  name                       = "%[1]s"
  minimum_approvers_required = 1

  approving_team_ids = [octopusdeploy_team.%[1]s_%[4]s.id, octopusdeploy_team.%[1]s_%[5]s.id]

  id_scopes = [
    {
      project_id      = octopusdeploy_project.%[1]s.id
      environment_ids = [octopusdeploy_environment.%[1]s_%[2]s.id, octopusdeploy_environment.%[1]s_%[3]s.id]
    }
  ]
}
`, resourceID, firstEnvironment, secondEnvironment, firstTeam, secondTeam)
}

func testAccApprovalRuleSingleEnvironmentScopeConfig(resourceID string) string {
	return testAccApprovalRuleTwoEnvironmentFixtures(resourceID) + fmt.Sprintf(`
resource "octopusdeploy_approval_rule" "%[1]s" {
  name                       = "%[1]s"
  minimum_approvers_required = 1

  approving_team_ids = [octopusdeploy_team.%[1]s_a.id, octopusdeploy_team.%[1]s_b.id]

  id_scopes = [
    {
      project_id      = octopusdeploy_project.%[1]s.id
      environment_ids = [octopusdeploy_environment.%[1]s_second.id]
    }
  ]
}
`, resourceID)
}

func testAccApprovalRuleScopedByIdConfig(resourceID, ruleName, description string) string {
	return testAccApprovalRuleProjectFixtures(resourceID) + testAccApprovalRuleTeams(resourceID) + fmt.Sprintf(`
resource "octopusdeploy_approval_rule" "%[1]s" {
  name                         = "%[2]s"
  description                  = "%[3]s"
  tenant_approval_strategy     = "PerRelease"
  deployment_approval_strategy = "PerRelease"
  minimum_approvers_required   = 2
  allow_self_approval          = false
  is_disabled                  = false
  approving_team_ids           = [octopusdeploy_team.%[1]s_a.id]

  id_scopes = [
    {
      project_id      = octopusdeploy_project.%[1]s.id
      environment_ids = [octopusdeploy_environment.%[1]s.id]
    }
  ]
}
`, resourceID, ruleName, description)
}

func testAccApprovalRuleScopedByIdUpdatedConfig(resourceID, ruleName string) string {
	return testAccApprovalRuleProjectFixtures(resourceID) + testAccApprovalRuleTeams(resourceID) + fmt.Sprintf(`
resource "octopusdeploy_approval_rule" "%[1]s" {
  name                         = "%[2]s"
  description                  = "Updated approval rule"
  tenant_approval_strategy     = "PerTenant"
  deployment_approval_strategy = "PerDeployment"
  minimum_approvers_required   = 3
  allow_self_approval          = true
  is_disabled                  = true
  approving_team_ids           = [octopusdeploy_team.%[1]s_a.id, octopusdeploy_team.%[1]s_b.id]

  id_scopes = [
    {
      project_id      = octopusdeploy_project.%[1]s.id
      environment_ids = [octopusdeploy_environment.%[1]s.id]
    }
  ]
}
`, resourceID, ruleName)
}

func testAccApprovalRuleTagScopedRule(resourceID, teamReference string) string {
	return fmt.Sprintf(`
resource "octopusdeploy_approval_rule" "%[1]s" {
  name                       = "%[1]s"
  minimum_approvers_required = 1
  approving_team_ids         = [%[2]s]

  tag_scopes = [
    {
      project_tags     = [octopusdeploy_tag.%[1]s_project.id]
      environment_tags = [octopusdeploy_tag.%[1]s_environment.id]
    }
  ]
}
`, resourceID, teamReference)
}

func testAccApprovalRuleScopedByTagConfig(resourceID string) string {
	return testAccApprovalRuleTeams(resourceID) + testAccApprovalRuleTagFixtures(resourceID) +
		testAccApprovalRuleTagScopedRule(resourceID, fmt.Sprintf("octopusdeploy_team.%[1]s_a.id", resourceID))
}

func testAccApprovalRuleScopedByTagWithFixturesConfig(resourceID string) string {
	return testAccApprovalRuleProjectFixtures(resourceID) + testAccApprovalRuleTeams(resourceID) + testAccApprovalRuleTagFixtures(resourceID) +
		testAccApprovalRuleTagScopedRule(resourceID, fmt.Sprintf("octopusdeploy_team.%[1]s_a.id", resourceID))
}

func testAccApprovalRuleDisabledWithoutScopesConfig(resourceID string) string {
	return fmt.Sprintf(`
resource "octopusdeploy_team" "%[1]s" {
  name = "%[1]s"
}

resource "octopusdeploy_approval_rule" "%[1]s" {
  name               = "%[1]s"
  is_disabled        = true
  approving_team_ids = [octopusdeploy_team.%[1]s.id]
}
`, resourceID)
}

func testAccApprovalRuleWithoutApproversConfig(resourceID string) string {
	return testAccApprovalRuleProjectFixtures(resourceID) + fmt.Sprintf(`
resource "octopusdeploy_approval_rule" "%[1]s" {
  name = "%[1]s"

  id_scopes = [
    {
      project_id      = octopusdeploy_project.%[1]s.id
      environment_ids = [octopusdeploy_environment.%[1]s.id]
    }
  ]
}
`, resourceID)
}

func testAccApprovalRuleEnabledWithoutScopesConfig(resourceID string) string {
	return fmt.Sprintf(`
resource "octopusdeploy_team" "%[1]s" {
  name = "%[1]s"
}

resource "octopusdeploy_approval_rule" "%[1]s" {
  name               = "%[1]s"
  approving_team_ids = [octopusdeploy_team.%[1]s.id]
}
`, resourceID)
}

func testAccApprovalRuleWithContradictingStrategyConfig(resourceID string) string {
	return testAccApprovalRuleProjectFixtures(resourceID) + fmt.Sprintf(`
resource "octopusdeploy_team" "%[1]s" {
  name = "%[1]s"
}

resource "octopusdeploy_approval_rule" "%[1]s" {
  name               = "%[1]s"
  scoping_strategy   = "Tag"
  approving_team_ids = [octopusdeploy_team.%[1]s.id]

  id_scopes = [
    {
      project_id      = octopusdeploy_project.%[1]s.id
      environment_ids = [octopusdeploy_environment.%[1]s.id]
    }
  ]
}
`, resourceID)
}

func testAccApprovalRuleWithBothScopeTypesConfig(resourceID string) string {
	return testAccApprovalRuleProjectFixtures(resourceID) + fmt.Sprintf(`
resource "octopusdeploy_team" "%[1]s" {
  name = "%[1]s"
}
`, resourceID) + testAccApprovalRuleTagFixtures(resourceID) + fmt.Sprintf(`
resource "octopusdeploy_approval_rule" "%[1]s" {
  name               = "%[1]s"
  approving_team_ids = [octopusdeploy_team.%[1]s.id]

  id_scopes = [
    {
      project_id      = octopusdeploy_project.%[1]s.id
      environment_ids = [octopusdeploy_environment.%[1]s.id]
    }
  ]

  tag_scopes = [
    {
      project_tags     = [octopusdeploy_tag.%[1]s_project.id]
      environment_tags = [octopusdeploy_tag.%[1]s_environment.id]
    }
  ]
}
`, resourceID)
}

func testAccApprovalRuleWithInvalidScopingStrategyConfig(resourceID string) string {
	return fmt.Sprintf(`
resource "octopusdeploy_team" "%[1]s" {
  name = "%[1]s"
}

resource "octopusdeploy_approval_rule" "%[1]s" {
  name               = "%[1]s"
  scoping_strategy   = "Everywhere"
  is_disabled        = true
  approving_team_ids = [octopusdeploy_team.%[1]s.id]
}
`, resourceID)
}
