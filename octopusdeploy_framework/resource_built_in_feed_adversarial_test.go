package octopusdeploy_framework

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/newclient"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/stretchr/testify/require"
)

const builtInFeedAddress = "octopusdeploy_built_in_feed.test"

// builtInFeedHCL describes the feed of the space of the provider. The attributes are HCL.
func builtInFeedHCL(name string, attributes ...string) string {
	return fmt.Sprintf(`
resource "octopusdeploy_built_in_feed" %q {
  %s
}
`, name, strings.Join(attributes, "\n  "))
}

func builtInFeedTest(t *testing.T, steps ...resource.TestStep) {
	t.Helper()
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps:                    steps,
	})
}

func builtInFeedAction(action plancheck.ResourceActionType, checks ...plancheck.PlanCheck) resource.ConfigPlanChecks {
	return resource.ConfigPlanChecks{PreApply: append([]plancheck.PlanCheck{plancheck.ExpectResourceAction(builtInFeedAddress, action)}, checks...)}
}

// changeBuiltInFeed does what somebody does in the portal.
func changeBuiltInFeed(space *TestSpace, change func(*builtInFeed)) error {
	feed, err := findBuiltInFeed(space.Client, space.ID)
	if err != nil {
		return err
	}
	change(feed)
	_, err = newclient.Put[builtInFeed](space.Client.HttpSession(), builtInFeedPath(space.ID, feed.ID), feed)
	return err
}

func checkBuiltInFeedDays(space *TestSpace, feedID string, days int64) resource.TestCheckFunc {
	return testAccCheckBuiltInFeed(space, func(feed *builtInFeed) error {
		if feed.ID != feedID || feed.DeleteUnreleasedPackagesAfterDays == nil || *feed.DeleteUnreleasedPackagesAfterDays != days {
			return fmt.Errorf("expected %s with %d days, got %s with %v", feedID, days, feed.ID, feed.DeleteUnreleasedPackagesAfterDays)
		}
		return nil
	})
}

func TestAccBuiltInFeedRefusesUnsafeValues(t *testing.T) {
	t.Parallel()
	space, other := NewTestSpace(t), NewTestSpace(t)
	provider := space.ProviderConfig()
	steps := []resource.TestStep{}
	for _, test := range [][2]string{
		// The retention task of the space fails with these.
		{`delete_unreleased_packages_after_days = 2147483647`, `between\s+1\s+and\s+730000`},
		{`delete_unreleased_packages_after_days = 730001`, `between\s+1\s+and\s+730000`},
		// This wrote to the feed of the other space.
		{fmt.Sprintf(`space_id = "%s/../%s"`, space.ID, other.ID), `ID\s+of\s+a\s+space`},
		{`space_id = ""`, `ID\s+of\s+a\s+space`},
		{`space_id = "Default"`, `ID\s+of\s+a\s+space`},
	} {
		steps = append(steps, resource.TestStep{Config: provider + builtInFeedHCL("test", test[0]), PlanOnly: true, ExpectError: regexp.MustCompile(test[1])})
	}
	// The last configuration is used to destroy.
	builtInFeedTest(t, append(steps, resource.TestStep{Config: provider + builtInFeedHCL("test", `delete_unreleased_packages_after_days = 730000`)})...)
}

// The API creates a second built-in feed. Octopus lists it first when its name sorts first, and does not use it.
func TestAccBuiltInFeedManagesTheFeedThatOctopusUses(t *testing.T) {
	t.Parallel()
	space := NewTestSpace(t)
	original, err := findBuiltInFeed(space.Client, space.ID)
	require.NoError(t, err)
	second, err := newclient.Post[builtInFeed](space.Client.HttpSession(), "/api/"+space.ID+"/feeds", &builtInFeed{Name: "AAA", SpaceID: space.ID, FeedType: builtInFeedType})
	require.NoError(t, err)
	if len(second.ID) > len(original.ID) {
		t.Skipf("%s sorts before %s, so the name and the ID agree", second.ID, original.ID)
	}

	builtInFeedTest(t, resource.TestStep{
		Config: space.ProviderConfig() + builtInFeedHCL("test", `delete_unreleased_packages_after_days = 33`),
		Check: resource.ComposeTestCheckFunc(
			resource.TestCheckResourceAttr(builtInFeedAddress, "feed_id", original.ID),
			checkBuiltInFeedDays(space, original.ID, 33),
		),
	})
}

func TestAccBuiltInFeedRenamedBetweenPlanAndApply(t *testing.T) {
	t.Parallel()
	space := NewTestSpace(t)
	feed, err := findBuiltInFeed(space.Client, space.ID)
	require.NoError(t, err)
	builtInFeedTest(t,
		resource.TestStep{Config: space.ProviderConfig() + builtInFeedHCL("test", `delete_unreleased_packages_after_days = 50`)},
		resource.TestStep{
			Config: space.ProviderConfig() + builtInFeedHCL("test", `delete_unreleased_packages_after_days = 51`),
			ConfigPlanChecks: builtInFeedAction(plancheck.ResourceActionUpdate, betweenPlanAndApply(func() error {
				return changeBuiltInFeed(space, func(feed *builtInFeed) { feed.Name = "Renamed" })
			})),
			Check: checkBuiltInFeedDays(space, feed.ID, 51),
		},
		resource.TestStep{
			Config:           space.ProviderConfig() + builtInFeedHCL("test", `delete_unreleased_packages_after_days = 51`),
			ConfigPlanChecks: builtInFeedAction(plancheck.ResourceActionNoop),
			Check:            resource.TestCheckResourceAttr(builtInFeedAddress, "name", "Renamed"),
		},
	)
}

