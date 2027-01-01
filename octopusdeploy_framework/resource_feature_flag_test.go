package octopusdeploy_framework

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/tagsets"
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

func TestAccFeatureFlagPhasesAndRules(t *testing.T) {
	t.Parallel()
	resourceID := testAccFeatureFlagResourceID()
	flagPrefix := "octopusdeploy_feature_flag." + resourceID

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccFeatureFlagPhasesConfig(resourceID, "Rolling the redesign out gradually"),
				Check: resource.ComposeTestCheckFunc(
					testAccFeatureFlagExists(flagPrefix),
					resource.TestCheckResourceAttrPair(flagPrefix, "project_id", "octopusdeploy_project."+resourceID, "id"),
					resource.TestCheckResourceAttr(flagPrefix, "name", resourceID+" flag"),
					resource.TestCheckResourceAttr(flagPrefix, "slug", resourceID+"-flag"),
					resource.TestCheckResourceAttr(flagPrefix, "description", "Rolling the redesign out gradually"),
					resource.TestCheckResourceAttr(flagPrefix, "default_is_enabled", "false"),
					resource.TestCheckResourceAttrSet(flagPrefix, "id"),
					resource.TestCheckResourceAttrSet(flagPrefix, "space_id"),
					resource.TestCheckResourceAttrSet(flagPrefix, "created"),
					resource.TestCheckResourceAttr(flagPrefix, "environments.#", "1"),
					resource.TestCheckResourceAttrPair(flagPrefix, "environments.0.environment_id", "octopusdeploy_environment."+resourceID+"_beta", "id"),
					resource.TestCheckResourceAttr(flagPrefix, "environments.0.is_enabled", "true"),
					resource.TestCheckResourceAttr(flagPrefix, "environments.0.phases.#", "2"),
					resource.TestCheckResourceAttr(flagPrefix, "environments.0.phases.0.name", "Beta cohort"),
					resource.TestCheckResourceAttr(flagPrefix, "environments.0.phases.0.is_enabled", "true"),
					resource.TestCheckResourceAttr(flagPrefix, "environments.0.phases.0.rules.#", "1"),
					resource.TestCheckResourceAttr(flagPrefix, "environments.0.phases.0.rules.0.name", "named tenants on a new enough release"),
					resource.TestCheckResourceAttr(flagPrefix, "environments.0.phases.0.rules.0.conditions.#", "2"),
					resource.TestCheckResourceAttr(flagPrefix, "environments.0.phases.0.rules.0.conditions.0.type", "tenant-is-one-of"),
					resource.TestCheckTypeSetElemAttrPair(flagPrefix, "environments.0.phases.0.rules.0.conditions.0.tenant_ids.*", "octopusdeploy_tenant."+resourceID, "id"),
					resource.TestCheckResourceAttr(flagPrefix, "environments.0.phases.0.rules.0.conditions.1.type", "version-is-at-least"),
					resource.TestCheckResourceAttr(flagPrefix, "environments.0.phases.0.rules.0.conditions.1.version", "2.1.0"),
					resource.TestCheckResourceAttr(flagPrefix, "environments.0.phases.0.triggers.#", "0"),
					resource.TestCheckResourceAttr(flagPrefix, "environments.0.phases.1.name", "Everyone else"),
					resource.TestCheckResourceAttr(flagPrefix, "environments.0.phases.1.rules.0.conditions.0.type", "percentage-by-tenant"),
					resource.TestCheckResourceAttr(flagPrefix, "environments.0.phases.1.rules.0.conditions.0.percentage", "50"),
					resource.TestCheckResourceAttr(flagPrefix, "environments.0.phases.1.triggers.#", "1"),
					resource.TestCheckResourceAttr(flagPrefix, "environments.0.phases.1.triggers.0.type", "relative-to-previous-phase"),
					resource.TestCheckResourceAttr(flagPrefix, "environments.0.phases.1.triggers.0.unit", "Days"),
					resource.TestCheckResourceAttr(flagPrefix, "environments.0.phases.1.triggers.0.value", "7"),
					// Octopus assigns the phase identifiers, so they are read back
					// rather than planned. A relative trigger's due date is
					// worked out once the phase before it has run.
					resource.TestCheckResourceAttrSet(flagPrefix, "environments.0.phases.0.id"),
					resource.TestCheckResourceAttrSet(flagPrefix, "environments.0.phases.1.id"),
				),
			},
			{
				Config: testAccFeatureFlagPhasesUpdatedConfig(resourceID),
				Check: resource.ComposeTestCheckFunc(
					testAccFeatureFlagExists(flagPrefix),
					resource.TestCheckResourceAttr(flagPrefix, "description", "Updated rollout"),
					resource.TestCheckResourceAttr(flagPrefix, "default_is_enabled", "true"),
					resource.TestCheckResourceAttr(flagPrefix, "environments.#", "2"),
					resource.TestCheckResourceAttr(flagPrefix, "environments.0.phases.1.rules.0.conditions.0.percentage", "60"),
					resource.TestCheckResourceAttr(flagPrefix, "environments.0.phases.1.triggers.0.value", "14"),
					resource.TestCheckResourceAttr(flagPrefix, "environments.1.phases.#", "1"),
					resource.TestCheckResourceAttr(flagPrefix, "environments.1.phases.0.name", "Preview"),
					resource.TestCheckResourceAttr(flagPrefix, "environments.1.phases.0.rules.0.conditions.0.type", "tenant-is-one-of"),
					resource.TestCheckTypeSetElemAttrPair(flagPrefix, "environments.1.phases.0.rules.0.conditions.0.tenant_ids.*", "octopusdeploy_tenant."+resourceID, "id"),
				),
			},
		},
	})
}

// TestAccFeatureFlagPhasesKeepTheirIdentifiers checks that editing an existing
// phase leaves it in place. Octopus replaces a phase it is not given the
// identifier for, which restarts its schedule.
func TestAccFeatureFlagPhasesKeepTheirIdentifiers(t *testing.T) {
	t.Parallel()
	resourceID := testAccFeatureFlagResourceID()
	flagPrefix := "octopusdeploy_feature_flag." + resourceID

	var firstPhaseID string

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccFeatureFlagPhasesConfig(resourceID, "Two phases"),
				Check: resource.ComposeTestCheckFunc(
					testAccFeatureFlagCapturePhaseID(flagPrefix, "environments.0.phases.0.id", &firstPhaseID),
				),
			},
			{
				Config: testAccFeatureFlagThirdPhaseConfig(resourceID),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(flagPrefix, "environments.0.phases.#", "3"),
					testAccFeatureFlagPhaseIsUnchanged(flagPrefix, "environments.0.phases.0.id", &firstPhaseID),
					resource.TestCheckResourceAttrSet(flagPrefix, "environments.0.phases.2.id"),
				),
			},
		},
	})
}

// TestAccFeatureFlagDefaultIsEnabled covers a flag that is enabled by default,
// which the create endpoint cannot express, so the flag has to be updated once
// Octopus has created it.
func TestAccFeatureFlagDefaultIsEnabled(t *testing.T) {
	t.Parallel()
	resourceID := testAccFeatureFlagResourceID()
	flagPrefix := "octopusdeploy_feature_flag." + resourceID

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccFeatureFlagDefaultIsEnabledConfig(resourceID, true),
				Check: resource.ComposeTestCheckFunc(
					testAccFeatureFlagExists(flagPrefix),
					resource.TestCheckResourceAttr(flagPrefix, "default_is_enabled", "true"),
					resource.TestCheckResourceAttr(flagPrefix, "environments.0.phases.0.name", "Everyone"),
				),
			},
			{
				Config: testAccFeatureFlagDefaultIsEnabledConfig(resourceID, false),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(flagPrefix, "default_is_enabled", "false"),
				),
			},
		},
	})
}

