package octopusdeploy_framework

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/require"
)

// Every test gets its own space, so the settings written here are discarded with
// the space and never leak into the default space other tests use.
func TestAccBuiltInFeedSettings(t *testing.T) {
	t.Parallel()
	resourceID := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	resourceName := "octopusdeploy_built_in_feed." + resourceID
	space := NewTestSpace(t)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckBuiltInFeedRetained(space),
		Steps: []resource.TestStep{
			{
				Config: testAccBuiltInFeedConfig(resourceID, space.ID, "14", "true", "true"),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckBuiltInFeed(space, func(feed *builtInFeed) error {
						if feed.DeleteUnreleasedPackagesAfterDays == nil || *feed.DeleteUnreleasedPackagesAfterDays != 14 {
							return fmt.Errorf("the built-in feed should delete unreleased packages after 14 days, but holds %v", feed.DeleteUnreleasedPackagesAfterDays)
						}
						if feed.DeletePackagesAssociatedWithReleases == nil || !*feed.DeletePackagesAssociatedWithReleases {
							return fmt.Errorf("the built-in feed should delete packages associated with releases")
						}
						if !feed.IsBuiltInRepoSyncEnabled {
							return fmt.Errorf("the built-in feed should have repository sync enabled")
						}
						return nil
					}),
					resource.TestCheckResourceAttr(resourceName, "id", space.ID),
					resource.TestCheckResourceAttr(resourceName, "space_id", space.ID),
					resource.TestCheckResourceAttrSet(resourceName, "feed_id"),
					resource.TestCheckResourceAttrSet(resourceName, "name"),
					resource.TestCheckResourceAttr(resourceName, "delete_unreleased_packages_after_days", "14"),
					resource.TestCheckResourceAttr(resourceName, "delete_packages_associated_with_releases", "true"),
					resource.TestCheckResourceAttr(resourceName, "is_built_in_repo_sync_enabled", "true"),
				),
			},
			{
				Config: testAccBuiltInFeedConfig(resourceID, space.ID, "60", "false", "false"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(resourceName, plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					testAccCheckBuiltInFeed(space, func(feed *builtInFeed) error {
						if feed.DeleteUnreleasedPackagesAfterDays == nil || *feed.DeleteUnreleasedPackagesAfterDays != 60 {
							return fmt.Errorf("the built-in feed should delete unreleased packages after 60 days, but holds %v", feed.DeleteUnreleasedPackagesAfterDays)
						}
						if feed.IsBuiltInRepoSyncEnabled {
							return fmt.Errorf("the built-in feed should have repository sync disabled")
						}
						return nil
					}),
					resource.TestCheckResourceAttr(resourceName, "delete_unreleased_packages_after_days", "60"),
					resource.TestCheckResourceAttr(resourceName, "delete_packages_associated_with_releases", "false"),
					resource.TestCheckResourceAttr(resourceName, "is_built_in_repo_sync_enabled", "false"),
				),
			},
			// Re-applying the same configuration changes nothing.
			{
				Config: testAccBuiltInFeedConfig(resourceID, space.ID, "60", "false", "false"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(resourceName, plancheck.ResourceActionNoop),
					},
				},
			},
			// A space has one built-in feed, so it is imported by the space ID.
			{
				ResourceName:      resourceName,
				ImportState:       true,
				ImportStateId:     space.ID,
				ImportStateVerify: true,
			},
			// Leaving the retention period and the release choice out sends nulls,
			// which is how Octopus is told to keep packages forever.
			{
				Config: testAccBuiltInFeedKeepForeverConfig(resourceID, space.ID),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckBuiltInFeed(space, func(feed *builtInFeed) error {
						if feed.DeleteUnreleasedPackagesAfterDays != nil {
							return fmt.Errorf("the built-in feed should keep packages forever, but deletes them after %d days", *feed.DeleteUnreleasedPackagesAfterDays)
						}
						if feed.DeletePackagesAssociatedWithReleases != nil {
							return fmt.Errorf("the built-in feed should hold no choice about packages associated with releases, but holds %v", *feed.DeletePackagesAssociatedWithReleases)
						}
						return nil
					}),
					resource.TestCheckNoResourceAttr(resourceName, "delete_unreleased_packages_after_days"),
					resource.TestCheckNoResourceAttr(resourceName, "delete_packages_associated_with_releases"),
					resource.TestCheckResourceAttr(resourceName, "is_built_in_repo_sync_enabled", "false"),
				),
			},
		},
	})
}

// Octopus refuses a retention period shorter than a day; the provider refuses it
// at plan time so the request never reaches Octopus.
func TestAccBuiltInFeedRejectsZeroDays(t *testing.T) {
	t.Parallel()
	resourceID := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	space := NewTestSpace(t)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config:      testAccBuiltInFeedConfig(resourceID, space.ID, "0", "false", "false"),
				ExpectError: regexp.MustCompile(`(?i)must\s+be\s+between\s+1`),
			},
		},
	})
}

