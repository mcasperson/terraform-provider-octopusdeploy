package octopusdeploy_framework

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestAccOctopusDeployProjectDeploymentTargetTriggerRefusesAtPlan(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name   string
		config string
		err    string
	}{
		{"no event", `name = "adv-probe"
		project_id = "Projects-1"`, `at least one event group or event category`},
		{"empty event lists", `name = "adv-probe"
		project_id     = "Projects-1"
		event_groups     = []
		event_categories = []`, `at least one event group or event category`},
		{"long name", fmt.Sprintf("name = %q\n\tproject_id = \"Projects-1\"", strings.Repeat("x", 201)), `longer than 200 characters`},
		{"wrong-kind space_id", `name = "adv-probe"
		space_id    = "Projects-1"
		project_id  = "Projects-1"
		event_groups = ["Machine"]`, `space_id is not an ID`},
		{"wrong-kind project_id", `name = "adv-probe"
		project_id  = "Environments-1"
		event_groups = ["Machine"]`, `project_id is not an ID`},
		{"malformed environment_id", `name = "adv-probe"
		project_id     = "Projects-1"
		event_groups     = ["Machine"]
		environment_ids  = ["Environments-abc"]`, `environment_id is not an ID`},
		{"padded environment_id", `name = "adv-probe"
		project_id     = "Projects-1"
		event_groups     = ["Machine"]
		environment_ids  = [" Environments-21 "]`, `environment_id is not an ID`},
		{"blank environment_id", `name = "adv-probe"
		project_id     = "Projects-1"
		event_groups     = ["Machine"]
		environment_ids  = [""]`, `to not be an empty string`},
	}

	steps := make([]resource.TestStep, 0, len(cases))
	for _, tc := range cases {
		steps = append(steps, resource.TestStep{
			PlanOnly:    true,
			ExpectError: regexp.MustCompile(tc.err),
			Config: fmt.Sprintf(`
resource "octopusdeploy_project_deployment_target_trigger" "adv" {
	%s
}`, tc.config),
		})
	}
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps:                    steps,
	})
}

// The events can come from a resource that does not exist yet, so the plan does not know them.
func TestAccOctopusDeployProjectDeploymentTargetTriggerAcceptsUnknownEvents(t *testing.T) {
	t.Parallel()
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{{
			PlanOnly:           true,
			ExpectNonEmptyPlan: true,
			Config: `
resource "terraform_data" "events" {
	input = ["Machine"]
}

resource "octopusdeploy_project_deployment_target_trigger" "adv" {
	name         = "adv-probe"
	project_id   = "Projects-1"
	event_groups = terraform_data.events.output
}`,
		}},
	})
}