// TestAccFeatureFlagAbsoluteDateTrigger checks that an absolute date trigger is
// stored the way it was written. Octopus pads the time to milliseconds and
// answers a time zone with one of its own identifiers, either of which would
// leave a change in every plan if the response were stored as it was.
func TestAccFeatureFlagAbsoluteDateTrigger(t *testing.T) {
	t.Parallel()
	resourceID := testAccFeatureFlagResourceID()
	flagPrefix := "octopusdeploy_feature_flag." + resourceID

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccFeatureFlagAbsoluteDateConfig(resourceID, "2027-06-01T09:30:00", "UTC"),
				Check: resource.ComposeTestCheckFunc(
					testAccFeatureFlagExists(flagPrefix),
					resource.TestCheckResourceAttr(flagPrefix, "environments.0.phases.0.triggers.0.type", "absolute-date"),
					resource.TestCheckResourceAttr(flagPrefix, "environments.0.phases.0.triggers.0.enable_at", "2027-06-01T09:30:00"),
					resource.TestCheckResourceAttr(flagPrefix, "environments.0.phases.0.triggers.0.timezone", "UTC"),
					resource.TestCheckResourceAttrSet(flagPrefix, "environments.0.phases.0.due_at"),
				),
			},
		},
	})
}

// TestAccFeatureFlagEnvironmentsFollowConfigurationOrder checks that the
// environments of a flag are held in the order the configuration lists them.
// Octopus answers them sorted by identifier, which would move list elements
// between the plan and the applied state.
func TestAccFeatureFlagEnvironmentsFollowConfigurationOrder(t *testing.T) {
	t.Parallel()
	resourceID := testAccFeatureFlagResourceID()
	flagPrefix := "octopusdeploy_feature_flag." + resourceID

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccFeatureFlagEnvironmentOrderConfig(resourceID),
				Check: resource.ComposeTestCheckFunc(
					testAccFeatureFlagExists(flagPrefix),
					resource.TestCheckResourceAttr(flagPrefix, "environments.#", "2"),
					testAccFeatureFlagEnvironmentIsHighest(flagPrefix, "environments.0.environment_id", resourceID),
					testAccFeatureFlagEnvironmentIsLowest(flagPrefix, "environments.1.environment_id", resourceID),
				),
			},
		},
	})
}

// TestAccFeatureFlagConditionMembersAreNotOrdered covers the collections a
// condition holds. Octopus keeps the tenants, tags and values of a condition in
// tables of its own and answers them in an order of its own, so writing the same
// members the other way round must not plan a change, and the order they come
// back in must not leak into the plan that follows.
func TestAccFeatureFlagConditionMembersAreNotOrdered(t *testing.T) {
	t.Parallel()
	resourceID := testAccFeatureFlagResourceID()
	flagPrefix := "octopusdeploy_feature_flag." + resourceID

	checkBothTenants := resource.ComposeTestCheckFunc(
		resource.TestCheckResourceAttr(flagPrefix, "environments.0.phases.0.rules.0.conditions.#", "1"),
		resource.TestCheckTypeSetElemAttrPair(flagPrefix, "environments.0.phases.0.rules.0.conditions.0.tenant_ids.*", "octopusdeploy_tenant."+resourceID+"_one", "id"),
		resource.TestCheckTypeSetElemAttrPair(flagPrefix, "environments.0.phases.0.rules.0.conditions.0.tenant_ids.*", "octopusdeploy_tenant."+resourceID+"_two", "id"),
	)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccFeatureFlagTenantConditionConfig(resourceID, "two", "one"),
				Check:  checkBothTenants,
			},
			{
				// The same two tenants, written the other way round.
				Config: testAccFeatureFlagTenantConditionConfig(resourceID, "one", "two"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(flagPrefix, plancheck.ResourceActionNoop),
					},
				},
				Check: checkBothTenants,
			},
			{
				// Dropping one of them is a real change.
				Config: testAccFeatureFlagSingleTenantConditionConfig(resourceID),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(flagPrefix, plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(flagPrefix, "environments.0.phases.0.rules.0.conditions.0.tenant_ids.#", "1"),
					resource.TestCheckTypeSetElemAttrPair(flagPrefix, "environments.0.phases.0.rules.0.conditions.0.tenant_ids.*", "octopusdeploy_tenant."+resourceID+"_two", "id"),
				),
			},
			{
				// Nothing is left to settle.
				Config: testAccFeatureFlagSingleTenantConditionConfig(resourceID),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(flagPrefix, plancheck.ResourceActionNoop),
					},
				},
			},
		},
	})
}

// An update that leaves the slug out was refused with "The Slug field is required", and one that leaves the tags out
// removed them.
func TestAccFeatureFlagUpdateKeepsSlugAndTags(t *testing.T) {
	t.Parallel()
	TestAccPreCheck(t)
	id := strings.ToLower(acctest.RandStringFromCharSet(20, acctest.CharSetAlpha))

	// octopusdeploy_tag_set does not know the scope of feature flags
	tagSet := tagsets.NewTagSet(id)
	tagSet.Scopes = []tagsets.TagSetScope{"Feature Flag"}
	tagSet.Tags = []*tagsets.Tag{tagsets.NewTag("one", "#333333")}
	tagSet, err := tagsets.Add(octoClient, tagSet)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, tagsets.DeleteByID(octoClient, tagSet.SpaceID, tagSet.ID)) })

	config := func(description, attributes string) string {
		return testAccFeatureFlagFixtures(id) + fmt.Sprintf(`
resource "octopusdeploy_feature_flag" "%[1]s" {
  project_id   = octopusdeploy_project.%[1]s.id
  name         = "%[1]s %[2]s"
  description  = "%[2]s"
  environments = []
  %[3]s
}`, id, description, attributes)
	}
	flag := "octopusdeploy_feature_flag." + id
	holds := func(slug, tags string) resource.TestCheckFunc {
		return resource.ComposeTestCheckFunc(resource.TestCheckResourceAttr(flag, "slug", slug), resource.TestCheckResourceAttr(flag, "tags.#", tags))
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{Config: config("first", fmt.Sprintf(`tags = ["%s/one"]`, id)), Check: holds(id+"-first", "1")},
			{Config: config("second", ""), Check: holds(id+"-first", "1")},
			{Config: config("second", fmt.Sprintf("slug = \"%s-own\"\ntags = []", id)), Check: holds(id+"-own", "0")},
			{Config: config("third", ""), Check: holds(id+"-own", "0")},
		},
	})
}

func TestAccFeatureFlagImport(t *testing.T) {
	t.Parallel()
	resourceID := testAccFeatureFlagResourceID()
	flagPrefix := "octopusdeploy_feature_flag." + resourceID

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccFeatureFlagDefaultIsEnabledConfig(resourceID, false),
			},
			{
				ResourceName:      flagPrefix,
				ImportState:       true,
				ImportStateIdFunc: testAccFeatureFlagImportStateIdFunc(flagPrefix),
				ImportStateVerify: true,
			},
		},
	})
}

func TestAccFeatureFlagRejectsPercentageThatIsNotAMultipleOfTen(t *testing.T) {
	t.Parallel()
	resourceID := testAccFeatureFlagResourceID()

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccFeatureFlagPercentageConfig(resourceID, 15),
				// Diagnostics are wrapped by the CLI, so a pattern has to
				// tolerate the line break the wrapper introduces.
				ExpectError: regexp.MustCompile(`(?s)a feature flag percentage must be a multiple of\s+10`),
			},
		},
	})
}

func TestAccFeatureFlagRejectsSlugThatIsNotLowercase(t *testing.T) {
	t.Parallel()
	resourceID := testAccFeatureFlagResourceID()

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config:      testAccFeatureFlagSlugConfig(resourceID, "Checkout Redesign"),
				ExpectError: regexp.MustCompile(`(?s)must be lowercase letters and numbers separated by single\s+dashes`),
			},
		},
	})
}

