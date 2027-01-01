package octopusdeploy_framework

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/lifecycles"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/require"
)

const lifecycleTestAddress = "octopusdeploy_lifecycle.test"

func lifecycleTestConfig(name string, body string) string {
	return fmt.Sprintf("resource \"octopusdeploy_lifecycle\" \"test\" {\n  name = %q\n%s\n}\n", name, body)
}

func deprecatedRetention(block string, lines ...string) string {
	return fmt.Sprintf("  %s {\n    %s\n  }\n", block, strings.Join(lines, "\n    "))
}

func testAccLifecycle_inOctopus(check func(*lifecycles.Lifecycle) error) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		attributes := s.RootModule().Resources[lifecycleTestAddress].Primary
		lifecycle, err := lifecycles.GetByID(octoClient, attributes.Attributes["space_id"], attributes.ID)
		if err != nil {
			return err
		}
		return check(lifecycle)
	}
}

func expectReleaseRetention(strategy string, quantity int32) resource.TestCheckFunc {
	return testAccLifecycle_inOctopus(func(l *lifecycles.Lifecycle) error {
		if l.ReleaseRetentionPolicy.Strategy != strategy || l.ReleaseRetentionPolicy.QuantityToKeep != quantity {
			return fmt.Errorf("unexpected release retention in Octopus: %+v", *l.ReleaseRetentionPolicy)
		}
		return nil
	})
}

func lifecycleAction(action plancheck.ResourceActionType) resource.ConfigPlanChecks {
	return resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(lifecycleTestAddress, action)}}
}

// The test framework plans again after every step, and fails when that plan is not empty.
func runLifecycleTest(t *testing.T, steps ...resource.TestStep) {
	t.Helper()
	resource.Test(t, resource.TestCase{
		CheckDestroy:             testAccLifecycleCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps:                    steps,
	})
}

// https://github.com/OctopusDeploy/terraform-provider-octopusdeploy/issues/111
func TestAccLifecycleDeprecatedRetentionKeepsUnitWhenKeepingForever(t *testing.T) {
	t.Setenv(internal.DeprecationReversalsEnvVar, internal.DeprecationKeyLifecycleRetentionPolicy)
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)

	tentacle := deprecatedRetention("tentacle_retention_policy", "quantity_to_keep = 30", "should_keep_forever = false", `unit = "Items"`)
	forever := func(unit string) string {
		return deprecatedRetention("release_retention_policy", "quantity_to_keep = 0", "should_keep_forever = true", fmt.Sprintf("unit = %q", unit))
	}

	runLifecycleTest(t,
		resource.TestStep{
			Config: lifecycleTestConfig(name, forever("Days")+tentacle),
			Check: resource.ComposeTestCheckFunc(
				resource.TestCheckResourceAttr(lifecycleTestAddress, "release_retention_policy.0.unit", "Days"),
				resource.TestCheckResourceAttr(lifecycleTestAddress, "release_retention_policy.0.should_keep_forever", "true"),
				resource.TestCheckResourceAttr(lifecycleTestAddress, "tentacle_retention_policy.0.unit", "Items"),
				expectReleaseRetention(core.RetentionStrategyForever, 0),
			),
		},
		resource.TestStep{
			Config: lifecycleTestConfig(name, deprecatedRetention("release_retention_policy", "quantity_to_keep = 5", `unit = "days"`)+tentacle),
			Check:  expectReleaseRetention(core.RetentionStrategyCount, 5),
		},
		resource.TestStep{
			Config:           lifecycleTestConfig(name, forever("days")+tentacle),
			ConfigPlanChecks: lifecycleAction(plancheck.ResourceActionUpdate),
			Check: resource.ComposeTestCheckFunc(
				resource.TestCheckResourceAttr(lifecycleTestAddress, "release_retention_policy.0.unit", "days"),
				expectReleaseRetention(core.RetentionStrategyForever, 0),
			),
		},
		resource.TestStep{
			// the unit is kept for each phase as well
			Config: lifecycleTestConfig(name, "  phase {\n name = \"A\"\n"+forever("Days")+"  }\n"),
			Check:  resource.TestCheckResourceAttr(lifecycleTestAddress, "phase.0.release_retention_policy.0.unit", "Days"),
		},
	)
}

