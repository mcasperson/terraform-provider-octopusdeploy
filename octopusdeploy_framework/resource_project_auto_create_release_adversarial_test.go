package octopusdeploy_framework

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/packages"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/projects"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/stretchr/testify/require"
)

// PlanOnly refusals use dummy IDs: ModifyPlan and the schema validators run
// before any API call, so they pass on the unlicensed instance where project
// creation is refused.
func TestAccProjectAutoCreateReleasePlanRefusals(t *testing.T) {
	t.Parallel()
	body := func(extra string) string {
		return fmt.Sprintf(`
resource "octopusdeploy_project_auto_create_release" "test" {
  deployment_process_id = "deploymentprocess-Projects-1"
  channel_id            = "Channels-1"
  release_creation_package {
    deployment_action = "Deploy"
    package_reference = "MyApp"
  }
  %s
}
`, extra)
	}
	cases := []struct {
		name, config, message string
	}{
		{"padded deployment_process_id", strings.Replace(body(""), `"deploymentprocess-Projects-1"`, `" deploymentprocess-Projects-1"`, 1), "must not be blank or padded"},
		{"wrong-kind deployment_process_id", strings.Replace(body(""), `"deploymentprocess-Projects-1"`, `"Projects-1"`, 1), "must be a deploymentprocess-projects ID"},
		{"padded channel_id", strings.Replace(body(""), `"Channels-1"`, `"Channels-1 "`, 1), "must not be blank or padded"},
		{"wrong-kind channel_id", strings.Replace(body(""), `"Channels-1"`, `"Environments-1"`, 1), "must be a channels ID"},
		{"blank space_id", body(`space_id = ""`), "must not be blank or padded"},
		{"wrong-kind space_id", body(`space_id = "Projects-1"`), "must be a Spaces ID"},
		{"padded step id", body(`release_creation_package_step_id = "Actions-1 "`), "must not be blank or padded"},
		{"blank deployment_action", strings.Replace(body(""), `"Deploy"`, `""`, 1), "must not be blank"},
		{"padded deployment_action", strings.Replace(body(""), `"Deploy"`, `" Deploy "`, 1), "must not be padded"},
		{"padded package_reference", strings.Replace(body(""), `"MyApp"`, `" MyApp"`, 1), "must not be padded"},
		{"two package blocks", body("release_creation_package {\n    deployment_action = \"Deploy\"\n    package_reference = \"Other\"\n  }"), "at most 1"},
	}
	steps := make([]resource.TestStep, 0, len(cases))
	for _, c := range cases {
		steps = append(steps, resource.TestStep{
			Config:      c.config,
			PlanOnly:    true,
			ExpectError: regexp.MustCompile(regexp.QuoteMeta(c.message)),
		})
	}
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		PreCheck:                 func() { TestAccPreCheck(t) },
		Steps:                    steps,
	})
}

// The ID of a deployment process is not a number after its kind, as other IDs are: every
// configuration with the ID of a real process was refused.
func TestAccProjectAutoCreateReleaseAcceptsADeploymentProcessID(t *testing.T) {
	t.Parallel()
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		PreCheck:                 func() { TestAccPreCheck(t) },
		Steps: []resource.TestStep{{
			PlanOnly:           true,
			ExpectNonEmptyPlan: true,
			Config: `
resource "octopusdeploy_project_auto_create_release" "test" {
  deployment_process_id = "deploymentprocess-Projects-6"
  channel_id            = "Channels-1"
  release_creation_package {
    deployment_action = "one"
    package_reference = "one"
  }
}
`,
		}},
	})
}

func TestProjectAutoCreateReleasePrimaryPackageIsConfigured(t *testing.T) {
	// The primary package of a step has an empty name, so Octopus answers an
	// empty PackageReference. Read must not drop the resource for that.
	project := &projects.Project{
		AutoCreateRelease: true,
		ReleaseCreationStrategy: &projects.ReleaseCreationStrategy{
			ChannelID: "Channels-1",
			ReleaseCreationPackage: &packages.DeploymentActionPackage{
				DeploymentAction: "Deploy",
				PackageReference: "",
			},
		},
	}
	require.True(t, (&projectAutoCreateReleaseResource{}).isAutoCreateReleaseConfigured(project))

	project.ReleaseCreationStrategy.ReleaseCreationPackage.DeploymentAction = ""
	require.False(t, (&projectAutoCreateReleaseResource{}).isAutoCreateReleaseConfigured(project))
}

func TestProjectAutoCreateReleaseExpandFlattenPrimaryPackage(t *testing.T) {
	ctx := context.Background()
	data := &schemas.ProjectAutoCreateReleaseResourceModel{
		ChannelID: types.StringValue("Channels-1"),
		ReleaseCreationPackage: []schemas.ProjectAutoCreateReleaseCreationPackage{
			{DeploymentAction: types.StringValue("Deploy"), PackageReference: types.StringValue("")},
		},
	}
	strategy := expand(ctx, data)
	require.NotNil(t, strategy.ReleaseCreationPackage)
	require.Equal(t, "", strategy.ReleaseCreationPackage.PackageReference)

	flatten(ctx, strategy, data)
	require.Equal(t, "Channels-1", data.ChannelID.ValueString())
	require.Len(t, data.ReleaseCreationPackage, 1)
	require.Equal(t, "Deploy", data.ReleaseCreationPackage[0].DeploymentAction.ValueString())
	require.Equal(t, "", data.ReleaseCreationPackage[0].PackageReference.ValueString())
}
