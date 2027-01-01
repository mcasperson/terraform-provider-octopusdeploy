package octopusdeploy_framework

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/stretchr/testify/require"
)

func eventRetentionConfig(name string, body string) string {
	return fmt.Sprintf("resource \"octopusdeploy_event_retention_configuration\" %q {\n%s\n}\n", name, body)
}

func eventRetentionSection() schemas.ConfigurationSection {
	for _, section := range schemas.ConfigurationSections {
		if section.ResourceName == "event_retention_configuration" {
			return section
		}
	}
	panic("there is no event retention section")
}

func setEventRetentionDays(days int) error {
	section := eventRetentionSection()
	return writeConfigurationSection(octoClient, section, map[string]any{
		"Id": section.ID, "EventRetentionDays": days,
	})
}

// testEventRetention runs the steps, and puts the retention period back whatever happens.
func testEventRetention(t *testing.T, steps ...resource.TestStep) {
	TestAccPreCheck(t)
	before, err := readConfigurationSection(octoClient, eventRetentionSection())
	require.NoError(t, err)
	t.Cleanup(func() {
		require.NoError(t, writeConfigurationSection(octoClient, eventRetentionSection(), before))
	})
	require.NoError(t, setEventRetentionDays(90))

	resource.Test(t, resource.TestCase{ProtoV6ProviderFactories: ProtoV6ProviderFactories(), Steps: steps})
}

func checkEventRetention(days string) resource.TestCheckFunc {
	return testConfigurationSectionAPI(eventRetentionSection(), map[string]string{"EventRetentionDays": days})
}

// Octopus refuses a retention period outside 30 and 3650 days, and answers a JSON
// integer that does not fit an Int32 with a conversion error rather than a refusal
// it can act on. Both are now refused while planning.
func TestAccEventRetentionOutOfRangeIsRefusedWhilePlanning(t *testing.T) {
	parallelExclusive(t, "event_retention_configuration")
	var steps []resource.TestStep
	for _, value := range []string{"29", "0", "-5", "3651", "3000000000", "9223372036854775807"} {
		steps = append(steps, resource.TestStep{
			Config:      eventRetentionConfig("test", "event_retention_days = "+value),
			PlanOnly:    true,
			ExpectError: regexp.MustCompile(`must\s+be\s+between\s+30\s+and\s+3650`),
		})
	}
	steps = append(steps,
		resource.TestStep{
			Config: eventRetentionConfig("test", "event_retention_days = 3650"),
			Check:  checkEventRetention("3650"),
		},
		resource.TestStep{
			Config: eventRetentionConfig("test", "event_retention_days = 30"),
			Check:  checkEventRetention("30"),
		},
	)
	testEventRetention(t, steps...)
}

// Two resources for the one settings singleton would otherwise undo each other.
func TestAccEventRetentionConflictingResourcesAreRefusedWhilePlanning(t *testing.T) {
	parallelExclusive(t, "event_retention_configuration")
	conflict := eventRetentionConfig("a", "event_retention_days = 100") +
		eventRetentionConfig("b", "event_retention_days = 200")
	testEventRetention(t,
		resource.TestStep{
			Config:      conflict,
			PlanOnly:    true,
			ExpectError: regexp.MustCompile(`another resource gives event_retention_days a different value`),
		},
		resource.TestStep{
			Config: eventRetentionConfig("a", "event_retention_days = 100") +
				eventRetentionConfig("b", "event_retention_days = 100"),
			Check: checkEventRetention("100"),
		},
	)
}

// A value the configuration leaves out is not written, so a period set in Octopus
// after the plan survives an update of the resource.
func TestAccEventRetentionLeftOutKeepsTheValueInOctopus(t *testing.T) {
	parallelExclusive(t, "event_retention_configuration")
	testEventRetention(t,
		resource.TestStep{
			Config: eventRetentionConfig("test", "event_retention_days = 100"),
			Check:  checkEventRetention("100"),
		},
		resource.TestStep{
			Config: eventRetentionConfig("test", ""),
			ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
				plancheck.ExpectResourceAction("octopusdeploy_event_retention_configuration.test", plancheck.ResourceActionNoop),
				betweenPlanAndApply(func() error {
					return setEventRetentionDays(500)
				}),
			}},
			Check: checkEventRetention("500"),
		},
	)
}