func TestAccLifecycleDeprecatedRetentionDefaults(t *testing.T) {
	t.Setenv(internal.DeprecationReversalsEnvVar, internal.DeprecationKeyLifecycleRetentionPolicy)
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)

	step := func(quantity string, forever string, unit string, strategy string, lines ...string) resource.TestStep {
		var stored int32
		_, _ = fmt.Sscan(quantity, &stored)
		return resource.TestStep{
			Config: lifecycleTestConfig(name, deprecatedRetention("release_retention_policy", lines...)),
			Check: resource.ComposeTestCheckFunc(
				resource.TestCheckResourceAttr(lifecycleTestAddress, "release_retention_policy.0.quantity_to_keep", quantity),
				resource.TestCheckResourceAttr(lifecycleTestAddress, "release_retention_policy.0.should_keep_forever", forever),
				resource.TestCheckResourceAttr(lifecycleTestAddress, "release_retention_policy.0.unit", unit),
				expectReleaseRetention(strategy, stored),
			),
		}
	}

	runLifecycleTest(t,
		step("30", "false", "Days", core.RetentionStrategyCount),
		step("0", "true", "Items", core.RetentionStrategyForever, "quantity_to_keep = 0"),
		step("3", "false", "Days", core.RetentionStrategyCount, "quantity_to_keep = 3"),
		step("0", "true", "Items", core.RetentionStrategyForever, "should_keep_forever = true"),
		step("30", "false", "items", core.RetentionStrategyCount, `unit = "items"`),
	)
}

func TestAccLifecycleDeprecatedRetentionConflicts(t *testing.T) {
	t.Setenv(internal.DeprecationReversalsEnvVar, internal.DeprecationKeyLifecycleRetentionPolicy)
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	count := deprecatedRetention("release_retention_policy", "quantity_to_keep = 3")

	runLifecycleTest(t,
		resource.TestStep{Config: lifecycleTestConfig(name, count)},
		resource.TestStep{
			Config:      lifecycleTestConfig(name, count+deprecatedRetention("tentacle_retention_with_strategy", `strategy = "Forever"`)),
			PlanOnly:    true,
			ExpectError: regexp.MustCompile("Retention blocks conflict"),
		},
		resource.TestStep{
			Config:      lifecycleTestConfig(name, count+count),
			PlanOnly:    true,
			ExpectError: regexp.MustCompile("at most 1"),
		},
		resource.TestStep{
			Config: lifecycleTestConfig(name, count),
			Check:  expectReleaseRetention(core.RetentionStrategyCount, 3),
		},
	)
}

func TestAccLifecyclePhaseRetentionAddedInOctopus(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	config := lifecycleTestConfig(name, "  phase {\n name = \"A\"\n }\n")
	var stored *lifecycles.Lifecycle

	runLifecycleTest(t,
		resource.TestStep{
			Config: config,
			Check: testAccLifecycle_inOctopus(func(l *lifecycles.Lifecycle) error {
				stored = l
				return nil
			}),
		},
		resource.TestStep{
			PreConfig: func() {
				stored.Phases[0].ReleaseRetentionPolicy = core.CountBasedRetentionPeriod(9, core.RetentionUnitDays)
				_, err := lifecycles.Update(octoClient, stored)
				require.NoError(t, err)
			},
			Config:           config,
			ConfigPlanChecks: lifecycleAction(plancheck.ResourceActionUpdate),
			Check: testAccLifecycle_inOctopus(func(l *lifecycles.Lifecycle) error {
				if l.Phases[0].ReleaseRetentionPolicy != nil {
					return fmt.Errorf("the phase still has a retention policy of its own")
				}
				return nil
			}),
		},
	)
}

func TestAccLifecyclePhaseAttributesCanBeRemoved(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	environments := fmt.Sprintf(`
resource "octopusdeploy_environment" "a" {
  name = "%[1]s a"
}
resource "octopusdeploy_environment" "b" {
  name = "%[1]s b"
}
`, name)
	phaseB := "  phase {\n name = \"B\"\n optional_deployment_targets = [octopusdeploy_environment.b.id]\n }\n"
	expectPhases := func(expected string) resource.TestCheckFunc {
		return testAccLifecycle_inOctopus(func(l *lifecycles.Lifecycle) error {
			var actual []string
			for _, p := range l.Phases {
				actual = append(actual, fmt.Sprintf("%s auto=%d optional=%d minimum=%d skip=%t priority=%t", p.Name, len(p.AutomaticDeploymentTargets),
					len(p.OptionalDeploymentTargets), p.MinimumEnvironmentsBeforePromotion, p.IsOptionalPhase, p.IsPriorityPhase))
			}
			if strings.Join(actual, "; ") != expected {
				return fmt.Errorf("expected phases %q, got %q", expected, strings.Join(actual, "; "))
			}
			return nil
		})
	}
	const b = "B auto=0 optional=1 minimum=0 skip=false priority=false"

	runLifecycleTest(t,
		resource.TestStep{
			Config: environments + lifecycleTestConfig(name, `  phase {
    name                                  = "A"
    automatic_deployment_targets          = [octopusdeploy_environment.a.id]
    is_optional_phase                     = true
    is_priority_phase                     = true
    minimum_environments_before_promotion = 1
  }
`+phaseB),
			Check: expectPhases("A auto=1 optional=0 minimum=1 skip=true priority=true; " + b),
		},
		resource.TestStep{
			Config: environments + lifecycleTestConfig(name, "  phase {\n name = \"A\"\n }\n"+phaseB),
			Check:  expectPhases("A auto=0 optional=0 minimum=0 skip=false priority=false; " + b),
		},
		resource.TestStep{
			Config: environments + lifecycleTestConfig(name, phaseB),
			Check:  expectPhases(b),
		},
		resource.TestStep{
			// a phase added at the front does not take over the environments of the one that was there
			Config: environments + lifecycleTestConfig(name, "  phase {\n name = \"A\"\n automatic_deployment_targets = [octopusdeploy_environment.a.id]\n }\n"+phaseB),
			Check:  expectPhases("A auto=1 optional=0 minimum=0 skip=false priority=false; " + b),
		},
	)
}