// The example snippet leaves space_id out and takes the space the provider is
// configured with. An omitted space_id is planned as unknown, and unknown counts
// as a change, so the RequiresReplace modifier used to replace the resource on
// every settings change - which made feed_id unknown to the rest of the
// configuration each time.
func TestAccBuiltInFeedWithoutSpaceIdIsUpdatedInPlace(t *testing.T) {
	t.Parallel()
	resourceID := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	resourceName := "octopusdeploy_built_in_feed." + resourceID
	space := NewTestSpace(t)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccBuiltInFeedWithoutSpaceIdConfig(resourceID, space.ID, "14"),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "id", space.ID),
					resource.TestCheckResourceAttr(resourceName, "space_id", space.ID),
					resource.TestCheckResourceAttr(resourceName, "delete_unreleased_packages_after_days", "14"),
				),
			},
			{
				Config: testAccBuiltInFeedWithoutSpaceIdConfig(resourceID, space.ID, "60"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(resourceName, plancheck.ResourceActionUpdate),
					},
				},
				Check: testAccCheckBuiltInFeed(space, func(feed *builtInFeed) error {
					if feed.DeleteUnreleasedPackagesAfterDays == nil || *feed.DeleteUnreleasedPackagesAfterDays != 60 {
						return fmt.Errorf("the built-in feed should delete unreleased packages after 60 days, but holds %v", feed.DeleteUnreleasedPackagesAfterDays)
					}
					return nil
				}),
			},
			{
				Config: testAccBuiltInFeedWithoutSpaceIdConfig(resourceID, space.ID, "60"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(resourceName, plancheck.ResourceActionNoop),
					},
				},
			},
		},
	})
}

func testAccBuiltInFeedWithoutSpaceIdConfig(resourceID, spaceID, days string) string {
	return providerSpaceConfig(spaceID) + fmt.Sprintf(`
resource "octopusdeploy_built_in_feed" "%[1]s" {
  delete_unreleased_packages_after_days = %[2]s
}
`, resourceID, days)
}

func testAccBuiltInFeedConfig(resourceID, spaceID, days, deleteAssociated, sync string) string {
	return providerSpaceConfig(spaceID) + fmt.Sprintf(`
resource "octopusdeploy_built_in_feed" "%[1]s" {
  space_id                                 = "%[2]s"
  delete_unreleased_packages_after_days    = %[3]s
  delete_packages_associated_with_releases = %[4]s
  is_built_in_repo_sync_enabled            = %[5]s
}
`, resourceID, spaceID, days, deleteAssociated, sync)
}

func testAccBuiltInFeedKeepForeverConfig(resourceID, spaceID string) string {
	return providerSpaceConfig(spaceID) + fmt.Sprintf(`
resource "octopusdeploy_built_in_feed" "%[1]s" {
  space_id = "%[2]s"
}
`, resourceID, spaceID)
}

func testAccCheckBuiltInFeed(space *TestSpace, check func(*builtInFeed) error) resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		feed, err := findBuiltInFeed(space.Client, space.ID)
		if err != nil {
			return fmt.Errorf("error retrieving the built-in feed: %s", err)
		}

		return check(feed)
	}
}

// Destroying this resource leaves the feed in place, because Octopus has no way
// to remove the built-in feed of a space.
func testAccCheckBuiltInFeedRetained(space *TestSpace) func(*terraform.State) error {
	return func(s *terraform.State) error {
		for _, state := range s.RootModule().Resources {
			if state.Type != "octopusdeploy_built_in_feed" {
				continue
			}

			if _, err := findBuiltInFeed(space.Client, space.ID); err != nil {
				return fmt.Errorf("the built-in feed of %s should have been left in place: %s", space.ID, err)
			}
		}

		return nil
	}
}

func TestBuiltInFeedPaths(t *testing.T) {
	require.True(t, strings.HasPrefix(builtInFeedsPath("Spaces-1"), "/api/Spaces-1/feeds?feedType=BuiltIn&"))
	require.Equal(t, "/api/Spaces-1/feeds/Feeds-1", builtInFeedPath("Spaces-1", "Feeds-1"))
}

func TestSelectBuiltInFeed(t *testing.T) {
	nuget := &builtInFeed{ID: "Feeds-2", FeedType: "NuGet"}
	builtIn := &builtInFeed{ID: "Feeds-1", FeedType: "BuiltIn"}

	feed, err := selectBuiltInFeed("Spaces-1", []*builtInFeed{nil, nuget, builtIn})
	require.NoError(t, err)
	require.Equal(t, "Feeds-1", feed.ID)

	// A list without a built-in feed must not fall back to another feed, whose
	// settings would otherwise be overwritten.
	_, err = selectBuiltInFeed("Spaces-1", []*builtInFeed{nuget})
	require.ErrorContains(t, err, "Spaces-1")

	_, err = selectBuiltInFeed("Spaces-1", nil)
	require.Error(t, err)
}