func TestAccBuiltInFeedIgnoresTheCaseOfTheSpace(t *testing.T) {
	t.Parallel()
	space := NewTestSpace(t)
	lower := builtInFeedHCL("test", fmt.Sprintf(`space_id = %q`, strings.ToLower(space.ID)), `delete_unreleased_packages_after_days = 50`)
	upper := builtInFeedHCL("test", fmt.Sprintf(`space_id = %q`, space.ID), `delete_unreleased_packages_after_days = 50`)
	builtInFeedTest(t,
		resource.TestStep{Config: lower},
		resource.TestStep{Config: lower, ConfigPlanChecks: builtInFeedAction(plancheck.ResourceActionNoop)},
		resource.TestStep{Config: upper, ConfigPlanChecks: builtInFeedAction(plancheck.ResourceActionUpdate)},
		resource.TestStep{Config: upper, ResourceName: builtInFeedAddress, ImportState: true, ImportStateVerify: true, ImportStateId: strings.ToLower(space.ID)},
	)
}

// The writes overlapped and one failed, or each apply undid the last one without an error.
func TestAccBuiltInFeedRefusesTwoResourcesWithDifferentSettings(t *testing.T) {
	t.Parallel()
	space := NewTestSpace(t)
	first := space.ProviderConfig() + builtInFeedHCL("test", `delete_unreleased_packages_after_days = 10`)
	builtInFeedTest(t,
		resource.TestStep{
			Config:      first + builtInFeedHCL("other", fmt.Sprintf(`space_id = %q`, space.ID), `delete_unreleased_packages_after_days = 400`),
			ExpectError: regexp.MustCompile(`different\s+settings`),
		},
		resource.TestStep{Config: first},
		// The feed moves to another resource, which is not a conflict.
		resource.TestStep{Config: space.ProviderConfig() + builtInFeedHCL("other", `delete_unreleased_packages_after_days = 20`)},
	)
}

// Octopus refuses the second of two writes that overlap.
func TestAccBuiltInFeedInManyResourcesWithTheSameSettings(t *testing.T) {
	t.Parallel()
	space := NewTestSpace(t)
	config := space.ProviderConfig()
	for i := range 8 {
		config += builtInFeedHCL(fmt.Sprintf("test%d", i), `delete_unreleased_packages_after_days = 10`)
	}
	builtInFeedTest(t, resource.TestStep{Config: config})
}

func TestAccBuiltInFeedRefusesToImportAPath(t *testing.T) {
	t.Parallel()
	space, other := NewTestSpace(t), NewTestSpace(t)
	config := space.ProviderConfig() + builtInFeedHCL("test", `delete_unreleased_packages_after_days = 10`)
	steps := []resource.TestStep{{Config: config}}
	for _, id := range []string{space.ID + "/../" + other.ID, other.ID + "/feeds?feedType=BuiltIn&x=", "Default"} {
		steps = append(steps, resource.TestStep{Config: config, ResourceName: builtInFeedAddress, ImportState: true, ImportStateId: id, ExpectError: regexp.MustCompile(`Incorrect Import Identifier`)})
	}
	builtInFeedTest(t, steps...)
}

// The retention task takes the first feed in the order of the ID as text.
func TestSelectBuiltInFeedInTheOrderOfOctopus(t *testing.T) {
	for _, test := range []struct {
		want string
		ids  []string
	}{
		{"Feeds-10469", []string{"Feeds-10473", "Feeds-10469"}},
		{"Feeds-1000", []string{"Feeds-999", "Feeds-1000"}},
		{"Feeds-2", []string{"feeds-builtin", "Feeds-2"}},
	} {
		feeds := []*builtInFeed{}
		for _, id := range test.ids {
			feeds = append(feeds, &builtInFeed{ID: id, FeedType: builtInFeedType})
		}
		feed, err := selectBuiltInFeed("Spaces-1", feeds)
		require.NoError(t, err)
		require.Equal(t, test.want, feed.ID)
	}
}

func TestReplacedBuiltInFeedSettings(t *testing.T) {
	days, yes, no := int64(90), true, false
	empty := &schemas.BuiltInFeedResourceModel{}
	require.Len(t, replacedBuiltInFeedSettings(&builtInFeed{DeleteUnreleasedPackagesAfterDays: &days, DeletePackagesAssociatedWithReleases: &yes, IsBuiltInRepoSyncEnabled: true}, empty), 3)
	// Octopus treats false and null alike.
	require.Empty(t, replacedBuiltInFeedSettings(&builtInFeed{DeletePackagesAssociatedWithReleases: &no}, empty))
	// The plan shows what the configuration names.
	require.Empty(t, replacedBuiltInFeedSettings(&builtInFeed{DeleteUnreleasedPackagesAfterDays: &days}, &schemas.BuiltInFeedResourceModel{DeleteUnreleasedPackagesAfterDays: types.Int64Value(7)}))
}
