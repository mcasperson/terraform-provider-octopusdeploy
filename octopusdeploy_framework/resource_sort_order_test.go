package octopusdeploy_framework

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/newclient"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

// sortOrderTestKind describes how a sort order acceptance test builds the
// items it orders.
type sortOrderTestKind struct {
	kind schemas.SortOrderKind
	// itemType is the Terraform type of the ordered items.
	itemType string
	// itemBody is the HCL inside an item block, given the local name prefix
	// (%[1]s) and the item's suffix (%[2]s). It must set space_id.
	itemBody string
}

var (
	environmentSortOrderTest = sortOrderTestKind{
		kind:     schemas.EnvironmentSortOrderKind,
		itemType: "octopusdeploy_environment",
		itemBody: `
  name     = "%[1]s-%[2]s"
  space_id = octopusdeploy_space.%[1]s.id`,
	}
	tagSetSortOrderTest = sortOrderTestKind{
		kind:     schemas.TagSetSortOrderKind,
		itemType: "octopusdeploy_tag_set",
		itemBody: `
  name     = "%[1]s-%[2]s"
  space_id = octopusdeploy_space.%[1]s.id`,
	}
	workerPoolSortOrderTest = sortOrderTestKind{
		kind:     schemas.WorkerPoolSortOrderKind,
		itemType: "octopusdeploy_static_worker_pool",
		itemBody: `
  name     = "%[1]s-%[2]s"
  space_id = octopusdeploy_space.%[1]s.id`,
	}
)

func TestAccEnvironmentSortOrder(t *testing.T) {
	t.Parallel()
	testAccSortOrder(t, environmentSortOrderTest)
}

func TestAccTagSetSortOrder(t *testing.T) {
	t.Parallel()
	testAccSortOrder(t, tagSetSortOrderTest)
}

func TestAccWorkerPoolSortOrder(t *testing.T) {
	t.Parallel()
	testAccSortOrder(t, workerPoolSortOrderTest)
}

// testAccSortOrder runs the same lifecycle for every sort order resource, in a
// space of its own so no other test adds an item between the read and the PUT:
//
//  1. order all three items;
//  2. order only one, which must move to the front with the other two behind it
//     in their previous relative order;
//  3. re-apply unchanged, expecting an empty plan;
//  4. reorder through the API and expect Terraform to put its item back;
//  5. import by space ID, which takes the whole order;
//  6. reject an ID that is not an item of the space.
func testAccSortOrder(t *testing.T, test sortOrderTestKind) {
	localName := acctest.RandStringFromCharSet(16, acctest.CharSetAlpha)
	resourceName := "octopusdeploy_" + test.kind.ResourceName + "." + localName
	attribute := test.kind.Attribute

	all := []string{"c", "a", "b"}
	onlyB := []string{"b"}

	var spaceID string
	ids := map[string]string{}
	capture := func(s *terraform.State) error {
		space, ok := s.RootModule().Resources["octopusdeploy_space."+localName]
		if !ok {
			return fmt.Errorf("space not found in state")
		}
		spaceID = space.Primary.ID
		for _, suffix := range all {
			item, ok := s.RootModule().Resources[test.itemType+"."+localName+"_"+suffix]
			if !ok {
				return fmt.Errorf("%s %s not found in state", test.kind.Singular, suffix)
			}
			ids[suffix] = item.Primary.ID
		}
		return nil
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccSortOrderConfig(test, localName, all),
				Check: resource.ComposeTestCheckFunc(
					capture,
					resource.TestCheckResourceAttr(resourceName, attribute+".#", "3"),
					resource.TestCheckResourceAttrPair(resourceName, attribute+".0", test.itemType+"."+localName+"_c", "id"),
					resource.TestCheckResourceAttrPair(resourceName, attribute+".1", test.itemType+"."+localName+"_a", "id"),
					resource.TestCheckResourceAttrPair(resourceName, attribute+".2", test.itemType+"."+localName+"_b", "id"),
					resource.TestCheckResourceAttrPair(resourceName, "space_id", "octopusdeploy_space."+localName, "id"),
					resource.TestCheckResourceAttrPair(resourceName, "id", "octopusdeploy_space."+localName, "id"),
					testAccSortOrderInOctopus(test.kind, &spaceID, ids, []string{"c", "a", "b"}),
				),
			},
			{
				Config: testAccSortOrderConfig(test, localName, onlyB),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(resourceName, plancheck.ResourceActionUpdate)},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, attribute+".#", "1"),
					resource.TestCheckResourceAttrPair(resourceName, attribute+".0", test.itemType+"."+localName+"_b", "id"),
					testAccSortOrderInOctopus(test.kind, &spaceID, ids, []string{"b", "c", "a"}),
				),
			},
			{
				Config: testAccSortOrderConfig(test, localName, onlyB),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
			},
			{
				PreConfig: func() {
					testAccSortOrderSetInOctopus(t, test.kind, spaceID, ids, []string{"a", "b", "c"})
				},
				Config: testAccSortOrderConfig(test, localName, onlyB),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(resourceName, plancheck.ResourceActionUpdate)},
				},
				Check: testAccSortOrderInOctopus(test.kind, &spaceID, ids, []string{"b", "a", "c"}),
			},
			{
				ResourceName:      resourceName,
				ImportState:       true,
				ImportStateIdFunc: func(*terraform.State) (string, error) { return spaceID, nil },
				ImportStateCheck: func(states []*terraform.InstanceState) error {
					if len(states) != 1 {
						return fmt.Errorf("imported %d instances, want 1", len(states))
					}
					attrs := states[0].Attributes
					if attrs["space_id"] != spaceID || attrs["id"] != spaceID {
						return fmt.Errorf("imported id/space_id = %q/%q, want %q", attrs["id"], attrs["space_id"], spaceID)
					}
					// The import takes every item of the space, which for worker
					// pools includes the space's default pool after these three.
					for i, suffix := range []string{"b", "a", "c"} {
						if got := attrs[fmt.Sprintf("%s.%d", attribute, i)]; got != ids[suffix] {
							return fmt.Errorf("imported %s.%d = %q, want %s (%s)", attribute, i, got, suffix, ids[suffix])
						}
					}
					return nil
				},
			},
			{
				Config:      testAccSortOrderConfigWithExtraID(test, localName, onlyB, strings.Replace(test.kind.Example, "-1", "-999999", 1)),
				ExpectError: regexp.MustCompile("Unknown " + test.kind.Plural),
			},
		},
	})
}

