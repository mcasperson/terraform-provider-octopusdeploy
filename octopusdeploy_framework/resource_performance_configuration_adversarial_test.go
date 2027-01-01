package octopusdeploy_framework

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"testing"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	frameworkResource "github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/stretchr/testify/require"
)

// The performance settings are one system-scoped string, read from
// /api/performanceconfiguration and written to the same path with a PUT. Octopus
// deserialises the body into SetPerformanceConfigurationCommand, whose single
// property is a C# enum: it is refused when it is missing, null, a boolean or a
// float, but any integer is accepted whatever its range and is stored as one,
// and the text of a member is matched case-insensitively with the surrounding
// white space ignored. The provider always sends the whole section, so the value
// it sends is always one of the two members it allows.

// dashboardRefreshToggle is the feature toggle the portal reads instead of the
// setting: while it is enabled the project dashboard always renders with
// VirtualizeColumns, so the stored value does nothing. Octopus enables it by
// default in every environment.
const dashboardRefreshToggle = "dashboard-refresh"

func performanceConfigurationSection() schemas.ConfigurationSection {
	for _, section := range schemas.ConfigurationSections {
		if section.ResourceName == "performance_configuration" {
			return section
		}
	}
	panic("there is no performance_configuration section")
}

func performanceConfigurationConfig(name string, body string) string {
	return fmt.Sprintf("resource \"octopusdeploy_performance_configuration\" %q {\n%s\n}\n", name, body)
}

const performanceConfigurationAddress = "octopusdeploy_performance_configuration.test"

// writePerformanceConfiguration writes the setting through the API, the way
// another client would. raw is the JSON of the value, so that a number reaches
// Octopus as a number rather than as a float, which it refuses.
func writePerformanceConfiguration(t *testing.T, raw string) {
	t.Helper()
	require.NoError(t, writeConfigurationSection(octoClient, performanceConfigurationSection(),
		map[string]any{"DefaultDashboardRenderMode": json.RawMessage(raw)}))
}

func setPerformanceConfiguration(t *testing.T, mode string) {
	t.Helper()
	encoded, err := json.Marshal(mode)
	require.NoError(t, err)
	writePerformanceConfiguration(t, string(encoded))
}

// testPerformanceConfiguration runs the steps and puts the setting back whatever
// happens, so the shared test server is left as it was found.
func testPerformanceConfiguration(t *testing.T, steps ...resource.TestStep) {
	t.Helper()
	TestAccPreCheck(t)
	section := performanceConfigurationSection()
	before, err := readConfigurationSection(octoClient, section)
	require.NoError(t, err)
	t.Cleanup(func() {
		require.NoError(t, writeConfigurationSection(octoClient, section, before))
	})
	resource.Test(t, resource.TestCase{ProtoV6ProviderFactories: ProtoV6ProviderFactories(), Steps: steps})
}

func checkPerformanceConfiguration(mode string) resource.TestCheckFunc {
	return testConfigurationSectionAPI(performanceConfigurationSection(), map[string]string{"DefaultDashboardRenderMode": mode})
}

func performanceConfigurationValue(r *configurationSectionResource, settings map[string]any) tftypes.Value {
	schema := r.section.GetResourceSchema()
	objectType := schema.Type().TerraformType(context.Background()).(tftypes.Object)
	values := map[string]tftypes.Value{}
	for name, attributeType := range objectType.AttributeTypes {
		values[name] = tftypes.NewValue(attributeType, settings[name])
	}
	return tftypes.NewValue(objectType, values)
}

