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

func TestFindNewActionByNameSkipsPreExisting(t *testing.T) {
	preExisting := deployments.NewDeploymentAction("Dup", "Octopus.Script")
	preExisting.SetID("child-1")
	created := deployments.NewDeploymentAction("Dup", "Octopus.Script")
	created.SetID("child-2")
	step := deployments.NewDeploymentStep("Parent")
	step.Actions = []*deployments.DeploymentAction{preExisting, nil, created}

	found, ok := findNewActionByName(step, "Dup", map[string]bool{"child-1": true})
	assert.True(t, ok)
	assert.Equal(t, "child-2", found.GetID())

	_, ok = findNewActionByName(step, "Missing", map[string]bool{"child-1": true})
	assert.False(t, ok)
}

func TestProcessChildStepImportStateRejectsEmptyPartsAndSetsSpace(t *testing.T) {
	r := &processChildStepResource{Config: &Config{SpaceID: "Spaces-1"}}
	for _, id := range []string{"::", "deploymentprocess-Projects-1::child-1", ":parent-1:child-1", "deploymentprocess-Projects-1:parent-1:", "only-one-part", "a:b:c:d"} {
		resp := &resource.ImportStateResponse{}
		r.ImportState(context.Background(), resource.ImportStateRequest{ID: id}, resp)
		assert.True(t, resp.Diagnostics.HasError(), "expected refusal for %q", id)
	}
}

func TestMapProcessChildStepFromStateNilContainerDoesNotPanic(t *testing.T) {
	state := schemas.ProcessChildStepResourceModel{
		Name:                 types.StringValue("Child"),
		Type:                 types.StringValue("Octopus.Script"),
		Condition:            types.StringValue("Success"),
		IsRequired:           types.BoolValue(false),
		IsDisabled:           types.BoolValue(false),
		TenantTags:           types.SetValueMust(types.StringType, []attr.Value{}),
		Environments:         types.SetValueMust(types.StringType, []attr.Value{}),
		ExcludedEnvironments: types.SetValueMust(types.StringType, []attr.Value{}),
		Channels:             types.SetValueMust(types.StringType, []attr.Value{}),
		GitDependencies:      types.MapValueMust(schemas.ProcessStepGitDependencyObjectType(), map[string]attr.Value{}),
		Packages:             types.MapValueMust(schemas.ProcessStepPackageReferenceObjectType(), map[string]attr.Value{}),
		ExecutionProperties:  types.MapValueMust(types.StringType, map[string]attr.Value{}),
	}
	action := deployments.NewDeploymentAction("Child", "Octopus.Script")
	diags := mapProcessChildStepActionFromState(context.Background(), &state, action)
	assert.False(t, diags.HasError())
	assert.NotNil(t, action.Container)
}

func TestAccProcessChildStepPlanRefusals(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name      string
		processID string
		parentID  string
		typ       string
		pattern   string
	}{
		{"wrong kind process id", `"Processes-1"`, `"parent-1"`, `"Octopus.Script"`, `deploymentprocess-Projects-N`},
		{"lower-case runbook prefix", `"runbookprocess-Runbooks-1"`, `"parent-1"`, `"Octopus.Script"`, `RunbookProcess-Runbooks-N`},
		{"empty process id", `""`, `"parent-1"`, `"Octopus.Script"`, `deploymentprocess-Projects-N`},
		{"blank parent id", `"deploymentprocess-Projects-1"`, `""`, `"Octopus.Script"`, `non-blank parent step id`},
		{"padded parent id", `"deploymentprocess-Projects-1"`, `" parent-1"`, `"Octopus.Script"`, `non-blank parent step id`},
		{"blank type", `"deploymentprocess-Projects-1"`, `"parent-1"`, `""`, `non-blank execution type`},
		{"padded type", `"deploymentprocess-Projects-1"`, `"parent-1"`, `" Octopus.Script"`, `non-blank execution type`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			config := fmt.Sprintf(`
resource "octopusdeploy_process_child_step" "test" {
  process_id = %s
  parent_id = %s
  name = "test"
  type = %s
}
`, c.processID, c.parentID, c.typ)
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
