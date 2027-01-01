package octopusdeploy_framework

import (
	"fmt"
	"strings"
	"testing"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

// Each of these configurations was accepted by the provider and stored by Octopus with different values than the
// ones written, refused by Octopus with a message about the wrong problem, or stored under the reserved name "all".
// All of them were measured against a running 0.0.0-local instance before the provider grew the plan-time refusals:
//
//   - a lifecycle named "all" (or " all ", which derives the reserved slug "all") is stored: Octopus's own rule
//     refusing the name is not on the API path;
//   - a lifecycle name of more than 200 characters is refused with a 500 SQL truncation error and stored nowhere;
//   - a phase named with white space alone is stored with an empty name, and the plan never shows it;
//   - a phase named "all" (or " all ", which Octopus trims to "all" after checking the raw name) is stored under
//     the reserved name; Octopus refuses the raw form with 'One or more phases have a blank name.';
//   - a phase name of more than 200 characters is refused with that same 'blank name' message;
//   - a negative minimum_environments_before_promotion is stored (-1 measured), and one above 2147483647
//     overflows the 32-bit integer the provider sends;
//   - a quantity_to_keep above 2147483647 overflows to a negative number Octopus refuses with 'Please provide a
//     quantity greater than 0.';
//   - a description of more than 10240 characters is refused by Octopus with a clear message, now caught at plan.
func TestAccLifecycleRefusesUnstorableNamesAndRanges(t *testing.T) {
	t.Parallel()
	refusal := func(body string, expected string) resource.TestStep {
		return resource.TestStep{
			Config: fmt.Sprintf(`
resource "octopusdeploy_lifecycle" "test" {
  %s
}
`, body),
			PlanOnly:    true,
			ExpectError: refusalPattern(expected),
		}
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			// The reserved name, raw and padded: the padded form derives the reserved slug.
			refusal("name = \"all\"", `derives the reserved slug`),
			refusal("name = \"ALL\"", `derives the reserved slug`),
			refusal("name = \" all \"", `derives the reserved slug`),
			// A blank name is refused by Octopus with 'The Name field is required.'
			refusal("name = \"\"", `The Name field is required`),
			refusal("name = \"   \"", `The Name field is required`),
			// More than 200 characters: Octopus answers a 500 SQL truncation error and stores nothing.
			refusal(fmt.Sprintf("name = \"%s\"", strings.Repeat("a", 201)), `SQL truncation error`),
			// Phase names.
			refusal("name = \"test\"\nphase {\n  name = \"   \"\n}", `stored with an empty name`),
			refusal("name = \"test\"\nphase {\n  name = \"all\"\n}", `reserved name`),
			refusal("name = \"test\"\nphase {\n  name = \" all \"\n}", `reserved name`),
			refusal(fmt.Sprintf("name = \"test\"\nphase {\n  name = \"%s\"\n}", strings.Repeat("p", 201)), `blank name`),
			// A promotion minimum must not be negative (Octopus stores it) nor overflow the 32-bit integer sent.
			refusal("name = \"test\"\nphase {\n  name = \"P\"\n  minimum_environments_before_promotion = -1\n}", `must be at least 0`),
			refusal("name = \"test\"\nphase {\n  name = \"P\"\n  minimum_environments_before_promotion = 2147483648\n}", `must be at most 2147483647`),
			// The retention quantity overflows the 32-bit integer the provider sends.
			refusal("name = \"test\"\nrelease_retention_with_strategy {\n  strategy = \"Count\"\n  quantity_to_keep = 2147483648\n  unit = \"Days\"\n}", `must be at most 2147483647`),
			refusal("name = \"test\"\nrelease_retention_with_strategy {\n  strategy = \"Count\"\n  quantity_to_keep = 2147483648\n  unit = \"Days\"\n}\ntentacle_retention_with_strategy {\n  strategy = \"Forever\"\n}", `must be at most 2147483647`),
			// The description limit Octopus enforces, caught at plan.
			refusal(fmt.Sprintf("name = \"test\"\ndescription = \"%s\"", strings.Repeat("d", 10241)), `Octopus refuses a description longer than 10240`),
		},
	})
}

// The deprecated retention blocks carry the same 32-bit quantity limit.
func TestAccLifecycleDeprecatedRefusesOverflowingQuantity(t *testing.T) {
	t.Setenv(internal.DeprecationReversalsEnvVar, internal.DeprecationKeyLifecycleRetentionPolicy)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: `
resource "octopusdeploy_lifecycle" "test" {
  name = "test"

  release_retention_policy {
    quantity_to_keep = 2147483648
    unit             = "Days"
  }
}
`,
				PlanOnly:    true,
				ExpectError: refusalPattern(`must be at most 2147483647`),
			},
		},
	})
}