func TestAccFeatureFlagRejectsConditionWithoutTenants(t *testing.T) {
	t.Parallel()
	resourceID := testAccFeatureFlagResourceID()

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config:      testAccFeatureFlagConditionConfig(resourceID, `{ type = "tenant-is-one-of" }`),
				ExpectError: regexp.MustCompile(`(?s)must list at least one tenant in\s+tenant_ids`),
			},
		},
	})
}

func TestAccFeatureFlagRejectsConditionWithUnrelatedAttributes(t *testing.T) {
	t.Parallel()
	resourceID := testAccFeatureFlagResourceID()

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccFeatureFlagConditionConfig(resourceID,
					`{ type = "version-is-at-least", version = "2.1.0", percentage = 20 }`),
				ExpectError: regexp.MustCompile(`(?s)must not populate\s+percentage`),
			},
		},
	})
}

func TestAccFeatureFlagRejectsUnknownConditionType(t *testing.T) {
	t.Parallel()
	resourceID := testAccFeatureFlagResourceID()

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config:      testAccFeatureFlagConditionConfig(resourceID, `{ type = "tenant-is-favourite" }`),
				ExpectError: regexp.MustCompile(`(?s)value must be\s+one of`),
			},
		},
	})
}

func TestAccFeatureFlagRejectsPhaseWithoutRules(t *testing.T) {
	t.Parallel()
	resourceID := testAccFeatureFlagResourceID()

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config:      testAccFeatureFlagPhaseWithoutRulesConfig(resourceID),
				ExpectError: regexp.MustCompile(`(?s)needs at least one\s+rule`),
			},
		},
	})
}

func TestAccFeatureFlagRejectsRelativeTriggerOnFirstPhase(t *testing.T) {
	t.Parallel()
	resourceID := testAccFeatureFlagResourceID()

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config:      testAccFeatureFlagRelativeTriggerOnFirstPhaseConfig(resourceID),
				ExpectError: regexp.MustCompile(`(?s)cannot have a relative trigger because it is the first\s+phase`),
			},
		},
	})
}

func TestAccFeatureFlagRejectsTheSameEnvironmentTwice(t *testing.T) {
	t.Parallel()
	resourceID := testAccFeatureFlagResourceID()

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config:      testAccFeatureFlagDuplicateEnvironmentConfig(resourceID),
				ExpectError: regexp.MustCompile(`(?s)is configured more than\s+once`),
			},
		},
	})
}

func TestExpandFeatureFlagForCreate(t *testing.T) {
	model := testFeatureFlagResourceModel("Checkout redesign")

	request, diags := expandFeatureFlagForCreate(context.Background(), &model)
	require.False(t, diags.HasError())

	require.Equal(t, "Checkout redesign", request.Name)
	require.Equal(t, "checkout-redesign", request.Slug)
	require.Equal(t, "Roll out tenant by tenant", request.Description)
	require.Equal(t, []string{"Feature Flags/beta"}, request.Tags)
	require.Len(t, request.Environments, 1)
	require.Equal(t, "Environments-1", request.Environments[0].DeploymentEnvironmentID)
	require.True(t, request.Environments[0].IsEnabled)

	phases := request.Environments[0].Phases
	require.Len(t, phases, 2)
	require.Equal(t, "Beta cohort", phases[0].Name)
	require.Equal(t, "tagged tenants", phases[0].Rules[0].Name)
	require.Equal(t, "tenant-has-tag", phases[0].Rules[0].Conditions[0].Type)
	require.Equal(t, []string{"Feature Flags/beta"}, phases[0].Rules[0].Conditions[0].Tags)
	require.Nil(t, phases[0].Rules[0].Conditions[0].Percentage)
	require.Equal(t, "2.1.0", phases[0].Rules[0].Conditions[1].Version)

	// A create cannot send phase identifiers because Octopus has not assigned
	// any yet.
	require.Empty(t, phases[0].ID)
	require.Len(t, phases[1].Triggers, 1)
	require.Equal(t, "relative-to-previous-phase", phases[1].Triggers[0].Type)
	require.Equal(t, "Days", phases[1].Triggers[0].Unit)
	require.Equal(t, int64(7), *phases[1].Triggers[0].Value)
	require.Equal(t, int64(50), *phases[1].Rules[0].Conditions[0].Percentage)
}

func TestExpandFeatureFlagForModifySendsPhaseIdentifiers(t *testing.T) {
	model := testFeatureFlagResourceModel("Checkout redesign")
	model.Environments = testFeatureFlagEnvironments(
		testFeatureFlagEnvironment("Environments-1", true,
			testFeatureFlagPhase("6bd8b2a6-9d7a-4b04-9d0d-8bd5b5f7bd11", "Beta cohort", true, []attr.Value{
				testFeatureFlagRule("tagged tenants",
					testFeatureFlagCondition(map[string]attr.Value{
						"type": types.StringValue("tenant-has-tag"),
						"tags": util.BuildStringSetOrEmpty([]string{"Feature Flags/beta"}),
					}),
				),
			}),
		),
	)

	request, diags := expandFeatureFlagForModify(context.Background(), &model)
	require.False(t, diags.HasError())
	require.Equal(t, "6bd8b2a6-9d7a-4b04-9d0d-8bd5b5f7bd11", request.Environments[0].Phases[0].ID)
	require.True(t, request.Environments[0].Phases[0].IsEnabled)
}

// TestConvertFeatureFlagToModifyRequestKeepsTheRequestedDefault checks that the
// request built from a freshly created flag carries the configured default
// rather than the value the create endpoint answered with, which is always
// disabled.
func TestConvertFeatureFlagToModifyRequestKeepsTheRequestedDefault(t *testing.T) {
	percentage := int64(100)
	flag := &featureFlag{
		ID:               "FeatureToggles-1",
		Name:             "Checkout redesign",
		Slug:             "checkout-redesign",
		DefaultIsEnabled: false,
		Tags:             []string{"Feature Flags/beta"},
		Environments: []featureFlagEnvironment{
			{
				DeploymentEnvironmentID: "Environments-1",
				IsEnabled:               true,
				Phases: []featureFlagPhase{
					{
						ID:        "3f2a4d2c-0f0f-4b98-a4f0-3f2a4d2c0f0f",
						Name:      "Everyone",
						IsEnabled: true,
						Rules: []featureFlagRule{
							{Name: "all tenants", Conditions: []featureFlagCondition{{Type: "percentage-by-tenant", Percentage: &percentage}}},
						},
					},
				},
			},
		},
	}

	request := convertFeatureFlagToModifyRequest(flag, true)
	require.True(t, request.DefaultIsEnabled)
	require.Equal(t, "3f2a4d2c-0f0f-4b98-a4f0-3f2a4d2c0f0f", request.Environments[0].Phases[0].ID)
	require.Equal(t, "percentage-by-tenant", request.Environments[0].Phases[0].Rules[0].Conditions[0].Type)
	require.Equal(t, int64(100), *request.Environments[0].Phases[0].Rules[0].Conditions[0].Percentage)
}

