package octopusdeploy_framework

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

// The collection endpoint of a project answers with every group it holds, so
// the exact name and the id filters are applied by the provider; the partial
// name is the only filter Octopus applies itself.
func TestAccDataSourceRolloutGroupsByFilter(t *testing.T) {
	t.Parallel()
	resourceID := testAccRolloutGroupResourceID()
	firstGroup := "octopusdeploy_rollout_group." + resourceID + "_first"
	secondGroup := "octopusdeploy_rollout_group." + resourceID + "_second"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			// Reading by the exact name of one group answers with that group and
			// the read-only attributes the resource holds.
			{
				Config: testAccRolloutGroupPairConfig(resourceID) +
					testAccDataSourceRolloutGroupsByNameConfig(resourceID, ""),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDataSourceRolloutGroupsID(fmt.Sprintf("data.octopusdeploy_rollout_groups.%[1]s_name", resourceID)),
					resource.TestCheckResourceAttr(fmt.Sprintf("data.octopusdeploy_rollout_groups.%[1]s_name", resourceID), "rollout_groups.#", "1"),
					resource.TestCheckResourceAttrPair(fmt.Sprintf("data.octopusdeploy_rollout_groups.%[1]s_name", resourceID), "rollout_groups.0.id", firstGroup, "id"),
					resource.TestCheckResourceAttrPair(fmt.Sprintf("data.octopusdeploy_rollout_groups.%[1]s_name", resourceID), "rollout_groups.0.name", firstGroup, "name"),
					resource.TestCheckResourceAttrPair(fmt.Sprintf("data.octopusdeploy_rollout_groups.%[1]s_name", resourceID), "rollout_groups.0.project_id", firstGroup, "project_id"),
					resource.TestCheckResourceAttrPair(fmt.Sprintf("data.octopusdeploy_rollout_groups.%[1]s_name", resourceID), "rollout_groups.0.space_id", firstGroup, "space_id"),
					resource.TestCheckResourceAttr(fmt.Sprintf("data.octopusdeploy_rollout_groups.%[1]s_name", resourceID), "rollout_groups.0.feature_flags.#", "0"),
				),
			},
			// A name that is only part of a group's name matches nothing, while
			// the same string as a partial name matches both groups. A name in
			// the other case still matches, because Octopus compares group names
			// case-insensitively.
			{
				Config: testAccRolloutGroupPairConfig(resourceID) +
					testAccDataSourceRolloutGroupsByNameConfig(resourceID, resourceID+" first gr") +
					testAccDataSourceRolloutGroupsByPartialNameConfig(resourceID, resourceID) +
					testAccDataSourceRolloutGroupsByUpperNameConfig(resourceID),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(fmt.Sprintf("data.octopusdeploy_rollout_groups.%[1]s_name", resourceID), "rollout_groups.#", "0"),
					resource.TestCheckResourceAttr(fmt.Sprintf("data.octopusdeploy_rollout_groups.%[1]s_partial", resourceID), "rollout_groups.#", "2"),
					resource.TestCheckResourceAttrPair(fmt.Sprintf("data.octopusdeploy_rollout_groups.%[1]s_upper", resourceID), "rollout_groups.0.id", secondGroup, "id"),
				),
			},
			// A group can also be read by ID.
			{
				Config: testAccRolloutGroupPairConfig(resourceID) +
					testAccDataSourceRolloutGroupsByIDConfig(resourceID),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDataSourceRolloutGroupsID(fmt.Sprintf("data.octopusdeploy_rollout_groups.%[1]s_id", resourceID)),
					resource.TestCheckResourceAttr(fmt.Sprintf("data.octopusdeploy_rollout_groups.%[1]s_id", resourceID), "rollout_groups.#", "1"),
					resource.TestCheckResourceAttrPair(fmt.Sprintf("data.octopusdeploy_rollout_groups.%[1]s_id", resourceID), "rollout_groups.0.id", secondGroup, "id"),
				),
			},
			// Groups belong to a project, so a project that holds none answers
			// with an empty list even though the space holds both groups above.
			{
				Config: testAccRolloutGroupPairConfig(resourceID) +
					testAccDataSourceRolloutGroupsInOtherProjectConfig(resourceID),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDataSourceRolloutGroupsID(fmt.Sprintf("data.octopusdeploy_rollout_groups.%[1]s_other", resourceID)),
					resource.TestCheckResourceAttr(fmt.Sprintf("data.octopusdeploy_rollout_groups.%[1]s_other", resourceID), "rollout_groups.#", "0"),
				),
			},
		},
	})
}

