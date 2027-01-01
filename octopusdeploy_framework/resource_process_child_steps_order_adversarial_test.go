package octopusdeploy_framework

import (
	"context"
	"fmt"
	"regexp"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/deployments"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
	testresource "github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/stretchr/testify/assert"
)

func TestMapProcessChildStepsOrderPreservesUnlistedStepOrder(t *testing.T) {
	actions := make([]*deployments.DeploymentAction, 6)
	for i := range actions {
		actions[i] = deployments.NewDeploymentAction(fmt.Sprintf("Child %d", i), "Octopus.Script")
		actions[i].SetID(fmt.Sprintf("child-%d", i))
	}
	// Embedded action first, then unlisted children in a scrambled existing order.
	parent := deployments.NewDeploymentStep("Parent Step")
	parent.SetID("steps-1")
	parent.Actions = []*deployments.DeploymentAction{actions[0], actions[4], actions[2], actions[5], actions[1], actions[3]}

	state := schemas.ProcessChildStepsOrderResourceModel{
		Children: types.ListValueMust(types.StringType, []attr.Value{
			types.StringValue("child-5"),
		}),
	}
	diags := mapProcessChildStepsOrderFromState(&state, parent)
	assert.False(t, diags.HasError())

	var got []string
	for _, action := range parent.Actions {
		got = append(got, action.ID)
	}
	assert.Equal(t, []string{"child-0", "child-5", "child-4", "child-2", "child-1", "child-3"}, got)
}

func TestMissingConfiguredChildren(t *testing.T) {
	embedded := deployments.NewDeploymentAction("Parent", "Octopus.Script")
	embedded.SetID("child-0")
	child := deployments.NewDeploymentAction("Child", "Octopus.Script")
	child.SetID("child-1")
	parent := deployments.NewDeploymentStep("Parent")
	parent.Actions = []*deployments.DeploymentAction{embedded, child, nil}

	assert.Equal(t, []string{"child-2"}, missingConfiguredChildren(parent, []string{"child-1", "child-2"}))
	assert.Empty(t, missingConfiguredChildren(parent, []string{"child-1"}))
}

func TestProcessChildStepsOrderImportStateRejectsEmptyParts(t *testing.T) {
	r := &processChildStepsOrderResource{Config: &Config{SpaceID: "Spaces-1"}}
	for _, id := range []string{":", "deploymentprocess-Projects-1:", ":00000000-0000-0000-0000-000000000001", "only-one-part", "a:b:c"} {
		resp := &resource.ImportStateResponse{}
		r.ImportState(context.Background(), resource.ImportStateRequest{ID: id}, resp)
		assert.True(t, resp.Diagnostics.HasError(), "expected refusal for %q", id)
	}
}

func TestAccProcessChildStepsOrderPlanRefusals(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name      string
		processID string
		parentID  string
		children  string
		pattern   string
	}{
		{"wrong kind process id", `"Processes-1"`, `"parent-1"`, `["child-1"]`, `deploymentprocess-Projects-N`},
		{"lower-case runbook prefix", `"runbookprocess-Runbooks-1"`, `"parent-1"`, `["child-1"]`, `RunbookProcess-Runbooks-N`},
		{"empty process id", `""`, `"parent-1"`, `["child-1"]`, `deploymentprocess-Projects-N`},
		{"blank parent id", `"deploymentprocess-Projects-1"`, `""`, `["child-1"]`, `non-blank parent step id`},
		{"padded parent id", `"deploymentprocess-Projects-1"`, `" parent-1"`, `["child-1"]`, `non-blank parent step id`},
		{"blank child id", `"deploymentprocess-Projects-1"`, `"parent-1"`, `[""]`, `non-blank child step id`},
		{"padded child id", `"deploymentprocess-Projects-1"`, `"parent-1"`, `[" child-1"]`, `non-blank child step id`},
		{"duplicate child id", `"deploymentprocess-Projects-1"`, `"parent-1"`, `["child-1", "child-1"]`, `Duplicate List Value`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			config := fmt.Sprintf(`
resource "octopusdeploy_process_child_steps_order" "test" {
  process_id = %s
  parent_id = %s
  children = %s
}
`, c.processID, c.parentID, c.children)
			testresource.Test(t, testresource.TestCase{
				PreCheck:                 func() { TestAccPreCheck(t) },
				ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
				Steps: []testresource.TestStep{
					{Config: config, PlanOnly: true, ExpectError: regexp.MustCompile(c.pattern)},
				},
			})
		})
	}
}
