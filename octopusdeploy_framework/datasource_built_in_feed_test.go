package octopusdeploy_framework

import (
	"fmt"
	"testing"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/stretchr/testify/require"
)

// A fresh space reports the settings Octopus gives every new space: repository
// sync off. The retention period depends on the license, so it is not asserted.
func TestAccDataSourceBuiltInFeedDefaults(t *testing.T) {
	t.Parallel()
	resourceID := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	dataSourceName := "data.octopusdeploy_built_in_feed." + resourceID
	space := NewTestSpace(t)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: providerSpaceConfig(space.ID) + fmt.Sprintf(`
data "octopusdeploy_built_in_feed" "%[1]s" {
  space_id = "%[2]s"
}
`, resourceID, space.ID),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(dataSourceName, "id", space.ID),
					resource.TestCheckResourceAttr(dataSourceName, "space_id", space.ID),
					resource.TestCheckResourceAttrSet(dataSourceName, "feed_id"),
					resource.TestCheckResourceAttrSet(dataSourceName, "name"),
					resource.TestCheckResourceAttr(dataSourceName, "is_built_in_repo_sync_enabled", "false"),
				),
			},
		},
	})
}

// The data source reports the settings the resource of the same test wrote.
func TestAccDataSourceBuiltInFeed(t *testing.T) {
	t.Parallel()
	resourceID := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	resourceName := "octopusdeploy_built_in_feed." + resourceID
	dataSourceName := "data.octopusdeploy_built_in_feed." + resourceID
	space := NewTestSpace(t)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccBuiltInFeedConfig(resourceID, space.ID, "21", "true", "true") + fmt.Sprintf(`
data "octopusdeploy_built_in_feed" "%[1]s" {
  space_id   = "%[2]s"
  depends_on = [octopusdeploy_built_in_feed.%[1]s]
}
`, resourceID, space.ID),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(dataSourceName, "id", space.ID),
					resource.TestCheckResourceAttrPair(dataSourceName, "feed_id", resourceName, "feed_id"),
					resource.TestCheckResourceAttrPair(dataSourceName, "name", resourceName, "name"),
					resource.TestCheckResourceAttr(dataSourceName, "delete_unreleased_packages_after_days", "21"),
					resource.TestCheckResourceAttr(dataSourceName, "delete_packages_associated_with_releases", "true"),
					resource.TestCheckResourceAttr(dataSourceName, "is_built_in_repo_sync_enabled", "true"),
				),
			},
		},
	})
}

func TestFlattenBuiltInFeedForDataSource(t *testing.T) {
	days := int64(5)
	feed := &builtInFeed{
		ID:                                "Feeds-3",
		Name:                              "Octopus Server (built-in)",
		SpaceID:                           "Spaces-4",
		FeedType:                          "BuiltIn",
		DeleteUnreleasedPackagesAfterDays: &days,
	}

	var model schemas.BuiltInFeedDataSourceModel
	flattenBuiltInFeedForDataSource(feed, &model)

	require.Equal(t, "Spaces-4", model.ID.ValueString())
	require.Equal(t, "Spaces-4", model.SpaceID.ValueString())
	require.Equal(t, "Feeds-3", model.FeedID.ValueString())
	require.Equal(t, "Octopus Server (built-in)", model.Name.ValueString())
	require.Equal(t, int64(5), model.DeleteUnreleasedPackagesAfterDays.ValueInt64())
	require.True(t, model.DeletePackagesAssociatedWithReleases.IsNull())
	require.False(t, model.IsBuiltInRepoSyncEnabled.ValueBool())
}