func TestAccDataSourceRolloutGroupsPaging(t *testing.T) {
	t.Parallel()
	resourceID := testAccRolloutGroupResourceID()

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccRolloutGroupPairConfig(resourceID) + testAccDataSourceRolloutGroupsPagedConfig(resourceID),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDataSourceRolloutGroupsID(fmt.Sprintf("data.octopusdeploy_rollout_groups.%[1]s_take", resourceID)),
					resource.TestCheckResourceAttr(fmt.Sprintf("data.octopusdeploy_rollout_groups.%[1]s_take", resourceID), "rollout_groups.#", "1"),
					resource.TestCheckResourceAttr(fmt.Sprintf("data.octopusdeploy_rollout_groups.%[1]s_skip", resourceID), "rollout_groups.#", "1"),
					resource.TestCheckResourceAttr(fmt.Sprintf("data.octopusdeploy_rollout_groups.%[1]s_all", resourceID), "rollout_groups.#", "2"),
					// The two pages hold different groups, so paging is not
					// returning the same group twice.
					testAccDataSourceRolloutGroupsPagesDiffer(resourceID),
					resource.TestCheckResourceAttr(fmt.Sprintf("data.octopusdeploy_rollout_groups.%[1]s_beyond", resourceID), "rollout_groups.#", "0"),
				),
			},
		},
	})
}

// The membership of a group is derived from the flags that name it, so the data
// source - which reads Octopus directly rather than Terraform state - reports
// it even when the flag was created after the group in the same apply.
func TestAccDataSourceRolloutGroupsReportsFeatureFlagUsage(t *testing.T) {
	t.Parallel()
	resourceID := testAccRolloutGroupResourceID()
	flagPrefix := "octopusdeploy_feature_flag." + resourceID
	dataSourceName := fmt.Sprintf("data.octopusdeploy_rollout_groups.%s_usage", resourceID)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccRolloutGroupWithFeatureFlagConfig(resourceID) + fmt.Sprintf(`
data "octopusdeploy_rollout_groups" "%[1]s_usage" {
  project_id = octopusdeploy_project.%[1]s.id
  name       = "%[1]s cohort"

  depends_on = [octopusdeploy_feature_flag.%[1]s]
}
`, resourceID),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDataSourceRolloutGroupsID(dataSourceName),
					resource.TestCheckResourceAttr(dataSourceName, "rollout_groups.#", "1"),
					resource.TestCheckResourceAttr(dataSourceName, "rollout_groups.0.name", resourceID+" cohort"),
					resource.TestCheckResourceAttr(dataSourceName, "rollout_groups.0.feature_flags.#", "1"),
					resource.TestCheckResourceAttrPair(dataSourceName, "rollout_groups.0.feature_flags.0.id", flagPrefix, "id"),
					resource.TestCheckResourceAttr(dataSourceName, "rollout_groups.0.feature_flags.0.name", resourceID+" flag"),
				),
			},
		},
	})
}

func testAccCheckDataSourceRolloutGroupsID(name string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[name]
		if !ok {
			return fmt.Errorf("not found: %s", name)
		}

		if rs.Primary.ID == "" {
			return fmt.Errorf("no ID is set")
		}

		return nil
	}
}

// testAccDataSourceRolloutGroupsPagesDiffer checks that the first page and the
// skipped page of the same query hold different groups.
func testAccDataSourceRolloutGroupsPagesDiffer(resourceID string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		take, ok := s.RootModule().Resources[fmt.Sprintf("data.octopusdeploy_rollout_groups.%s_take", resourceID)]
		if !ok {
			return fmt.Errorf("not found: data.octopusdeploy_rollout_groups.%s_take", resourceID)
		}

		skipped, ok := s.RootModule().Resources[fmt.Sprintf("data.octopusdeploy_rollout_groups.%s_skip", resourceID)]
		if !ok {
			return fmt.Errorf("not found: data.octopusdeploy_rollout_groups.%s_skip", resourceID)
		}

		first := take.Primary.Attributes["rollout_groups.0.name"]
		second := skipped.Primary.Attributes["rollout_groups.0.name"]
		if first == second {
			return fmt.Errorf("both pages hold %s, so skip did not move the window", first)
		}

		return nil
	}
}