func TestFlattenFeatureFlag(t *testing.T) {
	percentage := int64(50)
	flag := &featureFlag{
		ID:               "FeatureToggles-1",
		SpaceID:          "Spaces-1",
		ProjectID:        "Projects-1",
		Name:             "Checkout redesign",
		Slug:             "checkout-redesign",
		Description:      "Roll out tenant by tenant",
		DefaultIsEnabled: true,
		Created:          "2026-05-01T10:00:00.000+00:00",
		Environments: []featureFlagEnvironment{
			{
				DeploymentEnvironmentID: "Environments-1",
				IsEnabled:               true,
				Phases: []featureFlagPhase{
					{
						ID:        "3f2a4d2c-0f0f-4b98-a4f0-3f2a4d2c0f0f",
						Name:      "Beta cohort",
						IsEnabled: true,
						DueAt:     "2026-05-08T10:00:00.000+00:00",
						Rules: []featureFlagRule{
							{
								Name: "half of the tenants",
								Conditions: []featureFlagCondition{
									{Type: "percentage-by-tenant", Percentage: &percentage},
								},
							},
						},
						Triggers: []featureFlagTrigger{
							{Type: "relative-to-previous-phase", Unit: "Days", Value: func() *int64 { value := int64(7); return &value }()},
						},
					},
				},
			},
		},
	}

	var model schemas.FeatureFlagResourceModel
	var diags diag.Diagnostics
	flattenFeatureFlag(flag, &model, &diags)
	require.False(t, diags.HasError())

	require.Equal(t, "FeatureToggles-1", model.ID.ValueString())
	require.Equal(t, "Spaces-1", model.SpaceID.ValueString())
	require.Equal(t, "Projects-1", model.ProjectID.ValueString())
	require.Equal(t, "checkout-redesign", model.Slug.ValueString())
	require.True(t, model.DefaultIsEnabled.ValueBool())
	require.Equal(t, "2026-05-01T10:00:00.000+00:00", model.Created.ValueString())
	require.True(t, model.RolloutGroupID.IsNull())

	// A flag that answers with no tags holds an empty set, because a configuration can name one.
	require.False(t, model.Tags.IsNull())
	require.Empty(t, model.Tags.Elements())

	environments := model.Environments.Elements()
	require.Len(t, environments, 1)

	environment := environments[0].(types.Object)
	require.Equal(t, "Environments-1", environment.Attributes()["environment_id"].(types.String).ValueString())

	phases := environment.Attributes()["phases"].(types.List).Elements()
	require.Len(t, phases, 1)

	phase := phases[0].(types.Object)
	require.Equal(t, "3f2a4d2c-0f0f-4b98-a4f0-3f2a4d2c0f0f", phase.Attributes()["id"].(types.String).ValueString())
	require.Equal(t, "2026-05-08T10:00:00.000+00:00", phase.Attributes()["due_at"].(types.String).ValueString())
	require.True(t, phase.Attributes()["enabled_at"].(types.String).IsNull())

	conditions := phase.Attributes()["rules"].(types.List).Elements()[0].(types.Object).Attributes()["conditions"].(types.List).Elements()
	require.Equal(t, "percentage-by-tenant", conditions[0].(types.Object).Attributes()["type"].(types.String).ValueString())
	require.Equal(t, int64(50), conditions[0].(types.Object).Attributes()["percentage"].(types.Int64).ValueInt64())
	require.True(t, conditions[0].(types.Object).Attributes()["tenant_ids"].(types.Set).IsNull())

	triggers := phase.Attributes()["triggers"].(types.List).Elements()
	require.Equal(t, "relative-to-previous-phase", triggers[0].(types.Object).Attributes()["type"].(types.String).ValueString())
	require.Equal(t, int64(7), triggers[0].(types.Object).Attributes()["value"].(types.Int64).ValueInt64())
	require.True(t, triggers[0].(types.Object).Attributes()["enable_at"].(types.String).IsNull())
	require.False(t, diags.HasError())
}

func TestOrderFeatureFlagEnvironments(t *testing.T) {
	found := []featureFlagEnvironment{
		{DeploymentEnvironmentID: "Environments-1"},
		{DeploymentEnvironmentID: "Environments-2"},
		{DeploymentEnvironmentID: "Environments-3"},
	}

	ordered := orderFeatureFlagEnvironments(found, []string{"Environments-3", "Environments-1"})

	require.Equal(t, []string{"Environments-3", "Environments-1", "Environments-2"}, featureFlagEnvironmentIDs(ordered))

	// The response is left alone when the configuration gives no order to
	// follow.
	require.Equal(t, []string{"Environments-1", "Environments-2", "Environments-3"}, featureFlagEnvironmentIDs(orderFeatureFlagEnvironments(found, nil)))
	require.Equal(t, []string{"Environments-1", "Environments-2", "Environments-3"}, featureFlagEnvironmentIDs(found))
}

func TestValidateFeatureFlagEnvironments(t *testing.T) {
	percentage := int64(50)
	condition := featureFlagConditionRequest{Type: "percentage-by-tenant", Percentage: &percentage}

	err := validateFeatureFlagEnvironments([]featureFlagEnvironmentRequest{
		{DeploymentEnvironmentID: "Environments-1"},
		{DeploymentEnvironmentID: "Environments-1"},
	})
	require.EqualError(t, err, "the environment Environments-1 is configured more than once; a feature flag configures each environment once")

	err = validateFeatureFlagEnvironments([]featureFlagEnvironmentRequest{
		{
			DeploymentEnvironmentID: "Environments-1",
			Phases: []featureFlagPhaseRequest{
				{
					Name:  "Beta",
					Rules: []featureFlagRuleRequest{},
				},
			},
		},
	})
	require.EqualError(t, err, "the phase 'Beta' needs at least one rule; a phase without rules never matches and Octopus rejects it")

	err = validateFeatureFlagEnvironments([]featureFlagEnvironmentRequest{
		{
			DeploymentEnvironmentID: "Environments-1",
			Phases: []featureFlagPhaseRequest{
				{
					Name:  "Beta",
					Rules: []featureFlagRuleRequest{{Name: "nothing to match"}},
				},
			},
		},
	})
	require.EqualError(t, err, "the rule 'nothing to match' of the phase 'Beta' needs at least one condition")

	err = validateFeatureFlagEnvironments([]featureFlagEnvironmentRequest{
		{
			DeploymentEnvironmentID: "Environments-1",
			Phases: []featureFlagPhaseRequest{
				{
					Name:     "Beta",
					Rules:    []featureFlagRuleRequest{{Name: "some tenants", Conditions: []featureFlagConditionRequest{condition}}},
					Triggers: []featureFlagTriggerRequest{{Type: "relative-to-previous-phase"}},
				},
			},
		},
	})
	require.EqualError(t, err, "the phase 'Beta' cannot have a relative trigger because it is the first phase of Environments-1")

	// The same trigger is fine once a phase precedes it, provided it carries
	// the delay a relative trigger needs.
	delay := int64(7)
	err = validateFeatureFlagEnvironments([]featureFlagEnvironmentRequest{
		{
			DeploymentEnvironmentID: "Environments-1",
			Phases: []featureFlagPhaseRequest{
				{Name: "Beta", Rules: []featureFlagRuleRequest{{Name: "some tenants", Conditions: []featureFlagConditionRequest{condition}}}},
				{
					Name:     "Everyone",
					Rules:    []featureFlagRuleRequest{{Name: "every tenant", Conditions: []featureFlagConditionRequest{condition}}},
					Triggers: []featureFlagTriggerRequest{{Type: "relative-to-previous-phase", Unit: "Days", Value: &delay}},
				},
			},
		},
	})
	require.NoError(t, err)
}