func TestAccLifecycleMovesToAnotherSpace(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	space := NewTestSpace(t)

	runLifecycleTest(t,
		resource.TestStep{Config: lifecycleTestConfig(name, "")},
		resource.TestStep{
			Config:           lifecycleTestConfig(name, fmt.Sprintf("  space_id = %q", space.ID)),
			ConfigPlanChecks: lifecycleAction(plancheck.ResourceActionReplace),
			Check:            resource.TestCheckResourceAttr(lifecycleTestAddress, "space_id", space.ID),
		},
	)
}

func TestAccLifecycleKeepsSurroundingWhiteSpace(t *testing.T) {
	t.Parallel()
	name := " " + acctest.RandStringFromCharSet(20, acctest.CharSetAlpha) + " "

	runLifecycleTest(t,
		resource.TestStep{
			Config: lifecycleTestConfig(name, "  description = \"  padded \"\n  phase {\n name = \" A \"\n }\n"),
			Check:  resource.TestCheckResourceAttr(lifecycleTestAddress, "name", name),
		},
		resource.TestStep{
			Config: lifecycleTestConfig(name, "  description = \" changed\"\n"),
			Check:  resource.TestCheckResourceAttr(lifecycleTestAddress, "description", " changed"),
		},
	)
}

// The strategy is known here, and the other two are only found to be null during the apply.
func TestAccLifecycleRetentionWithUnknownNullValues(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)

	runLifecycleTest(t, resource.TestStep{
		Config: `
resource "terraform_data" "values" {
  input = { unit = null, quantity = null, other = 1 }
}
` + lifecycleTestConfig(name, deprecatedRetention("release_retention_with_strategy", `strategy = "Forever"`,
			"unit = terraform_data.values.output.unit", "quantity_to_keep = terraform_data.values.output.quantity")),
		Check: expectReleaseRetention(core.RetentionStrategyForever, 0),
	})
}

func TestRetentionWithoutStrategyDefaults_stayUnknownWithTheValueTheyDependOn(t *testing.T) {
	quantity, forever, unit := schemas.RetentionWithoutStrategyDefaults(types.Int64Null(), types.BoolUnknown(), types.StringNull())
	require.True(t, quantity.IsUnknown() && forever.IsUnknown() && unit.IsUnknown())

	quantity, forever, unit = schemas.RetentionWithoutStrategyDefaults(types.Int64Unknown(), types.BoolNull(), types.StringNull())
	require.True(t, quantity.IsUnknown() && forever.IsUnknown() && unit.IsUnknown())

	_, _, unit = schemas.RetentionWithoutStrategyDefaults(types.Int64Unknown(), types.BoolUnknown(), types.StringValue("days"))
	require.Equal(t, "days", unit.ValueString())
}

func TestKeepConfiguredSpelling_toleratesPhasesAndPoliciesTerraformDoesNotKnow(t *testing.T) {
	count := func(unit string) *core.RetentionPeriod { return core.CountBasedRetentionPeriod(3, unit) }
	answered := &lifecycles.Lifecycle{Phases: []*lifecycles.Phase{
		{ID: "new", ReleaseRetentionPolicy: count("Days")},
		{ID: "a", ReleaseRetentionPolicy: count("Days"), TentacleRetentionPolicy: count("Items")},
		{ID: "extra", ReleaseRetentionPolicy: count("Days")},
	}}
	known := &lifecycles.Lifecycle{Phases: []*lifecycles.Phase{{ID: "a", ReleaseRetentionPolicy: count("days")}}}

	keepConfiguredSpelling(answered, known)

	require.Equal(t, "days", answered.Phases[1].ReleaseRetentionPolicy.Unit)
	require.Equal(t, "Items", answered.Phases[1].TentacleRetentionPolicy.Unit)
	require.Equal(t, "Days", answered.Phases[2].ReleaseRetentionPolicy.Unit)
}