// testAccRolloutGroupPairConfig creates two groups in one project so the data
// source has more than one result to filter and page over. Octopus returns
// groups in name order, which is what makes the paging expectations stable.
func testAccRolloutGroupPairConfig(resourceID string) string {
	return testAccRolloutGroupFixtures(resourceID) + fmt.Sprintf(`
resource "octopusdeploy_rollout_group" "%[1]s_first" {
  project_id = octopusdeploy_project.%[1]s.id
  name       = "%[1]s first group"
}

resource "octopusdeploy_rollout_group" "%[1]s_second" {
  project_id = octopusdeploy_project.%[1]s.id
  name       = "%[1]s second group"
}
`, resourceID)
}

// testAccDataSourceRolloutGroupsByNameConfig reads a group by its exact name.
// depends_on keeps the read until after the group exists, which is the only way
// a name filter can be checked against a group the same configuration creates.
func testAccDataSourceRolloutGroupsByNameConfig(resourceID string, name string) string {
	exactName := fmt.Sprintf("octopusdeploy_rollout_group.%[1]s_first.name", resourceID)
	if name != "" {
		exactName = fmt.Sprintf("%q", name)
	}

	return fmt.Sprintf(`
data "octopusdeploy_rollout_groups" "%[1]s_name" {
  project_id = octopusdeploy_project.%[1]s.id
  name       = %[2]s

  depends_on = [octopusdeploy_rollout_group.%[1]s_first, octopusdeploy_rollout_group.%[1]s_second]
}
`, resourceID, exactName)
}

func testAccDataSourceRolloutGroupsByUpperNameConfig(resourceID string) string {
	return fmt.Sprintf(`
data "octopusdeploy_rollout_groups" "%[1]s_upper" {
  project_id = octopusdeploy_project.%[1]s.id
  name       = upper(octopusdeploy_rollout_group.%[1]s_second.name)

  depends_on = [octopusdeploy_rollout_group.%[1]s_first, octopusdeploy_rollout_group.%[1]s_second]
}
`, resourceID)
}

func testAccDataSourceRolloutGroupsByPartialNameConfig(resourceID string, partialName string) string {
	return fmt.Sprintf(`
data "octopusdeploy_rollout_groups" "%[1]s_partial" {
  project_id   = octopusdeploy_project.%[1]s.id
  partial_name = "%[2]s"

  depends_on = [octopusdeploy_rollout_group.%[1]s_first, octopusdeploy_rollout_group.%[1]s_second]
}
`, resourceID, partialName)
}

func testAccDataSourceRolloutGroupsByIDConfig(resourceID string) string {
	return fmt.Sprintf(`
data "octopusdeploy_rollout_groups" "%[1]s_id" {
  project_id = octopusdeploy_project.%[1]s.id
  ids        = [octopusdeploy_rollout_group.%[1]s_second.id]
}
`, resourceID)
}

func testAccDataSourceRolloutGroupsInOtherProjectConfig(resourceID string) string {
	return fmt.Sprintf(`
data "octopusdeploy_rollout_groups" "%[1]s_other" {
  project_id = octopusdeploy_project.%[1]s_other.id

  depends_on = [octopusdeploy_rollout_group.%[1]s_first, octopusdeploy_rollout_group.%[1]s_second]
}
`, resourceID)
}

func testAccDataSourceRolloutGroupsPagedConfig(resourceID string) string {
	return fmt.Sprintf(`
data "octopusdeploy_rollout_groups" "%[1]s_take" {
  project_id   = octopusdeploy_project.%[1]s.id
  partial_name = "%[1]s"
  skip         = 0
  take         = 1

  depends_on = [octopusdeploy_rollout_group.%[1]s_first, octopusdeploy_rollout_group.%[1]s_second]
}

data "octopusdeploy_rollout_groups" "%[1]s_skip" {
  project_id   = octopusdeploy_project.%[1]s.id
  partial_name = "%[1]s"
  skip         = 1
  take         = 1

  depends_on = [octopusdeploy_rollout_group.%[1]s_first, octopusdeploy_rollout_group.%[1]s_second]
}

data "octopusdeploy_rollout_groups" "%[1]s_all" {
  project_id   = octopusdeploy_project.%[1]s.id
  partial_name = "%[1]s"

  depends_on = [octopusdeploy_rollout_group.%[1]s_first, octopusdeploy_rollout_group.%[1]s_second]
}

data "octopusdeploy_rollout_groups" "%[1]s_beyond" {
  project_id   = octopusdeploy_project.%[1]s.id
  partial_name = "%[1]s"
  skip         = 5

  depends_on = [octopusdeploy_rollout_group.%[1]s_first, octopusdeploy_rollout_group.%[1]s_second]
}
`, resourceID)
}
