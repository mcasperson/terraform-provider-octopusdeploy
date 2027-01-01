package octopusdeploy_framework

import (
	"context"
	"fmt"
	"strconv"
	"testing"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	frameworkResource "github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/require"
)

// tentacleSha1Toggle is the feature toggle that overrides the one setting of the machine configuration: while the
// server has it enabled, the health checks of a SHA1 Tentacle fail whatever the setting says. It is enabled by
// default on Linux and Octopus Cloud servers, and disabled by default on Windows ones.
const tentacleSha1Toggle = "force-disable-tentacle-sha1-support"

func machineConfigurationSection() schemas.ConfigurationSection {
	for _, section := range schemas.ConfigurationSections {
		if section.ResourceName == "machine_configuration" {
			return section
		}
	}
	panic("there is no machine configuration section")
}

func machineConfigurationConfig(name string, body string) string {
	return fmt.Sprintf("resource \"octopusdeploy_machine_configuration\" %q {\n%s\n}\n", name, body)
}

// setMachineConfiguration writes the one setting of the section through the API, the way another client would.
func setMachineConfiguration(allowed bool) error {
	return writeConfigurationSection(octoClient, machineConfigurationSection(), map[string]any{"AllowSha1Certificates": allowed})
}

// testMachineConfiguration runs the steps, and puts the setting back whatever happens.
func testMachineConfiguration(t *testing.T, steps ...resource.TestStep) {
	TestAccPreCheck(t)
	section := machineConfigurationSection()
	before, err := readConfigurationSection(octoClient, section)
	require.NoError(t, err)
	t.Cleanup(func() {
		require.NoError(t, writeConfigurationSection(octoClient, section, before))
	})
	resource.Test(t, resource.TestCase{ProtoV6ProviderFactories: ProtoV6ProviderFactories(), Steps: steps})
}

func checkMachineConfiguration(allowed string) resource.TestCheckFunc {
	return testConfigurationSectionAPI(machineConfigurationSection(), map[string]string{"AllowSha1Certificates": allowed})
}

func machineConfigurationValue(r *configurationSectionResource, settings map[string]any) tftypes.Value {
	schema := r.section.GetResourceSchema()
	objectType := schema.Type().TerraformType(context.Background()).(tftypes.Object)
	values := map[string]tftypes.Value{}
	for name, attributeType := range objectType.AttributeTypes {
		values[name] = tftypes.NewValue(attributeType, settings[name])
	}
	return tftypes.NewValue(objectType, values)
}

// While the server's feature toggle forces the error level, a plan that names true expects behaviour Octopus does not
// have, and nothing else in the plan shows it.
func TestMachineConfigurationToggleWarning(t *testing.T) {
	for name, test := range map[string]struct {
		setting  any
		toggles  map[string]bool
		warnings int
	}{
		"true, toggle enabled":     {setting: true, toggles: map[string]bool{tentacleSha1Toggle: true}, warnings: 1},
		"true, toggle disabled":    {setting: true, toggles: map[string]bool{tentacleSha1Toggle: false}},
		"true, toggle not listed":  {setting: true, toggles: map[string]bool{}},
		"true, toggles unreadable": {setting: true},
		"false, toggle enabled":    {setting: false, toggles: map[string]bool{tentacleSha1Toggle: true}},
		"left out, toggle enabled": {setting: nil, toggles: map[string]bool{tentacleSha1Toggle: true}},
		"not known yet":            {setting: tftypes.UnknownValue, toggles: map[string]bool{tentacleSha1Toggle: true}},
		"another toggle enabled":   {setting: true, toggles: map[string]bool{"some-other-toggle": true}},
	} {
		t.Run(name, func(t *testing.T) {
			r := &configurationSectionResource{
				Config:  &Config{FeatureToggles: test.toggles, OctopusVersion: "2027.1.1"},
				section: configurationSectionByName(t, "machine_configuration"),
			}
			schema := r.section.GetResourceSchema()
			value := machineConfigurationValue(r, map[string]any{"allow_sha1_certificates": test.setting})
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
				require.Contains(t, response.Diagnostics.Warnings()[0].Detail(), tentacleSha1Toggle)
			}
		})
	}
}

// The settings are one per server, and the import ID is the section ID.
func TestMachineConfigurationImport(t *testing.T) {
	r := &configurationSectionResource{section: configurationSectionByName(t, "machine_configuration")}
	for id, valid := range map[string]bool{"machines": true, "": false, "Machines": false, "Spaces-1": false, "machine_configuration": false} {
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
			require.Equal(t, valid, !response.Diagnostics.HasError(), "%q", id)
		})
	}
}

// A setting the configuration leaves out keeps the value the server holds, and the plan is empty.
func TestAccMachineConfigurationLeftOutKeepsTheServerValue(t *testing.T) {
	parallelExclusive(t, "machine_configuration")
	TestAccPreCheck(t)
	section := machineConfigurationSection()
	server, err := readConfigurationSection(octoClient, section)
	require.NoError(t, err)
	held, ok := server["AllowSha1Certificates"].(bool)
	require.True(t, ok, "Octopus did not answer a boolean: %v", server)

	testMachineConfiguration(t,
		resource.TestStep{
			Config: machineConfigurationConfig("test", ""),
			Check: resource.ComposeTestCheckFunc(
				checkMachineConfiguration(strconv.FormatBool(held)),
				resource.TestCheckResourceAttrWith("octopusdeploy_machine_configuration.test", "allow_sha1_certificates",
					func(got string) error {
						if want := strconv.FormatBool(held); got != want {
							return fmt.Errorf("allow_sha1_certificates is %s, but Octopus holds %s", got, want)
						}
						return nil
					}),
			),
			ConfigPlanChecks: resource.ConfigPlanChecks{PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()}},
		},
	)
}

// A change made in Octopus after the apply is planned, and the next apply writes the configured value back.
func TestAccMachineConfigurationShowsAnOutOfBandChange(t *testing.T) {
	parallelExclusive(t, "machine_configuration")
	testMachineConfiguration(t,
		resource.TestStep{
			Config: machineConfigurationConfig("test", "  allow_sha1_certificates = false"),
			Check: resource.ComposeTestCheckFunc(
				checkMachineConfiguration("false"),
				func(*terraform.State) error { return setMachineConfiguration(true) },
			),
			ExpectNonEmptyPlan: true,
		},
		resource.TestStep{
			Config: machineConfigurationConfig("test", "  allow_sha1_certificates = false"),
			Check:  checkMachineConfiguration("false"),
		},
		resource.TestStep{
			Config: machineConfigurationConfig("test", "  allow_sha1_certificates = true"),
			Check:  checkMachineConfiguration("true"),
		},
	)
}