// While the dashboard-refresh toggle is on the portal ignores the setting
// altogether, and nothing else in the plan shows that, so the plan has to say
// it. The value the toggle forces needs no warning: it is what the dashboard
// does anyway.
func TestPerformanceConfigurationToggleWarning(t *testing.T) {
	for name, test := range map[string]struct {
		setting  any
		toggles  map[string]bool
		warnings int
	}{
		"overridden value, toggle enabled":     {setting: "VirtualizeRowsAndColumns", toggles: map[string]bool{dashboardRefreshToggle: true}, warnings: 1},
		"overridden value, toggle disabled":    {setting: "VirtualizeRowsAndColumns", toggles: map[string]bool{dashboardRefreshToggle: false}},
		"overridden value, toggle not listed":  {setting: "VirtualizeRowsAndColumns", toggles: map[string]bool{}},
		"overridden value, toggles unreadable": {setting: "VirtualizeRowsAndColumns"},
		"forced value, toggle enabled":         {setting: "VirtualizeColumns", toggles: map[string]bool{dashboardRefreshToggle: true}},
		"left out, toggle enabled":             {setting: nil, toggles: map[string]bool{dashboardRefreshToggle: true}},
		"not known yet":                        {setting: tftypes.UnknownValue, toggles: map[string]bool{dashboardRefreshToggle: true}},
		"another toggle enabled":               {setting: "VirtualizeRowsAndColumns", toggles: map[string]bool{"some-other-toggle": true}},
	} {
		t.Run(name, func(t *testing.T) {
			r := &configurationSectionResource{
				Config:  &Config{FeatureToggles: test.toggles, OctopusVersion: "2027.1.1"},
				section: performanceConfigurationSection(),
			}
			schema := r.section.GetResourceSchema()
			value := performanceConfigurationValue(r, map[string]any{"default_dashboard_render_mode": test.setting})
			request := frameworkResource.ModifyPlanRequest{
				Config: tfsdk.Config{Schema: schema, Raw: value},
				Plan:   tfsdk.Plan{Schema: schema, Raw: value},
				State:  tfsdk.State{Schema: schema, Raw: tftypes.NewValue(value.Type(), nil)},
			}
			response := frameworkResource.ModifyPlanResponse{Plan: request.Plan}
			r.ModifyPlan(context.Background(), request, &response)
			require.False(t, response.Diagnostics.HasError(), "%v", response.Diagnostics)
			require.Equal(t, test.warnings, response.Diagnostics.WarningsCount(), "%v", response.Diagnostics)
			if test.warnings > 0 {
				require.Contains(t, response.Diagnostics.Warnings()[0].Detail(), dashboardRefreshToggle)
				require.Contains(t, response.Diagnostics.Warnings()[0].Detail(), "`VirtualizeColumns`")
			}
		})
	}
}

// The import guard accepts only the singleton's fixed ID, while Octopus matches
// the path case-insensitively, so "Performance" would work at the API. The guard
// refuses before it touches the state, so only the refusals are checked here;
// the accepted ID is checked by the import step of the acceptance test, which
// needs the schema and a live instance.
func TestPerformanceConfigurationImportStateRefusesWrongID(t *testing.T) {
	require.Equal(t, "performance", performanceConfigurationSection().ID)

	r := &configurationSectionResource{section: performanceConfigurationSection()}
	for _, id := range []string{"bogus", "Performance", "performance/extra", "Spaces-1:performance", "", "machines"} {
		resp := &frameworkResource.ImportStateResponse{}
		r.ImportState(context.Background(), frameworkResource.ImportStateRequest{ID: id}, resp)
		require.True(t, resp.Diagnostics.HasError(), "import with ID %q should be refused", id)
		require.Equal(t, "unexpected ID for Performance settings", resp.Diagnostics.Errors()[0].Summary())
	}
}

func TestAccPerformanceConfigurationAdversarialImport(t *testing.T) {
	parallelExclusive(t, "performance_configuration")
	testPerformanceConfiguration(t,
		resource.TestStep{
			Config: performanceConfigurationConfig("test", "  default_dashboard_render_mode = \"VirtualizeRowsAndColumns\""),
			Check:  checkPerformanceConfiguration("VirtualizeRowsAndColumns"),
		},
		resource.TestStep{
			ResourceName:  performanceConfigurationAddress,
			ImportState:   true,
			ImportStateId: "bogus",
			ExpectError:   regexp.MustCompile(`unexpected ID for Performance settings`),
		},
		resource.TestStep{
			ResourceName:  performanceConfigurationAddress,
			ImportState:   true,
			ImportStateId: "Performance",
			ExpectError:   regexp.MustCompile(`unexpected ID for Performance settings`),
		},
		resource.TestStep{
			ResourceName:      performanceConfigurationAddress,
			ImportState:       true,
			ImportStateId:     performanceConfigurationSection().ID,
			ImportStateVerify: true,
		},
	)
}