// TestAssignFeatureFlagPhaseIDs checks that the identifiers held in state are
// handed back to the phases an update re-states, matched by name within the same
// environment. A phase Octopus has not seen before keeps an empty identifier so
// that it is created rather than replacing an existing phase.
func TestAssignFeatureFlagPhaseIDs(t *testing.T) {
	state := testFeatureFlagEnvironments(
		testFeatureFlagEnvironment("Environments-1", true,
			testFeatureFlagPhase("4f1c0a9e-1f2c-4d7a-9a3f-6e0b3f0c9a11", "Beta cohort", true, []attr.Value{}),
			testFeatureFlagPhase("b2f8f6e5-3c2d-4a1e-8b9c-0d7e6f5a4b3c", "Everyone else", true, []attr.Value{}),
		),
		testFeatureFlagEnvironment("Environments-2", true,
			testFeatureFlagPhase("7c9d0e1f-2a3b-4c5d-6e7f-8091a2b3c4d5", "Beta cohort", true, []attr.Value{}),
		),
	)

	request := []featureFlagEnvironmentRequest{
		{
			DeploymentEnvironmentID: "Environments-1",
			Phases: []featureFlagPhaseRequest{
				{Name: "Everyone else"},
				{Name: "Beta cohort"},
				{Name: "A phase that has not existed before"},
			},
		},
		{
			DeploymentEnvironmentID: "Environments-2",
			Phases:                  []featureFlagPhaseRequest{{Name: "Beta cohort"}},
		},
		{
			DeploymentEnvironmentID: "Environments-3",
			Phases:                  []featureFlagPhaseRequest{{Name: "Beta cohort"}},
		},
	}

	var diags diag.Diagnostics
	assignFeatureFlagPhaseIDs(context.Background(), request, state, &diags)
	require.False(t, diags.HasError())

	require.Equal(t, "b2f8f6e5-3c2d-4a1e-8b9c-0d7e6f5a4b3c", request[0].Phases[0].ID)
	require.Equal(t, "4f1c0a9e-1f2c-4d7a-9a3f-6e0b3f0c9a11", request[0].Phases[1].ID)
	require.Empty(t, request[0].Phases[2].ID)
	require.Equal(t, "7c9d0e1f-2a3b-4c5d-6e7f-8091a2b3c4d5", request[1].Phases[0].ID)

	// An environment with no state has no identifiers to carry over, so its
	// phases keep the same name without borrowing another environment's ID.
	require.Empty(t, request[2].Phases[0].ID)
}

func TestValidateFeatureFlagCondition(t *testing.T) {
	require.EqualError(t, validateFeatureFlagCondition(featureFlagConditionRequest{Type: "tenant-is-one-of"}),
		`with type "tenant-is-one-of" must list at least one tenant in tenant_ids`)

	require.EqualError(t, validateFeatureFlagCondition(featureFlagConditionRequest{Type: "percentage-by-tenant"}),
		`with type "percentage-by-tenant" must supply a percentage`)

	require.EqualError(t, validateFeatureFlagCondition(featureFlagConditionRequest{
		Type:       "tenant-has-tag",
		Tags:       []string{"Feature Flags/beta"},
		Percentage: func() *int64 { percentage := int64(20); return &percentage }(),
	}), `with type "tenant-has-tag" must not populate percentage`)

	require.NoError(t, validateFeatureFlagCondition(featureFlagConditionRequest{
		Type:       "percentage-by-tenant",
		Percentage: func() *int64 { percentage := int64(30); return &percentage }(),
	}))

	require.NoError(t, validateFeatureFlagCondition(featureFlagConditionRequest{
		Type:   "context-attribute-is-one-of",
		Key:    "Channel",
		Values: []string{"Beta"},
	}))
}

func TestFilterFeatureFlagSummaries(t *testing.T) {
	found := []*featureFlagSummary{
		{ID: "FeatureToggles-1", Name: "Checkout redesign"},
		{ID: "FeatureToggles-2", Name: "Checkout redesign experiment"},
		{ID: "FeatureToggles-3", Name: "Shipping cost"},
	}

	require.Equal(t, []string{"FeatureToggles-1"}, featureFlagSummaryIDs(filterFeatureFlagSummaries(found, nil, "Checkout redesign", "")))
	require.Equal(t, []string{"FeatureToggles-1", "FeatureToggles-2"}, featureFlagSummaryIDs(filterFeatureFlagSummaries(found, nil, "", "checkout")))
	require.Equal(t, []string{"FeatureToggles-1", "FeatureToggles-2"}, featureFlagSummaryIDs(filterFeatureFlagSummaries(found, nil, "", "CHECKOUT")))
	require.Equal(t, []string{"FeatureToggles-3"}, featureFlagSummaryIDs(filterFeatureFlagSummaries(found, []string{"FeatureToggles-3"}, "", "")))
	require.Equal(t, []string{"FeatureToggles-2"}, featureFlagSummaryIDs(filterFeatureFlagSummaries(found, []string{"FeatureToggles-2"}, "Checkout redesign experiment", "redesign")))
	// An exact name never matches on a prefix, while the same string as a
	// partial name does.
	require.Empty(t, filterFeatureFlagSummaries(found, nil, "Checkout", ""))
	require.Equal(t, []string{"FeatureToggles-1", "FeatureToggles-2"}, featureFlagSummaryIDs(filterFeatureFlagSummaries(found, nil, "", "Checkout")))
}

func TestPageFeatureFlagSummaries(t *testing.T) {
	found := []*featureFlagSummary{
		{ID: "FeatureToggles-1"},
		{ID: "FeatureToggles-2"},
		{ID: "FeatureToggles-3"},
	}

	require.Equal(t, []string{"FeatureToggles-2", "FeatureToggles-3"}, featureFlagSummaryIDs(pageFeatureFlagSummaries(found, 1, 0)))
	require.Equal(t, []string{"FeatureToggles-2"}, featureFlagSummaryIDs(pageFeatureFlagSummaries(found, 1, 1)))
	require.Empty(t, pageFeatureFlagSummaries(found, 3, 0))
	require.Equal(t, []string{"FeatureToggles-1", "FeatureToggles-2", "FeatureToggles-3"}, featureFlagSummaryIDs(pageFeatureFlagSummaries(found, 0, 10)))
}

func TestSameWallClockTime(t *testing.T) {
	require.True(t, sameWallClockTime("2027-06-01T09:30:00", "2027-06-01T09:30:00.000"))
	require.True(t, sameWallClockTime("2027-06-01T09:30:00.000", "2027-06-01T09:30:00"))
	require.False(t, sameWallClockTime("2027-06-01T09:30:00", "2027-06-01T09:30:01.000"))
	require.False(t, sameWallClockTime("2027-06-01T09:30:00", "not a time"))
}

func testAccFeatureFlagExists(name string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[name]
		if !ok {
			return fmt.Errorf("not found: %s", name)
		}

		if rs.Primary.ID == "" {
			return fmt.Errorf("no ID is set")
		}

		_, err := getFeatureFlag(octoClient, octoClient.GetSpaceID(), rs.Primary.Attributes["project_id"], rs.Primary.ID)
		if err != nil {
			return fmt.Errorf("error retrieving feature flag: %s", err)
		}

		return nil
	}
}

// testAccFeatureFlagCapturePhaseID remembers the identifier Octopus gave a
// phase so a later step can check that editing the flag kept it.
func testAccFeatureFlagCapturePhaseID(name string, attribute string, destination *string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[name]
		if !ok {
			return fmt.Errorf("not found: %s", name)
		}

		*destination = rs.Primary.Attributes[attribute]
		if *destination == "" {
			return fmt.Errorf("no phase identifier stored in %s", attribute)
		}

		return nil
	}
}

func testAccFeatureFlagPhaseIsUnchanged(name string, attribute string, expected *string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[name]
		if !ok {
			return fmt.Errorf("not found: %s", name)
		}

		if rs.Primary.Attributes[attribute] != *expected {
			return fmt.Errorf("phase %s was replaced: %s became %s", attribute, *expected, rs.Primary.Attributes[attribute])
		}

		return nil
	}
}

// testAccFeatureFlagEnvironmentIsHighest and
// testAccFeatureFlagEnvironmentIsLowest compare a stored environment against the
// pair the configuration asks for. The configuration lists the pair in reverse
// order of their identifiers, which is the opposite of the order Octopus
// answers them in.
func testAccFeatureFlagEnvironmentIsHighest(name string, attribute string, resourceID string) resource.TestCheckFunc {
	return testAccFeatureFlagEnvironmentIsPairedWith(name, attribute, resourceID, true)
}

func testAccFeatureFlagEnvironmentIsLowest(name string, attribute string, resourceID string) resource.TestCheckFunc {
	return testAccFeatureFlagEnvironmentIsPairedWith(name, attribute, resourceID, false)
}

