package octopusdeploy_framework

import (
	"fmt"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/projects"
	internaltest "github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal/test"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/stretchr/testify/require"
)

func TestDropUnconfiguredLegacyBlocks(t *testing.T) {
	t.Parallel()
	defaults := func(clonedFrom types.String) *projectResourceModel {
		return &projectResourceModel{
			ClonedFromProjectID:     clonedFrom,
			ConnectivityPolicy:      flattenConnectivityPolicy(&core.ConnectivityPolicy{SkipMachineBehavior: "None"}),
			ReleaseCreationStrategy: flattenReleaseCreationStrategy(&projects.ReleaseCreationStrategy{}),
			VersioningStrategy:      flattenVersioningStrategy(&projects.VersioningStrategy{Template: defaultVersioningTemplate}),
		}
	}

	legacy := defaults(types.StringValue(""))
	dropUnconfiguredLegacyBlocks(legacy)
	require.True(t, legacy.ConnectivityPolicy.IsNull())
	require.True(t, legacy.ReleaseCreationStrategy.IsNull())
	require.True(t, legacy.VersioningStrategy.IsNull())

	// The configuration of this version may hold the defaults, so its state keeps them.
	for _, clonedFrom := range []types.String{types.StringNull(), types.StringValue("Projects-1")} {
		current := defaults(clonedFrom)
		dropUnconfiguredLegacyBlocks(current)
		require.Equal(t, defaults(clonedFrom), current)
	}

	for name, policy := range map[string]core.ConnectivityPolicy{
		"no targets":   {SkipMachineBehavior: "None", AllowDeploymentsToNoTargets: true},
		"unhealthy":    {SkipMachineBehavior: "None", ExcludeUnhealthyTargets: true},
		"skip":         {SkipMachineBehavior: "SkipUnavailableMachines"},
		"target roles": {SkipMachineBehavior: "None", TargetRoles: []string{"web"}},
	} {
		configured := defaults(types.StringValue(""))
		configured.ConnectivityPolicy = flattenConnectivityPolicy(&policy)
		dropUnconfiguredLegacyBlocks(configured)
		require.False(t, configured.ConnectivityPolicy.IsNull(), name)
	}
	configured := defaults(types.StringValue(""))
	configured.ReleaseCreationStrategy = flattenReleaseCreationStrategy(&projects.ReleaseCreationStrategy{ChannelID: "Channels-1"})
	configured.VersioningStrategy = flattenVersioningStrategy(&projects.VersioningStrategy{Template: "1.0.i"})
	dropUnconfiguredLegacyBlocks(configured)
	require.False(t, configured.ReleaseCreationStrategy.IsNull())
	require.False(t, configured.VersioningStrategy.IsNull())
}

// The state of 0.22.0 does not tell which blocks are configured. One that holds a setting has to stay.
func TestProjectResource_UpgradeFromSDK_KeepsAConfiguredBlock(t *testing.T) {
	t.Parallel()
	internaltest.RequireRegistry(t)
	config := fmt.Sprintf(`
resource "octopusdeploy_project" "test" {
  name             = %q
  lifecycle_id     = "Lifecycles-1"
  project_group_id = "ProjectGroups-1"
  connectivity_policy {
    allow_deployments_to_no_targets = true
    skip_machine_behavior           = "SkipUnavailableMachines"
  }
}
`, acctest.RandStringFromCharSet(20, acctest.CharSetAlpha))
	resource.Test(t, resource.TestCase{
		CheckDestroy: testAccProjectCheckDestroy,
		Steps: []resource.TestStep{
			{
				ExternalProviders: map[string]resource.ExternalProvider{
					"octopusdeploy": {VersionConstraint: "0.22.0", Source: "OctopusDeployLabs/octopusdeploy"},
				},
				Config: config,
			},
			{
				ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
				Config:                   config,
				ConfigPlanChecks:         resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()}},
			},
		},
	})
}