func TestExpandBuiltInFeed(t *testing.T) {
	current := &builtInFeed{
		ID:       "Feeds-1",
		Name:     "Octopus Server (built-in)",
		Slug:     "octopus-server-built-in",
		SpaceID:  "Spaces-1",
		FeedType: "BuiltIn",
	}

	model := &schemas.BuiltInFeedResourceModel{
		DeleteUnreleasedPackagesAfterDays:    types.Int64Value(30),
		DeletePackagesAssociatedWithReleases: types.BoolValue(true),
		IsBuiltInRepoSyncEnabled:             types.BoolValue(true),
	}

	request := expandBuiltInFeed(current, model)

	// The identity of the feed is sent back unchanged: Octopus requires the name
	// and derives the slug from what it is given.
	require.Equal(t, "Feeds-1", request.ID)
	require.Equal(t, "Octopus Server (built-in)", request.Name)
	require.Equal(t, "octopus-server-built-in", request.Slug)
	require.Equal(t, "Spaces-1", request.SpaceID)
	require.Equal(t, "BuiltIn", request.FeedType)
	require.NotNil(t, request.DeleteUnreleasedPackagesAfterDays)
	require.Equal(t, int64(30), *request.DeleteUnreleasedPackagesAfterDays)
	require.NotNil(t, request.DeletePackagesAssociatedWithReleases)
	require.True(t, *request.DeletePackagesAssociatedWithReleases)
	require.True(t, request.IsBuiltInRepoSyncEnabled)

	// Unset settings are sent as null: for the retention period that is how
	// Octopus is told to keep packages forever.
	model.DeleteUnreleasedPackagesAfterDays = types.Int64Null()
	model.DeletePackagesAssociatedWithReleases = types.BoolNull()
	model.IsBuiltInRepoSyncEnabled = types.BoolValue(false)
	request = expandBuiltInFeed(current, model)
	require.Nil(t, request.DeleteUnreleasedPackagesAfterDays)
	require.Nil(t, request.DeletePackagesAssociatedWithReleases)
	require.False(t, request.IsBuiltInRepoSyncEnabled)
}

func TestBuiltInFeedRequestSerializesNullRetention(t *testing.T) {
	// The retention period must be serialized as an explicit null rather than
	// omitted, so that a change back to "keep forever" is not read as "leave it".
	request := expandBuiltInFeed(&builtInFeed{ID: "Feeds-1", Name: "n", SpaceID: "Spaces-1"}, &schemas.BuiltInFeedResourceModel{
		DeleteUnreleasedPackagesAfterDays:    types.Int64Null(),
		DeletePackagesAssociatedWithReleases: types.BoolNull(),
		IsBuiltInRepoSyncEnabled:             types.BoolValue(false),
	})

	raw, err := json.Marshal(request)
	require.NoError(t, err)
	body := string(raw)
	require.Contains(t, body, `"DeleteUnreleasedPackagesAfterDays":null`)
	require.Contains(t, body, `"IsBuiltInRepoSyncEnabled":false`)
}

func TestFlattenBuiltInFeed(t *testing.T) {
	days := int64(10)
	deleteAssociated := false
	feed := &builtInFeed{
		ID:                                   "Feeds-1",
		Name:                                 "Octopus Server (built-in)",
		SpaceID:                              "Spaces-2",
		FeedType:                             "BuiltIn",
		DeleteUnreleasedPackagesAfterDays:    &days,
		DeletePackagesAssociatedWithReleases: &deleteAssociated,
		IsBuiltInRepoSyncEnabled:             true,
	}

	var model schemas.BuiltInFeedResourceModel
	flattenBuiltInFeed(feed, &model)

	require.Equal(t, "Spaces-2", model.ID.ValueString())
	require.Equal(t, "Spaces-2", model.SpaceID.ValueString())
	require.Equal(t, "Feeds-1", model.FeedID.ValueString())
	require.Equal(t, "Octopus Server (built-in)", model.Name.ValueString())
	require.Equal(t, int64(10), model.DeleteUnreleasedPackagesAfterDays.ValueInt64())
	require.False(t, model.DeletePackagesAssociatedWithReleases.IsNull())
	require.False(t, model.DeletePackagesAssociatedWithReleases.ValueBool())
	require.True(t, model.IsBuiltInRepoSyncEnabled.ValueBool())

	// "Keep forever" is a null retention period, reported as a null attribute.
	feed.DeleteUnreleasedPackagesAfterDays = nil
	feed.DeletePackagesAssociatedWithReleases = nil
	flattenBuiltInFeed(feed, &model)
	require.True(t, model.DeleteUnreleasedPackagesAfterDays.IsNull())
	require.True(t, model.DeletePackagesAssociatedWithReleases.IsNull())
}