func testAccFeatureFlagEnvironmentIsPairedWith(name string, attribute string, resourceID string, highest bool) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[name]
		if !ok {
			return fmt.Errorf("not found: %s", name)
		}

		first, err := testAccFeatureFlagFixtureID(s, resourceID, "first")
		if err != nil {
			return err
		}

		second, err := testAccFeatureFlagFixtureID(s, resourceID, "second")
		if err != nil {
			return err
		}

		lower, higher := first, second
		if second < first {
			lower, higher = second, first
		}

		expected := lower
		if highest {
			expected = higher
		}

		stored := rs.Primary.Attributes[attribute]
		if stored != expected {
			return fmt.Errorf("%s holds %s, expected %s, so the environments are not held in the order the configuration gives them", attribute, stored, expected)
		}

		return nil
	}
}

func testAccFeatureFlagFixtureID(s *terraform.State, resourceID string, suffix string) (string, error) {
	rs, ok := s.RootModule().Resources["octopusdeploy_environment."+resourceID+"_"+suffix]
	if !ok {
		return "", fmt.Errorf("not found: octopusdeploy_environment.%s_%s", resourceID, suffix)
	}

	return rs.Primary.ID, nil
}

func testAccFeatureFlagImportStateIdFunc(resourceName string) resource.ImportStateIdFunc {
	return func(s *terraform.State) (string, error) {
		rs, ok := s.RootModule().Resources[resourceName]
		if !ok {
			return "", fmt.Errorf("not found: %s", resourceName)
		}

		return fmt.Sprintf("%s:%s", rs.Primary.Attributes["project_id"], rs.Primary.ID), nil
	}
}

// testAccFeatureFlagResourceID returns a random identifier that is usable as a
// Terraform resource name, a flag name and a flag slug, all of which have to be
// lowercase.
func testAccFeatureFlagResourceID() string {
	return strings.ToLower(acctest.RandStringFromCharSet(20, acctest.CharSetAlpha))
}

