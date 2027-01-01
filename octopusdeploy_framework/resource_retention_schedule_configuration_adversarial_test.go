package octopusdeploy_framework

import (
	"context"
	"fmt"
	"regexp"
	"testing"

	frameworkResource "github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

func retentionScheduleConfig(cron string) string {
	return fmt.Sprintf("resource \"octopusdeploy_retention_schedule_configuration\" \"test\" {\n  cron_expression = %q\n}\n", cron)
}

func testRetentionSchedule(t *testing.T, steps ...resource.TestStep) {
	TestAccPreCheck(t)
	section := configurationSectionByName(t, "retention_schedule_configuration")
	before, err := readConfigurationSection(octoClient, section)
	if err != nil {
		t.Fatalf("reading the retention schedule before the test: %v", err)
	}
	t.Cleanup(func() {
		if err := writeConfigurationSection(octoClient, section, before); err != nil {
			t.Errorf("restoring the retention schedule: %v", err)
		}
	})
	resource.Test(t, resource.TestCase{ProtoV6ProviderFactories: ProtoV6ProviderFactories(), Steps: steps})
}

// Invalid cron expressions are refused while planning, not left to a 500
// from Octopus at apply time. The expressions were probed against a live
// server: each one was refused there.
func TestAccRetentionScheduleRefusesInvalidCron(t *testing.T) {
	parallelExclusive(t, "retention_schedule_configuration")
	for _, cron := range []string{
		"", " ", " 0 2 * * * ", "0  2 * * *", "0 2 * *", "0 2 * * * * * *",
		"@daily", "0 2 * * 8", "0 24 * * *", "60 * * * *", "*/0 * * * *",
		"*/100 * * * *", "0 2 * * 1-5/2", "0 2 30 2 *", "0 2 * * *x",
	} {
		t.Run(cron, func(t *testing.T) {
			testRetentionSchedule(t, resource.TestStep{
				Config:      retentionScheduleConfig(cron),
				ExpectError: regexp.MustCompile(`Invalid Cron Expression`),
			})
		})
	}
}

// Octopus answers a canonical spelling (numeric day of week as a name, case
// of names), while the state keeps the configured spelling, so the plan is
// empty after the apply.
func TestAccRetentionScheduleKeepsConfiguredSpelling(t *testing.T) {
	parallelExclusive(t, "retention_schedule_configuration")
	section := configurationSectionByName(t, "retention_schedule_configuration")
	configured := "0 2 * * 1"
	canonical := "0 2 * * Mon"
	testRetentionSchedule(t,
		resource.TestStep{
			Config: retentionScheduleConfig(configured),
			Check: resource.ComposeTestCheckFunc(
				resource.TestCheckResourceAttr("octopusdeploy_retention_schedule_configuration.test", "cron_expression", configured),
				testConfigurationSectionAPI(section, map[string]string{"CronExpression": canonical}),
			),
		},
		resource.TestStep{
			Config: retentionScheduleConfig(configured),
			ConfigPlanChecks: resource.ConfigPlanChecks{
				PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
			},
		},
	)
}

// A change made in Octopus after the apply is shown in the next plan, and the
// next apply writes the configured value back.
func TestAccRetentionScheduleShowsOutOfBandChange(t *testing.T) {
	parallelExclusive(t, "retention_schedule_configuration")
	section := configurationSectionByName(t, "retention_schedule_configuration")
	config := retentionScheduleConfig("0 3 * * *")
	testRetentionSchedule(t,
		resource.TestStep{
			Config: config,
			Check: resource.ComposeTestCheckFunc(
				testConfigurationSectionAPI(section, map[string]string{"CronExpression": "0 3 * * *"}),
				func(*terraform.State) error {
					return writeConfigurationSection(octoClient, section, map[string]any{"CronExpression": "0 9 * * *"})
				},
			),
			ExpectNonEmptyPlan: true,
		},
		resource.TestStep{
			Config: config,
			Check:  testConfigurationSectionAPI(section, map[string]string{"CronExpression": "0 3 * * *"}),
		},
	)
}

// The section has only one fixed import ID.
func TestRetentionScheduleImport(t *testing.T) {
	r := &configurationSectionResource{section: configurationSectionByName(t, "retention_schedule_configuration")}
	for id, valid := range map[string]bool{"retentionpolicies": true, "": false, "RetentionPolicies": false, "Spaces-1": false} {
		t.Run(id, func(t *testing.T) {
			// The framework gives the response an empty state built from the schema; a refused import never writes to it.
			schema := r.section.GetResourceSchema()
			empty := map[string]tftypes.Value{}
			objectType := schema.Type().TerraformType(context.Background()).(tftypes.Object)
			for name, attributeType := range objectType.AttributeTypes {
				empty[name] = tftypes.NewValue(attributeType, nil)
			}
			response := frameworkResource.ImportStateResponse{
				State: tfsdk.State{Schema: schema, Raw: tftypes.NewValue(objectType, empty)},
			}
			r.ImportState(context.Background(), frameworkResource.ImportStateRequest{ID: id}, &response)
			if valid != !response.Diagnostics.HasError() {
				t.Errorf("import ID %q: expected valid=%v, got diagnostics %v", id, valid, response.Diagnostics)
			}
		})
	}
}