// Two resources that give the setting different values would undo each other in
// every apply: Octopus overwrites the document and holds no version of it to
// refuse a stale write. The plan refuses the pair.
func TestAccPerformanceConfigurationAdversarialConflictingResourcesRefused(t *testing.T) {
	parallelExclusive(t, "performance_configuration")
	testPerformanceConfiguration(t,
		resource.TestStep{
			Config: performanceConfigurationConfig("a", "  default_dashboard_render_mode = \"VirtualizeColumns\"") +
				performanceConfigurationConfig("b", "  default_dashboard_render_mode = \"VirtualizeRowsAndColumns\""),
			PlanOnly:    true,
			ExpectError: regexp.MustCompile(`another resource gives default_dashboard_render_mode a different value`),
		},
		resource.TestStep{
			Config: performanceConfigurationConfig("a", "  default_dashboard_render_mode = \"VirtualizeColumns\"") +
				performanceConfigurationConfig("b", "  default_dashboard_render_mode = \"VirtualizeColumns\""),
			Check: checkPerformanceConfiguration("VirtualizeColumns"),
		},
	)
}

// Octopus accepts an integer for the setting whatever its range, and 2147483648
// wraps to the smallest int32. The state has to report the number Octopus holds
// rather than the exponent form fmt gives a float64, and applying a legal value
// has to put it back.
func TestAccPerformanceConfigurationAdversarialOutOfBandNumberIsReported(t *testing.T) {
	parallelExclusive(t, "performance_configuration")
	config := performanceConfigurationConfig("test", "  default_dashboard_render_mode = \"VirtualizeColumns\"")
	testPerformanceConfiguration(t,
		resource.TestStep{
			Config: config,
			Check:  checkPerformanceConfiguration("VirtualizeColumns"),
		},
		resource.TestStep{
			PreConfig:          func() { writePerformanceConfiguration(t, "2147483648") },
			Config:             config,
			PlanOnly:           true,
			ExpectNonEmptyPlan: true,
		},
		// An import is the only place the value Octopus holds can be read into
		// the state, because a configuration cannot name it.
		resource.TestStep{
			ResourceName:  performanceConfigurationAddress,
			ImportState:   true,
			ImportStateId: performanceConfigurationSection().ID,
			Check: resource.ComposeTestCheckFunc(
				resource.TestCheckResourceAttr(performanceConfigurationAddress, "default_dashboard_render_mode", "-2147483648"),
				checkPerformanceConfiguration("-2147483648"),
			),
		},
		resource.TestStep{
			Config: config,
			Check:  checkPerformanceConfiguration("VirtualizeColumns"),
			ConfigPlanChecks: resource.ConfigPlanChecks{PostApplyPostRefresh: []plancheck.PlanCheck{
				plancheck.ExpectEmptyPlan(),
			}},
		},
	)
}

// A number Octopus holds is kept when the configuration leaves the attribute
// out: the write sends back what the server holds, and the plan stays empty.
func TestAccPerformanceConfigurationAdversarialOutOfBandNumberLeftOut(t *testing.T) {
	parallelExclusive(t, "performance_configuration")
	testPerformanceConfiguration(t,
		resource.TestStep{
			PreConfig: func() { writePerformanceConfiguration(t, "99") },
			Config:    performanceConfigurationConfig("test", ""),
			Check: resource.ComposeTestCheckFunc(
				resource.TestCheckResourceAttr(performanceConfigurationAddress, "default_dashboard_render_mode", "99"),
				checkPerformanceConfiguration("99"),
			),
			ConfigPlanChecks: resource.ConfigPlanChecks{PostApplyPostRefresh: []plancheck.PlanCheck{
				plancheck.ExpectEmptyPlan(),
			}},
		},
	)
}

// Octopus matches the member's text case-insensitively and ignores white space
// around it, and answers its own spelling, so a value another client wrote in
// another spelling leaves no permanent diff.
func TestAccPerformanceConfigurationAdversarialOutOfBandSpellingConverges(t *testing.T) {
	parallelExclusive(t, "performance_configuration")
	config := performanceConfigurationConfig("test", "  default_dashboard_render_mode = \"VirtualizeColumns\"")
	testPerformanceConfiguration(t,
		resource.TestStep{
			Config: config,
			Check:  checkPerformanceConfiguration("VirtualizeColumns"),
		},
		resource.TestStep{
			PreConfig: func() { setPerformanceConfiguration(t, "  virtualizecolumns  ") },
			Config:    config,
			Check:     checkPerformanceConfiguration("VirtualizeColumns"),
			ConfigPlanChecks: resource.ConfigPlanChecks{PostApplyPostRefresh: []plancheck.PlanCheck{
				plancheck.ExpectEmptyPlan(),
			}},
		},
	)
}