func testAccSortOrderConfig(test sortOrderTestKind, localName string, order []string) string {
	return testAccSortOrderConfigWithExtraID(test, localName, order, "")
}

func testAccSortOrderConfigWithExtraID(test sortOrderTestKind, localName string, order []string, extraID string) string {
	var config strings.Builder
	fmt.Fprintf(&config, `
resource "octopusdeploy_space" "%[1]s" {
  name                  = "%[1]s"
  space_managers_teams  = ["teams-everyone"]
  is_task_queue_stopped = true
}
`, localName)

	for _, suffix := range []string{"a", "b", "c"} {
		fmt.Fprintf(&config, "\nresource %q \"%s_%s\" {%s\n}\n", test.itemType, localName, suffix, fmt.Sprintf(test.itemBody, localName, suffix))
	}

	references := make([]string, 0, len(order)+1)
	for _, suffix := range order {
		references = append(references, fmt.Sprintf("%s.%s_%s.id", test.itemType, localName, suffix))
	}
	if extraID != "" {
		references = append(references, fmt.Sprintf("%q", extraID))
	}

	fmt.Fprintf(&config, `
resource "octopusdeploy_%[1]s" "%[2]s" {
  space_id = octopusdeploy_space.%[2]s.id
  %[3]s = [%[4]s]
}
`, test.kind.ResourceName, localName, test.kind.Attribute, strings.Join(references, ", "))

	return config.String()
}

// testAccSortOrderInOctopus checks, through the API, that the space's items
// begin with the given test items in the given order.
func testAccSortOrderInOctopus(kind schemas.SortOrderKind, spaceID *string, ids map[string]string, want []string) resource.TestCheckFunc {
	return func(*terraform.State) error {
		items, err := listSortableItems(octoClient, *spaceID, kind)
		if err != nil {
			return fmt.Errorf("unable to list the %s of %s: %w", kind.Plural, *spaceID, err)
		}

		// Keep only the test's items, so a space's built-in items (such as its
		// default worker pool) do not matter.
		testIDs := map[string]string{}
		for suffix, id := range ids {
			testIDs[id] = suffix
		}
		var got []string
		for _, item := range items {
			if suffix, ok := testIDs[item.ID]; ok {
				got = append(got, suffix)
			}
		}

		if !slices.Equal(got, want) {
			return fmt.Errorf("the %s of %s are ordered %v in Octopus, want %v", kind.Plural, *spaceID, got, want)
		}
		return nil
	}
}

// testAccSortOrderSetInOctopus reorders the test's items through the API,
// placing them first, to simulate a change made outside Terraform.
func testAccSortOrderSetInOctopus(t *testing.T, kind schemas.SortOrderKind, spaceID string, ids map[string]string, order []string) {
	items, err := listSortableItems(octoClient, spaceID, kind)
	if err != nil {
		t.Fatalf("unable to list the %s of %s: %s", kind.Plural, spaceID, err)
	}

	first := make([]string, 0, len(order))
	for _, suffix := range order {
		first = append(first, ids[suffix])
	}
	body, _ := mergeSortOrder(first, sortableItemIDs(items))

	if _, err := newclient.Put[any](octoClient.HttpSession(), sortOrderPath(spaceID, kind), body); err != nil {
		t.Fatalf("unable to reorder the %s of %s: %s", kind.Plural, spaceID, err)
	}
}
