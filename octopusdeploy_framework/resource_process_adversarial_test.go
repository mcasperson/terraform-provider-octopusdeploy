package octopusdeploy_framework

import (
	"context"
	"fmt"
	"regexp"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/deployments"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/runbookprocess"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	testresource "github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/stretchr/testify/assert"
)

func TestDeconstructProcessIdentifierRejectsMalformed(t *testing.T) {
	valid := map[string][2]string{
		"deploymentprocess-Projects-1":  {"deployment", "Projects-1"},
		"deploymentprocess-Projects-42": {"deployment", "Projects-42"},
		"RunbookProcess-Runbooks-7":     {"runbook", "Runbooks-7"},
	}
	for id, want := range valid {
		kind, owner := deconstructProcessIdentifier(id)
		assert.Equal(t, want[0], kind, id)
		assert.Equal(t, want[1], owner, id)
	}
	invalid := []string{
		"", "Projects-1", "deploymentprocess-", "deploymentprocess-Projects-",
		"deploymentprocess-Projects-abc", "deploymentprocess-Projects-1 ",
		" deploymentprocess-Projects-1", "DeploymentProcess-Projects-1",
		"deploymentprocess-Runbooks-1", "deploymentprocess-foo-1",
		"RunbookProcess-", "RunbookProcess-Runbooks-", "RunbookProcess-Runbooks-abc",
		"runbookprocess-Runbooks-1", "RunbookProcess-Projects-1",
	}
	for _, id := range invalid {
		kind, owner := deconstructProcessIdentifier(id)
		assert.Equal(t, "unknown", kind, "expected rejection of %q", id)
		assert.Equal(t, "", owner, "expected empty owner for %q", id)
	}
}

func TestProcessImportStateRejectsMalformedIDs(t *testing.T) {
	// Shape refusal happens before any client call, so a nil client is safe.
	r := &processResource{Config: &Config{SpaceID: "Spaces-1"}}
	for _, id := range []string{"", "Projects-1", "deploymentprocess-", "deploymentprocess-Projects-abc", "deploymentprocess-Runbooks-1", "RunbookProcess-Runbooks-abc", "DeploymentProcess-Projects-1"} {
		resp := &resource.ImportStateResponse{}
		r.ImportState(context.Background(), resource.ImportStateRequest{ID: id}, resp)
		assert.True(t, resp.Diagnostics.HasError(), "expected refusal for %q", id)
	}
}

func TestProcessPopulateStateSetsSpaceAndRunbook(t *testing.T) {
	deployment := deployments.NewDeploymentProcess("Projects-1")
	deployment.SpaceID = "Spaces-1"
	deployment.SetID("deploymentprocess-Projects-1")
	var deploymentState schemas.ProcessResourceModel
	deploymentProcessWrapper{deployment}.PopulateState(&deploymentState)
	assert.Equal(t, "deploymentprocess-Projects-1", deploymentState.ID.ValueString())
	assert.Equal(t, "Spaces-1", deploymentState.SpaceID.ValueString())
	assert.Equal(t, "Projects-1", deploymentState.ProjectID.ValueString())
	assert.True(t, deploymentState.RunbookID.IsNull(), "deployment process must have null runbook_id")

	runbook := runbookprocess.NewRunbookProcess()
	runbook.ProjectID = "Projects-1"
	runbook.RunbookID = "Runbooks-2"
	runbook.SpaceID = "Spaces-1"
	runbook.SetID("RunbookProcess-Runbooks-2")
	var runbookState schemas.ProcessResourceModel
	runbookProcessWrapper{runbook}.PopulateState(&runbookState)
	assert.Equal(t, "RunbookProcess-Runbooks-2", runbookState.ID.ValueString())
	assert.Equal(t, "Runbooks-2", runbookState.RunbookID.ValueString())
	assert.Equal(t, "Projects-1", runbookState.ProjectID.ValueString())
}

func TestAccProcessPlanRefusals(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name      string
		projectID string
		runbookID string
		pattern   string
	}{
		{"wrong kind project id", `"Runbooks-1"`, "", `must be a Projects-N id`},
		{"lower-case project id", `"projects-1"`, "", `must be a Projects-N id`},
		{"padded project id", `" Projects-1"`, "", `must be a Projects-N id`},
		{"empty project id", `""`, "", `must be a Projects-N id`},
		{"wrong kind runbook id", `"Projects-1"`, `"Projects-1"`, `must be a Runbooks-N id`},
		{"lower-case runbook id", `"Projects-1"`, `"runbooks-1"`, `must be a Runbooks-N id`},
		{"padded runbook id", `"Projects-1"`, `" Runbooks-1"`, `must be a Runbooks-N id`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			runbookLine := ""
			if c.runbookID != "" {
				runbookLine = fmt.Sprintf("\n  runbook_id = %s", c.runbookID)
			}
			config := fmt.Sprintf(`
resource "octopusdeploy_process" "test" {
  project_id = %s%s
}
`, c.projectID, runbookLine)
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
