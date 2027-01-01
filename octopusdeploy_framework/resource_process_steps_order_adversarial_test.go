package octopusdeploy_framework

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestAccProcessStepsOrderPlanRefusals(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name      string
		processID string
		steps     string
		pattern   string
	}{
		{"wrong kind process id", `"Processes-1"`, `["step-1"]`, `deploymentprocess-Projects-N`},
		{"lower-case runbook prefix", `"runbookprocess-Runbooks-1"`, `["step-1"]`, `RunbookProcess-Runbooks-N`},
		{"empty process id", `""`, `["step-1"]`, `deploymentprocess-Projects-N`},
		{"blank step id", `"deploymentprocess-Projects-1"`, `[""]`, `non-blank step id`},
		{"padded step id", `"deploymentprocess-Projects-1"`, `[" 00000000-0000-0000-0000-000000000001"]`, `non-blank step id`},
		{"duplicate step id", `"deploymentprocess-Projects-1"`, `["step-1", "step-1"]`, `Duplicate List Value`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			config := fmt.Sprintf(`
resource "octopusdeploy_process_steps_order" "test" {
  process_id = %s
  steps = %s
}
`, c.processID, c.steps)
			resource.Test(t, resource.TestCase{
				PreCheck:                 func() { TestAccPreCheck(t) },
				ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
				Steps: []resource.TestStep{
					{Config: config, PlanOnly: true, ExpectError: regexp.MustCompile(c.pattern)},
				},
			})
		})
	}
}