// A setting the configuration leaves out keeps the value Octopus holds, also when
// that value changes outside Terraform.
func TestAccPerformanceConfigurationLeftOutKeepsTheValueInOctopus(t *testing.T) {
	parallelExclusive(t, "performance_configuration")
	testPerformanceConfiguration(t,
		resource.TestStep{
			Config: performanceConfigurationConfig("test", ""),
			Check:  checkPerformanceConfiguration("VirtualizeColumns"),
		},
		resource.TestStep{
			PreConfig: func() { setPerformanceConfiguration(t, "VirtualizeRowsAndColumns") },
			Config:    performanceConfigurationConfig("test", ""),
			Check:     checkPerformanceConfiguration("VirtualizeRowsAndColumns"),
		},
		resource.TestStep{
			Config: performanceConfigurationConfig("test", ""),
			ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
				plancheck.ExpectResourceAction(performanceConfigurationAddress, plancheck.ResourceActionNoop),
			}},
			Check: checkPerformanceConfiguration("VirtualizeRowsAndColumns"),
		},
	)
}

// The setting is inert while the dashboard-refresh toggle is on, but Octopus
// still stores and answers what was written, and both the resource and the data
// source still report it. The plan warning is the only thing that says the value
// does nothing.
func TestAccPerformanceConfigurationAdversarialInertSettingIsStillWritten(t *testing.T) {
	parallelExclusive(t, "performance_configuration")
	config := func(mode string) string {
		return performanceConfigurationConfig("test", fmt.Sprintf("  default_dashboard_render_mode = %q", mode)) +
			"data \"octopusdeploy_performance_configuration\" \"test\" {\n" +
			"  depends_on = [" + performanceConfigurationAddress + "]\n" +
			"}\n"
	}
	testPerformanceConfiguration(t,
		resource.TestStep{
			Config: config("VirtualizeRowsAndColumns"),
			Check: resource.ComposeTestCheckFunc(
				checkPerformanceConfiguration("VirtualizeRowsAndColumns"),
				resource.TestCheckResourceAttr("data.octopusdeploy_performance_configuration.test", "default_dashboard_render_mode", "VirtualizeRowsAndColumns"),
			),
			ConfigPlanChecks: resource.ConfigPlanChecks{PostApplyPostRefresh: []plancheck.PlanCheck{
				plancheck.ExpectEmptyPlan(),
			}},
		},
		resource.TestStep{
			Config: config("VirtualizeColumns"),
			Check: resource.ComposeTestCheckFunc(
				checkPerformanceConfiguration("VirtualizeColumns"),
				resource.TestCheckResourceAttr("data.octopusdeploy_performance_configuration.test", "default_dashboard_render_mode", "VirtualizeColumns"),
			),
		},
	)
}

// A whole number Octopus answers as a number has to reach the state as the number
// it is: fmt.Sprint of a float64 renders the int32 range in exponent form, which
// no reader can match against what Octopus holds.
func TestConfigurationTextFormatsWholeNumbers(t *testing.T) {
	for _, test := range []struct {
		raw  any
		want string
	}{
		{float64(99), "99"},
		{float64(-1), "-1"},
		{float64(0), "0"},
		{float64(-2147483648), "-2147483648"},
		{float64(2147483647), "2147483647"},
		{float64(1e21), "1000000000000000000000"},
		{json.Number("2147483648"), "2147483648"},
		{json.Number("1.5"), "1.5"},
		{"VirtualizeColumns", "VirtualizeColumns"},
		{true, "true"},
		{nil, "<nil>"},
		{[]any{"a", float64(3)}, "[a 3]"},
		{map[string]any{"a": float64(1)}, "map[a:1]"},
	} {
		require.Equal(t, test.want, configurationText(test.raw), "%v", test.raw)
	}
}
