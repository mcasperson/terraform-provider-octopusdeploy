package octopusdeploy_framework

import (
	"fmt"
	"math/big"
	"regexp"
	"testing"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/stretchr/testify/require"
)

func archiveLimitConfig(name string, body string) string {
	return fmt.Sprintf("resource \"octopusdeploy_archive_limit_configuration\" %q {\n%s\n}\n", name, body)
}

func archiveLimitSection() schemas.ConfigurationSection {
	for _, section := range schemas.ConfigurationSections {
		if section.ResourceName == "archive_limit_configuration" {
			return section
		}
	}
	panic("there is no archive limit section")
}

func setArchiveLimits(server int64, deploymentPackage int64) error {
	section := archiveLimitSection()
	return writeConfigurationSection(octoClient, section, map[string]any{
		"Id": section.ID, "OctopusServerGigabytes": server, "DeploymentPackageGigabytes": deploymentPackage,
	})
}

// testArchiveLimits runs the steps, and puts the limits back whatever happens.
func testArchiveLimits(t *testing.T, steps ...resource.TestStep) {
	TestAccPreCheck(t)
	before, err := readConfigurationSection(octoClient, archiveLimitSection())
	require.NoError(t, err)
	t.Cleanup(func() {
		require.NoError(t, writeConfigurationSection(octoClient, archiveLimitSection(), before))
	})
	require.NoError(t, setArchiveLimits(1024, 1048576))

	resource.Test(t, resource.TestCase{ProtoV6ProviderFactories: ProtoV6ProviderFactories(), Steps: steps})
}

func checkArchiveLimits(server string, deploymentPackage string) resource.TestCheckFunc {
	return testConfigurationSectionAPI(archiveLimitSection(), map[string]string{
		"OctopusServerGigabytes": server, "DeploymentPackageGigabytes": deploymentPackage,
	})
}

// Octopus multiplies the limit by 2^30 without checking for overflow. It stored 17179869185 GB as 1 GB.
func TestAccArchiveLimitOutOfRangeIsRefusedWhilePlanning(t *testing.T) {
	parallelExclusive(t, "archive_limit_configuration")
	var steps []resource.TestStep
	for _, attribute := range []string{"octopus_server_gigabytes", "deployment_package_gigabytes"} {
		for _, value := range []string{"-1", "0", "8589934592", "17179869185", "9223372036854775807"} {
			steps = append(steps, resource.TestStep{
				Config:      archiveLimitConfig("test", attribute+" = "+value),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`must\s+be\s+between\s+1\s+and\s+8589934591`),
			})
		}
	}
	testArchiveLimits(t, append(steps, resource.TestStep{
		Config: archiveLimitConfig("test", "octopus_server_gigabytes = 8589934591\ndeployment_package_gigabytes = 1"),
		Check:  checkArchiveLimits("8589934591", "1"),
	})...)
}

// Both resources read the section and wrote all of it back, so one undid what the other one had written.
func TestAccArchiveLimitsInTwoResources(t *testing.T) {
	parallelExclusive(t, "archive_limit_configuration")
	config := func(server int, deploymentPackage int) string {
		return archiveLimitConfig("server", fmt.Sprintf("octopus_server_gigabytes = %d", server)) +
			archiveLimitConfig("package", fmt.Sprintf("deployment_package_gigabytes = %d", deploymentPackage))
	}
	testArchiveLimits(t,
		resource.TestStep{Config: config(100, 500), Check: checkArchiveLimits("100", "500")},
		resource.TestStep{Config: config(101, 501), Check: checkArchiveLimits("101", "501")},
		resource.TestStep{Config: config(102, 502), Check: checkArchiveLimits("102", "502")},
	)
}

func TestAccArchiveLimitLeftOutKeepsTheValueInOctopus(t *testing.T) {
	parallelExclusive(t, "archive_limit_configuration")
	config := func(server int) string {
		return archiveLimitConfig("test", fmt.Sprintf("octopus_server_gigabytes = %d", server))
	}
	testArchiveLimits(t,
		resource.TestStep{Config: config(100), Check: checkArchiveLimits("100", "1048576")},
		resource.TestStep{
			Config: config(101),
			ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{betweenPlanAndApply(func() error {
				return setArchiveLimits(100, 777)
			})}},
			Check: checkArchiveLimits("101", "777"),
		},
		resource.TestStep{
			Config: config(101),
			ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
				plancheck.ExpectResourceAction("octopusdeploy_archive_limit_configuration.test", plancheck.ResourceActionNoop),
			}},
			Check: resource.TestCheckResourceAttr("octopusdeploy_archive_limit_configuration.test", "deployment_package_gigabytes", "777"),
		},
	)
}

// The values that are left out of a nested object or of the elements of a list follow the same rule as the others.
func TestConfigurationSectionWritesOnlyWhatIsConfigured(t *testing.T) {
	text, number := tftypes.String, tftypes.Number
	inner := tftypes.Object{AttributeTypes: map[string]tftypes.Type{"a": text, "b": number}}
	list := tftypes.List{ElementType: inner}
	outer := tftypes.Object{AttributeTypes: map[string]tftypes.Type{"object": inner, "list": list, "left_out": inner, "new": text}}

	object := func(a any, b any) tftypes.Value {
		return tftypes.NewValue(inner, map[string]tftypes.Value{"a": tftypes.NewValue(text, a), "b": tftypes.NewValue(number, b)})
	}
	value := func(nested tftypes.Value, leftOut tftypes.Value, unplanned any) tftypes.Value {
		return tftypes.NewValue(outer, map[string]tftypes.Value{
			"object": nested, "list": tftypes.NewValue(list, []tftypes.Value{nested, nested}), "left_out": leftOut, "new": tftypes.NewValue(text, unplanned),
		})
	}
	unknown, one, two := tftypes.UnknownValue, big.NewFloat(1), big.NewFloat(2)

	config := value(object("x", nil), tftypes.NewValue(inner, nil), nil)
	plan := value(object("x", one), object("y", one), unknown)

	managed, err := configurationManagedValues(config, plan)
	require.NoError(t, err)
	require.True(t, managed.Equal(value(object("x", unknown), tftypes.NewValue(inner, unknown), unknown)), managed.String())

	state, err := configurationPlannedValues(config, plan, value(object("x", two), object("z", two), "answered"))
	require.NoError(t, err)
	require.True(t, state.Equal(value(object("x", one), object("y", one), "answered")), state.String())
}