// testAccFeatureFlagFixtures provides the project the flag belongs to, two
// environments and a tenant. New projects always use rule-based feature flags,
// so no additional setup is needed on the project itself.
func testAccFeatureFlagFixtures(resourceID string) string {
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

resource "octopusdeploy_environment" "%[1]s_beta" {
  name = "%[1]s-beta"
}

resource "octopusdeploy_environment" "%[1]s_preview" {
  name = "%[1]s-preview"
}

resource "octopusdeploy_environment" "%[1]s_first" {
  name = "%[1]s-first"
}

resource "octopusdeploy_environment" "%[1]s_second" {
  name = "%[1]s-second"
}

resource "octopusdeploy_tenant" "%[1]s" {
  name = "%[1]s"
}
`, resourceID)
}

func testAccFeatureFlagPhasesConfig(resourceID string, description string) string {
	return testAccFeatureFlagFixtures(resourceID) + fmt.Sprintf(`
resource "octopusdeploy_feature_flag" "%[1]s" {
  project_id  = octopusdeploy_project.%[1]s.id
  name        = "%[1]s flag"
  slug        = "%[1]s-flag"
  description = "%[2]s"

  environments = [
    {
      environment_id = octopusdeploy_environment.%[1]s_beta.id
      is_enabled     = true

      phases = [
        {
          name       = "Beta cohort"
          is_enabled = true

          rules = [
            {
              name = "named tenants on a new enough release"

              conditions = [
                {
                  type       = "tenant-is-one-of"
                  tenant_ids = [octopusdeploy_tenant.%[1]s.id]
                },
                {
                  type    = "version-is-at-least"
                  version = "2.1.0"
                }
              ]
            }
          ]
        },
        {
          name       = "Everyone else"
          is_enabled = true

          rules = [
            {
              name = "half of the tenants"

              conditions = [
                {
                  type       = "percentage-by-tenant"
                  percentage = 50
                }
              ]
            }
          ]

          triggers = [
            {
              type  = "relative-to-previous-phase"
              unit  = "Days"
              value = 7
            }
          ]
        }
      ]
    }
  ]
}
`, resourceID, description)
}

func testAccFeatureFlagPhasesUpdatedConfig(resourceID string) string {
	return testAccFeatureFlagFixtures(resourceID) + fmt.Sprintf(`
resource "octopusdeploy_feature_flag" "%[1]s" {
  project_id         = octopusdeploy_project.%[1]s.id
  name               = "%[1]s flag"
  slug               = "%[1]s-flag"
  description        = "Updated rollout"
  default_is_enabled = true

  environments = [
    {
      environment_id = octopusdeploy_environment.%[1]s_beta.id
      is_enabled     = true

      phases = [
        {
          name       = "Beta cohort"
          is_enabled = true

          rules = [
            {
              name = "named tenants"

              conditions = [
                {
                  type       = "tenant-is-one-of"
                  tenant_ids = [octopusdeploy_tenant.%[1]s.id]
                }
              ]
            }
          ]
        },
        {
          name       = "Everyone else"
          is_enabled = true

          rules = [
            {
              name = "most of the tenants"

              conditions = [
                {
                  type       = "percentage-by-tenant"
                  percentage = 60
                }
              ]
            }
          ]

          triggers = [
            {
              type  = "relative-to-previous-phase"
              unit  = "Days"
              value = 14
            }
          ]
        }
      ]
    },
    {
      environment_id = octopusdeploy_environment.%[1]s_preview.id
      is_enabled     = true

      phases = [
        {
          name       = "Preview"
          is_enabled = true

          rules = [
            {
              name = "named tenants"

              conditions = [
                {
                  type       = "tenant-is-one-of"
                  tenant_ids = [octopusdeploy_tenant.%[1]s.id]
                }
              ]
            }
          ]
        }
      ]
    }
  ]
}
`, resourceID)
}

func testAccFeatureFlagThirdPhaseConfig(resourceID string) string {
	return testAccFeatureFlagFixtures(resourceID) + fmt.Sprintf(`
resource "octopusdeploy_feature_flag" "%[1]s" {
  project_id  = octopusdeploy_project.%[1]s.id
  name        = "%[1]s flag"
  slug        = "%[1]s-flag"
  description = "Three phases"

  environments = [
    {
      environment_id = octopusdeploy_environment.%[1]s_beta.id
      is_enabled     = true

      phases = [
        {
          name       = "Beta cohort"
          is_enabled = true

          rules = [
            {
              name = "beta channels"

              conditions = [
                {
                  type   = "context-attribute-is-one-of"
                  key    = "Channel"
                  values = ["Beta", "Preview"]
                }
              ]
            }
          ]
        },
        {
          name       = "Everyone else"
          is_enabled = true

          rules = [
            {
              name = "half of the tenants"

              conditions = [
                {
                  type       = "percentage-by-tenant"
                  percentage = 50
                }
              ]
            }
          ]

          triggers = [
            {
              type  = "relative-to-previous-phase"
              unit  = "Days"
              value = 7
            }
          ]
        },
        {
          name       = "Everyone"
          is_enabled = true

          rules = [
            {
              name = "every tenant"

              conditions = [
                {
                  type       = "percentage-by-tenant"
                  percentage = 100
                }
              ]
            }
          ]

          triggers = [
            {
              type  = "relative-to-previous-phase"
              unit  = "Days"
              value = 7
            }
          ]
        }
      ]
    }
  ]
}
`, resourceID)
}

func testAccFeatureFlagDefaultIsEnabledConfig(resourceID string, defaultIsEnabled bool) string {
	return testAccFeatureFlagFixtures(resourceID) + fmt.Sprintf(`
resource "octopusdeploy_feature_flag" "%[1]s" {
  project_id         = octopusdeploy_project.%[1]s.id
  name               = "%[1]s flag"
  slug               = "%[1]s-flag"
  default_is_enabled = %[2]t

  environments = [
    {
      environment_id = octopusdeploy_environment.%[1]s_beta.id
      is_enabled     = true

      phases = [
        {
          name       = "Everyone"
          is_enabled = true

          rules = [
            {
              name = "every tenant"

              conditions = [
                {
                  type       = "percentage-by-tenant"
                  percentage = 100
                }
              ]
            }
          ]
        }
      ]
    }
  ]
}
`, resourceID, defaultIsEnabled)
}

func testAccFeatureFlagAbsoluteDateConfig(resourceID string, enableAt string, timezone string) string {
	return testAccFeatureFlagFixtures(resourceID) + fmt.Sprintf(`
resource "octopusdeploy_feature_flag" "%[1]s" {
  project_id = octopusdeploy_project.%[1]s.id
  name       = "%[1]s flag"
  slug       = "%[1]s-flag"

  environments = [
    {
      environment_id = octopusdeploy_environment.%[1]s_beta.id
      is_enabled     = true

      phases = [
        {
          name       = "Scheduled"
          is_enabled = false

          rules = [
            {
              name = "named tenants"

              conditions = [
                {
                  type       = "tenant-is-one-of"
                  tenant_ids = [octopusdeploy_tenant.%[1]s.id]
                }
              ]
            }
          ]

          triggers = [
            {
              type       = "absolute-date"
              enable_at  = "%[2]s"
              timezone   = "%[3]s"
            }
          ]
        }
      ]
    }
  ]
}
`, resourceID, enableAt, timezone)
}

// testAccFeatureFlagEnvironmentOrderConfig asks for the two pair environments in
// reverse order of the identifiers Octopus gives them, which is the opposite of
// the order the API answers them in.
func testAccFeatureFlagEnvironmentOrderConfig(resourceID string) string {
	return testAccFeatureFlagFixtures(resourceID) + fmt.Sprintf(`
locals {
  reversed_environments = reverse(sort([
    octopusdeploy_environment.%[1]s_first.id,
    octopusdeploy_environment.%[1]s_second.id,
  ]))
}

resource "octopusdeploy_feature_flag" "%[1]s" {
  project_id = octopusdeploy_project.%[1]s.id
  name       = "%[1]s flag"
  slug       = "%[1]s-flag"

  environments = [
    {
      environment_id = local.reversed_environments[0]
      is_enabled     = true

      phases = [
        {
          name       = "Everyone"
          is_enabled = true

          rules = [
            {
              name = "every tenant"

              conditions = [
                {
                  type       = "percentage-by-tenant"
                  percentage = 100
                }
              ]
            }
          ]
        }
      ]
    },
    {
      environment_id = local.reversed_environments[1]
      is_enabled     = true

      phases = [
        {
          name       = "Everyone"
          is_enabled = true

          rules = [
            {
              name = "every tenant"

              conditions = [
                {
                  type       = "percentage-by-tenant"
                  percentage = 100
                }
              ]
            }
          ]
        }
      ]
    }
  ]
}
`, resourceID)
}

func testAccFeatureFlagPercentageConfig(resourceID string, percentage int) string {
	return testAccFeatureFlagFixtures(resourceID) + fmt.Sprintf(`
resource "octopusdeploy_feature_flag" "%[1]s" {
  project_id = octopusdeploy_project.%[1]s.id
  name       = "%[1]s flag"
  slug       = "%[1]s-flag"

  environments = [
    {
      environment_id = octopusdeploy_environment.%[1]s_beta.id
      is_enabled     = true

      phases = [
        {
          name       = "Everyone"
          is_enabled = true

          rules = [
            {
              name = "some tenants"

              conditions = [
                {
                  type       = "percentage-by-tenant"
                  percentage = %[2]d
                }
              ]
            }
          ]
        }
      ]
    }
  ]
}
`, resourceID, percentage)
}

func testAccFeatureFlagSlugConfig(resourceID string, slug string) string {
	return testAccFeatureFlagFixtures(resourceID) + fmt.Sprintf(`
resource "octopusdeploy_feature_flag" "%[1]s" {
  project_id = octopusdeploy_project.%[1]s.id
  name       = "%[1]s flag"
  slug       = "%[2]s"

  environments = [
    {
      environment_id = octopusdeploy_environment.%[1]s_beta.id
      is_enabled     = true

      phases = [
        {
          name       = "Everyone"
          is_enabled = true

          rules = [
            {
              name = "every tenant"

              conditions = [
                {
                  type       = "percentage-by-tenant"
                  percentage = 100
                }
              ]
            }
          ]
        }
      ]
    }
  ]
}
`, resourceID, slug)
}

func testAccFeatureFlagTenantConditionConfig(resourceID, first, second string) string {
	return testAccFeatureFlagFixtures(resourceID) + fmt.Sprintf(`
resource "octopusdeploy_tenant" "%[1]s_one" {
  name = "%[1]s-one"
}

resource "octopusdeploy_tenant" "%[1]s_two" {
  name = "%[1]s-two"
}

resource "octopusdeploy_feature_flag" "%[1]s" {
  project_id = octopusdeploy_project.%[1]s.id
  name       = "%[1]s flag"
  slug       = "%[1]s-flag"

  environments = [
    {
      environment_id = octopusdeploy_environment.%[1]s_beta.id
      is_enabled     = true

      phases = [
        {
          name       = "Named tenants"
          is_enabled = true

          rules = [
            {
              name = "the named tenants"

              conditions = [
                {
                  type       = "tenant-is-one-of"
                  tenant_ids = [octopusdeploy_tenant.%[1]s_%[2]s.id, octopusdeploy_tenant.%[1]s_%[3]s.id]
                }
              ]
            }
          ]
        }
      ]
    }
  ]
}
`, resourceID, first, second)
}

func testAccFeatureFlagSingleTenantConditionConfig(resourceID string) string {
	return testAccFeatureFlagFixtures(resourceID) + `
resource "octopusdeploy_tenant" "` + resourceID + `_one" {
  name = "` + resourceID + `-one"
}

resource "octopusdeploy_tenant" "` + resourceID + `_two" {
  name = "` + resourceID + `-two"
}

resource "octopusdeploy_feature_flag" "` + resourceID + `" {
  project_id = octopusdeploy_project.` + resourceID + `.id
  name       = "` + resourceID + ` flag"
  slug       = "` + resourceID + `-flag"

  environments = [
    {
      environment_id = octopusdeploy_environment.` + resourceID + `_beta.id
      is_enabled     = true

      phases = [
        {
          name       = "Named tenants"
          is_enabled = true

          rules = [
            {
              name = "the named tenants"

              conditions = [
                {
                  type       = "tenant-is-one-of"
                  tenant_ids = [octopusdeploy_tenant.` + resourceID + `_two.id]
                }
              ]
            }
          ]
        }
      ]
    }
  ]
}
`
}

func testAccFeatureFlagConditionConfig(resourceID string, condition string) string {
	return testAccFeatureFlagFixtures(resourceID) + fmt.Sprintf(`
resource "octopusdeploy_feature_flag" "%[1]s" {
  project_id = octopusdeploy_project.%[1]s.id
  name       = "%[1]s flag"
  slug       = "%[1]s-flag"

  environments = [
    {
      environment_id = octopusdeploy_environment.%[1]s_beta.id
      is_enabled     = true

      phases = [
        {
          name       = "Everyone"
          is_enabled = true

          rules = [
            {
              name       = "condition under test"
              conditions = [%[2]s]
            }
          ]
        }
      ]
    }
  ]
}
`, resourceID, condition)
}

func testAccFeatureFlagPhaseWithoutRulesConfig(resourceID string) string {
	return testAccFeatureFlagFixtures(resourceID) + fmt.Sprintf(`
resource "octopusdeploy_feature_flag" "%[1]s" {
  project_id = octopusdeploy_project.%[1]s.id
  name       = "%[1]s flag"
  slug       = "%[1]s-flag"

  environments = [
    {
      environment_id = octopusdeploy_environment.%[1]s_beta.id
      is_enabled     = true

      phases = [
        {
          name       = "Nobody yet"
          is_enabled = false
          rules      = []
        }
      ]
    }
  ]
}
`, resourceID)
}

func testAccFeatureFlagRelativeTriggerOnFirstPhaseConfig(resourceID string) string {
	return testAccFeatureFlagFixtures(resourceID) + fmt.Sprintf(`
resource "octopusdeploy_feature_flag" "%[1]s" {
  project_id = octopusdeploy_project.%[1]s.id
  name       = "%[1]s flag"
  slug       = "%[1]s-flag"

  environments = [
    {
      environment_id = octopusdeploy_environment.%[1]s_beta.id
      is_enabled     = true

      phases = [
        {
          name       = "Everyone"
          is_enabled = true

          rules = [
            {
              name = "every tenant"

              conditions = [
                {
                  type       = "percentage-by-tenant"
                  percentage = 100
                }
              ]
            }
          ]

          triggers = [
            {
              type  = "relative-to-previous-phase"
              unit  = "Days"
              value = 7
            }
          ]
        }
      ]
    }
  ]
}
`, resourceID)
}

func testAccFeatureFlagDuplicateEnvironmentConfig(resourceID string) string {
	return testAccFeatureFlagFixtures(resourceID) + fmt.Sprintf(`
resource "octopusdeploy_feature_flag" "%[1]s" {
  project_id = octopusdeploy_project.%[1]s.id
  name       = "%[1]s flag"
  slug       = "%[1]s-flag"

  environments = [
    {
      environment_id = octopusdeploy_environment.%[1]s_beta.id
      is_enabled     = true

      phases = [
        {
          name       = "Everyone"
          is_enabled = true

          rules = [
            {
              name = "every tenant"

              conditions = [
                {
                  type       = "percentage-by-tenant"
                  percentage = 100
                }
              ]
            }
          ]
        }
      ]
    },
    {
      environment_id = octopusdeploy_environment.%[1]s_beta.id
      is_enabled     = true

      phases = [
        {
          name       = "Everyone"
          is_enabled = true

          rules = [
            {
              name = "every tenant"

              conditions = [
                {
                  type       = "percentage-by-tenant"
                  percentage = 100
                }
              ]
            }
          ]
        }
      ]
    }
  ]
}
`, resourceID)
}

func testFeatureFlagResourceModel(name string) schemas.FeatureFlagResourceModel {
	return schemas.FeatureFlagResourceModel{
		Name:             types.StringValue(name),
		Slug:             types.StringValue("checkout-redesign"),
		Description:      types.StringValue("Roll out tenant by tenant"),
		ProjectID:        types.StringValue("Projects-1"),
		DefaultIsEnabled: types.BoolValue(false),
		Tags:             util.BuildStringSetOrEmpty([]string{"Feature Flags/beta"}),
		RolloutGroupID:   types.StringNull(),
		Environments: testFeatureFlagEnvironments(
			testFeatureFlagEnvironment("Environments-1", true,
				testFeatureFlagPhase("", "Beta cohort", true, []attr.Value{
					testFeatureFlagRule("tagged tenants",
						testFeatureFlagCondition(map[string]attr.Value{
							"type": types.StringValue("tenant-has-tag"),
							"tags": util.BuildStringSetOrEmpty([]string{"Feature Flags/beta"}),
						}),
						testFeatureFlagCondition(map[string]attr.Value{
							"type":    types.StringValue("version-is-at-least"),
							"version": types.StringValue("2.1.0"),
						}),
					),
				}),
				testFeatureFlagPhase("", "Everyone else", true, []attr.Value{
					testFeatureFlagRule("half of the tenants",
						testFeatureFlagCondition(map[string]attr.Value{
							"type":       types.StringValue("percentage-by-tenant"),
							"percentage": types.Int64Value(50),
						}),
					),
				},
					testFeatureFlagTrigger(map[string]attr.Value{
						"type":  types.StringValue("relative-to-previous-phase"),
						"unit":  types.StringValue("Days"),
						"value": types.Int64Value(7),
					}),
				),
			),
		),
	}
}

func testFeatureFlagEnvironments(environments ...attr.Value) types.List {
	return types.ListValueMust(types.ObjectType{AttrTypes: schemas.FeatureFlagResourceEnvironmentObjectType()}, environments)
}

func testFeatureFlagEnvironment(environmentID string, isEnabled bool, phases ...attr.Value) attr.Value {
	return types.ObjectValueMust(schemas.FeatureFlagResourceEnvironmentObjectType(), map[string]attr.Value{
		"environment_id": types.StringValue(environmentID),
		"is_enabled":     types.BoolValue(isEnabled),
		"phases":         types.ListValueMust(types.ObjectType{AttrTypes: schemas.FeatureFlagResourcePhaseObjectType()}, phases),
	})
}

func testFeatureFlagPhase(id string, name string, isEnabled bool, rules []attr.Value, triggers ...attr.Value) attr.Value {
	phaseID := types.StringNull()
	if id != "" {
		phaseID = types.StringValue(id)
	}

	return types.ObjectValueMust(schemas.FeatureFlagResourcePhaseObjectType(), map[string]attr.Value{
		"id":         phaseID,
		"name":       types.StringValue(name),
		"is_enabled": types.BoolValue(isEnabled),
		"enabled_at": types.StringNull(),
		"due_at":     types.StringNull(),
		"rules":      types.ListValueMust(types.ObjectType{AttrTypes: schemas.FeatureFlagResourceRuleObjectType()}, rules),
		"triggers":   types.ListValueMust(types.ObjectType{AttrTypes: schemas.FeatureFlagTriggerObjectType()}, triggers),
	})
}

func testFeatureFlagRule(name string, conditions ...attr.Value) attr.Value {
	return types.ObjectValueMust(schemas.FeatureFlagResourceRuleObjectType(), map[string]attr.Value{
		"name":       types.StringValue(name),
		"conditions": types.ListValueMust(types.ObjectType{AttrTypes: schemas.FeatureFlagResourceConditionObjectType()}, conditions),
	})
}

// testFeatureFlagCondition fills a condition object, leaving the attributes the
// condition type does not read null.
func testFeatureFlagCondition(values map[string]attr.Value) attr.Value {
	attributes := map[string]attr.Value{
		"type":       types.StringNull(),
		"tenant_ids": types.SetNull(types.StringType),
		"tags":       types.SetNull(types.StringType),
		"key":        types.StringNull(),
		"values":     types.SetNull(types.StringType),
		"version":    types.StringNull(),
		"percentage": types.Int64Null(),
	}
	for name, value := range values {
		attributes[name] = value
	}

	return types.ObjectValueMust(schemas.FeatureFlagResourceConditionObjectType(), attributes)
}

func testFeatureFlagTrigger(values map[string]attr.Value) attr.Value {
	attributes := map[string]attr.Value{
		"type":      types.StringNull(),
		"enable_at": types.StringNull(),
		"timezone":  types.StringNull(),
		"unit":      types.StringNull(),
		"value":     types.Int64Null(),
	}
	for name, value := range values {
		attributes[name] = value
	}

	return types.ObjectValueMust(schemas.FeatureFlagTriggerObjectType(), attributes)
}

func featureFlagEnvironmentIDs(environments []featureFlagEnvironment) []string {
	ids := make([]string, 0, len(environments))
	for _, environment := range environments {
		ids = append(ids, environment.DeploymentEnvironmentID)
	}

	return ids
}

func featureFlagSummaryIDs(summaries []*featureFlagSummary) []string {
	ids := make([]string, 0, len(summaries))
	for _, summary := range summaries {
		ids = append(ids, summary.ID)
	}

	return ids
}
