package octopusdeploy_framework

import (
	"context"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/packages"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/projects"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/require"
)

func TestResolveVersioningStrategySpaceID(t *testing.T) {
	project := &projects.Project{SpaceID: "Spaces-9"}

	omitted := schemas.ProjectVersioningStrategyModel{SpaceID: types.StringNull()}
	resolveVersioningStrategySpaceID(&omitted, project)
	require.Equal(t, types.StringValue("Spaces-9"), omitted.SpaceID)

	unknown := schemas.ProjectVersioningStrategyModel{SpaceID: types.StringUnknown()}
	resolveVersioningStrategySpaceID(&unknown, project)
	require.Equal(t, types.StringValue("Spaces-9"), unknown.SpaceID)

	configured := schemas.ProjectVersioningStrategyModel{SpaceID: types.StringValue("spaces-9")}
	resolveVersioningStrategySpaceID(&configured, project)
	require.Equal(t, types.StringValue("spaces-9"), configured.SpaceID)
}

func TestMapProjectVersioningStrategyToStateClearsClearedStrategy(t *testing.T) {
	state := schemas.ProjectVersioningStrategyModel{
		Template:     types.StringValue("1.2.3"),
		DonorPackage: types.ObjectNull(schemas.ProjectVersioningStrategyDonorPackageAttributeTypes()),
	}
	mapProjectVersioningStrategyToState(&projects.VersioningStrategy{}, &state)
	require.True(t, state.Template.IsNull())
	require.True(t, state.DonorPackage.IsNull())
	require.True(t, state.DonorPackageStepID.IsNull())
}

func TestMapProjectVersioningStrategyToStateIgnoresUnmodelledDonorPackage(t *testing.T) {
	state := schemas.ProjectVersioningStrategyModel{
		DonorPackage: types.ObjectNull(schemas.ProjectVersioningStrategyDonorPackageAttributeTypes()),
	}
	step := "ProcessSteps-1"
	mapProjectVersioningStrategyToState(&projects.VersioningStrategy{
		DonorPackageStepID: &step,
		DonorPackage:       &packages.DeploymentActionPackage{DeploymentAction: "Hello World"},
	}, &state)
	require.Equal(t, types.StringValue("ProcessSteps-1"), state.DonorPackageStepID)
	require.True(t, state.DonorPackage.IsNull())
	require.True(t, state.Template.IsNull())
}

func TestMapStateToProjectVersioningStrategyEmptyTemplate(t *testing.T) {
	vs, diags := mapStateToProjectVersioningStrategy(context.Background(), &schemas.ProjectVersioningStrategyModel{
		Template: types.StringValue(""),
	})
	require.False(t, diags.HasError())
	require.Equal(t, "", vs.Template)
	require.Nil(t, vs.DonorPackageStepID)
	require.Nil(t, vs.DonorPackage)
}
