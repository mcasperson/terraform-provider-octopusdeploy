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

func TestValidateProcessStepExecutionPropertiesRefusesReserved(t *testing.T) {
	cases := []struct {
		name string
		keys map[string]attr.Value
		want bool
	}{
		{"exact reserved", map[string]attr.Value{"Octopus.Action.Package.PackageId": types.StringValue("Packages-1")}, true},
		{"differently cased reserved", map[string]attr.Value{"octopus.action.package.feedid": types.StringValue("Feeds-1")}, true},
		{"ordinary property", map[string]attr.Value{"Octopus.Action.RunOnServer": types.StringValue("True")}, false},
		{"empty", map[string]attr.Value{}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			diags := validateProcessStepExecutionProperties(types.MapValueMust(types.StringType, c.keys))
			assert.Equal(t, c.want, diags.HasError())
		})
	}
}

func TestProcessStepImportStateRejectsEmptyPartsAndSetsSpace(t *testing.T) {
	r := &processStepResource{Config: &Config{SpaceID: "Spaces-1"}}
	for _, id := range []string{":", "deploymentprocess-Projects-1:", ":00000000-0000-0000-0000-000000000001", "only-one-part"} {
		resp := &resource.ImportStateResponse{}
		r.ImportState(context.Background(), resource.ImportStateRequest{ID: id}, resp)
		assert.True(t, resp.Diagnostics.HasError(), "expected refusal for %q", id)
	}

}

func TestMapProcessStepFromStateNilContainerDoesNotPanic(t *testing.T) {
	state := schemas.ProcessStepResourceModel{
		Name:                 types.StringValue("Step"),
		StartTrigger:         types.StringValue("StartAfterPrevious"),
		PackageRequirement:   types.StringValue("LetOctopusDecide"),
		Condition:            types.StringValue("Success"),
		Properties:           types.MapValueMust(types.StringType, map[string]attr.Value{}),
		Type:                 types.StringValue("Octopus.Script"),
		IsRequired:           types.BoolValue(false),
		IsDisabled:           types.BoolValue(false),
		Notes:                types.StringValue(""),
		WorkerPoolID:         types.StringValue(""),
		WorkerPoolVariable:   types.StringValue(""),
		TenantTags:           types.SetValueMust(types.StringType, []attr.Value{}),
		Environments:         types.SetValueMust(types.StringType, []attr.Value{}),
		ExcludedEnvironments: types.SetValueMust(types.StringType, []attr.Value{}),
		Channels:             types.SetValueMust(types.StringType, []attr.Value{}),
		GitDependencies:      types.MapValueMust(schemas.ProcessStepGitDependencyObjectType(), map[string]attr.Value{}),
		Packages:             types.MapValueMust(schemas.ProcessStepPackageReferenceObjectType(), map[string]attr.Value{}),
		ExecutionProperties:  types.MapValueMust(types.StringType, map[string]attr.Value{}),
	}
	step := deployments.NewDeploymentStep("Step")
	diags := mapProcessStepFromState(context.Background(), &state, step)
	assert.False(t, diags.HasError())
	assert.NotNil(t, step.Actions[0].Container)
	assert.Equal(t, "", step.Actions[0].Container.FeedID)
}

func TestAccProcessStepPlanRefusals(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name      string
		processID string
		pattern   string
	}{
		{"wrong kind process id", `"Processes-1"`, `deploymentprocess-Projects-N`},
		{"non-numeric owner id", `"deploymentprocess-Projects-abc"`, `deploymentprocess-Projects-N`},
		{"lower-case runbook prefix", `"runbookprocess-Runbooks-1"`, `RunbookProcess-Runbooks-N`},
		{"padded process id", `" deploymentprocess-Projects-1"`, `deploymentprocess-Projects-N`},
		{"empty process id", `""`, `deploymentprocess-Projects-N`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			config := fmt.Sprintf(`
resource "octopusdeploy_process_step" "test" {
  process_id = %s
  name = "test"
  type = "Octopus.Script"
}
`, c.processID)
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
