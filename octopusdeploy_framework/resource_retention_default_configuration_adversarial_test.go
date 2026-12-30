package octopusdeploy_framework

import (
	"context"
	"fmt"
	"regexp"
	"testing"

	fwresource "github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/stretchr/testify/require"
)

// Importing with any ID but the fixed one would silently adopt the instance's
// configuration, because the read ignores the ID it is given.
func TestRetentionDefaultConfigurationImportStateRefusesWrongID(t *testing.T) {
	r := &retentionDefaultConfigurationResource{}
	for _, id := range []string{"bogus", "retention-defaults", "", "Spaces-1", "Retention-Default"} {
		resp := &fwresource.ImportStateResponse{}
		r.ImportState(context.Background(), fwresource.ImportStateRequest{ID: id}, resp)
		require.True(t, resp.Diagnostics.HasError(), "import with ID %q should be refused", id)
		require.Equal(t, "unexpected ID for retention default configuration", resp.Diagnostics.Errors()[0].Summary())
	}
}

// Octopus stores the count as a C# int, so a count above math.MaxInt32 is
// refused with a JSON conversion error at apply. The plan must refuse it first.
func TestAccRetentionDefaultConfigurationRefusesCountAboveInt32(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config:      testAccRetentionDefaultConfigurationConfig(2147483648),
				ExpectError: regexp.MustCompile(`(?i)retention_days\s+value\s+must\s+be\s+between\s+0\s+and\s+2147483647`),
			},
		},
	})
}

// Two resources for the one singleton undid each other in every apply,
// without an error, because Octopus replaces the whole configuration and
// holds no version of it to refuse a stale one.
func TestAccRetentionDefaultConfigurationConflictingResourcesRefused(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: retentionDefaultConfigurationAdversarialConfig("a", "730") +
					retentionDefaultConfigurationAdversarialConfig("b", ""),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`another resource gives retention_days a different value`),
			},
		},
	})
}

func retentionDefaultConfigurationAdversarialConfig(name, retentionDays string) string {
	if retentionDays == "" {
		return fmt.Sprintf(`
resource "octopusdeploy_retention_default_configuration" %q {}
`, name)
	}

	return fmt.Sprintf(`
resource "octopusdeploy_retention_default_configuration" %q {
  retention_days = %s
}
`, name, retentionDays)
}
