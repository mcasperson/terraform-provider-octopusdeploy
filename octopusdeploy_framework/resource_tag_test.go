package octopusdeploy_framework

import (
	"fmt"
	"github.com/stretchr/testify/assert"
	"regexp"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/tagsets"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

func TestAccTag(t *testing.T) {
	t.Parallel()
	tagSetName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	tagSetMigrationName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	tagName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	tenantName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	tagColor := "#6e6e6e"
	tagResourceName := "octopusdeploy_tag." + tagName

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccTagDestroy,
		Steps: []resource.TestStep{
			{
				Config: testTagConfig(tagSetName, tagName, tagColor),
				Check: resource.ComposeTestCheckFunc(
					testTagExists(tagResourceName),
					resource.TestCheckResourceAttr(tagResourceName, "name", tagName),
					resource.TestCheckResourceAttr(tagResourceName, "color", tagColor),
					resource.TestCheckResourceAttrSet(tagResourceName, "id"),
					resource.TestCheckResourceAttrSet(tagResourceName, "tag_set_id"),
					resource.TestCheckResourceAttrSet(tagResourceName, "tag_set_space_id"),
				),
			},
			{
				Config: testTagConfigUpdate(tagSetName, tagName, "#ff0000"),
				Check: resource.ComposeTestCheckFunc(
					testTagExists(tagResourceName),
					resource.TestCheckResourceAttr(tagResourceName, "name", tagName),
					resource.TestCheckResourceAttr(tagResourceName, "color", "#ff0000"),
					resource.TestCheckResourceAttrSet(tagResourceName, "id"),
					resource.TestCheckResourceAttrSet(tagResourceName, "tag_set_id"),
					resource.TestCheckResourceAttrSet(tagResourceName, "tag_set_space_id"),
				),
			},
			{
				Config: testTagMigrationConfigUpdate(tenantName, tagSetName, tagSetMigrationName, tagName, "#ff0000"),
				Check: resource.ComposeTestCheckFunc(
					testTagMigrationWorksAsExpected(t, tagResourceName, tagSetMigrationName),
				),
			},
			{
				ResourceName:      tagResourceName,
				ImportState:       true,
				ImportStateVerify: true,
				ImportStateIdFunc: testAccTagImportStateIdFunc(tagResourceName),
			},
		},
	})
}

// TestAccTagUpdateKeepsID edits a tag that a tenant uses. Octopus refuses to remove such a tag, so every edit
// has to reach it as a change to the existing tag rather than as a removal and an addition.
// https://github.com/OctopusDeploy/terraform-provider-octopusdeploy/issues/304
func TestAccTagUpdateKeepsID(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	const tag = "octopusdeploy_tag.used"
	const sibling = "octopusdeploy_tag.sibling"
	var tagID, siblingID string

	step := func(config string, tagName string, color string, sortOrder string) resource.TestStep {
		return resource.TestStep{
			Config: config,
			ConfigPlanChecks: resource.ConfigPlanChecks{
				PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(tag, plancheck.ResourceActionUpdate),
				},
				PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
			},
			Check: resource.ComposeTestCheckFunc(
				resource.TestCheckResourceAttrPtr(tag, "id", &tagID),
				resource.TestCheckResourceAttrPtr(sibling, "id", &siblingID),
				testAccCheckTagInOctopus(tag, tagName, color, sortOrder),
				testAccCheckTagInOctopus(sibling, "sibling", "#eeeeee", "9"),
				resource.TestCheckTypeSetElemAttr("octopusdeploy_tenant.test", "tenant_tags.*", name+"/"+tagName),
			),
		}
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccTagDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccTagUsedByTenantConfig(name, "used", "#111111", "sort_order = 5"),
				Check: resource.ComposeTestCheckFunc(
					testAccStoreTagID(tag, &tagID),
					testAccStoreTagID(sibling, &siblingID),
				),
			},
			step(testAccTagUsedByTenantConfig(name, "used", "#222222", "sort_order = 5"), "used", "#222222", "5"),
			step(testAccTagUsedByTenantConfig(name, "renamed", "#222222", "sort_order = 6"), "renamed", "#222222", "6"),
			// An omitted sort order keeps the one Octopus holds.
			step(testAccTagUsedByTenantConfig(name, "renamed", "#333333", ""), "renamed", "#333333", "6"),
			// A rename to a sibling's name is refused, and must not overwrite the sibling.
			{
				Config:      testAccTagUsedByTenantConfig(name, "sibling", "#444444", ""),
				ExpectError: regexp.MustCompile(`already in use by other`),
			},
			step(testAccTagUsedByTenantConfig(name, "renamed", "#555555", ""), "renamed", "#555555", "6"),
		},
	})
}

// TestAccTagDeletedOutsideTerraform deletes the tag through the API, and expects it to be created again.
func TestAccTagDeletedOutsideTerraform(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	resourceName := "octopusdeploy_tag." + name
	var spaceID, tagSetID string

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccTagDestroy,
		Steps: []resource.TestStep{
			{
				Config: testTagConfig(name, name, "#111111"),
				Check: func(s *terraform.State) error {
					attributes := s.RootModule().Resources[resourceName].Primary.Attributes
					spaceID, tagSetID = attributes["tag_set_space_id"], attributes["tag_set_id"]
					return nil
				},
			},
			{
				PreConfig: func() {
					tagSet, err := tagsets.GetByID(octoClient, spaceID, tagSetID)
					if err != nil {
						t.Fatal(err)
					}
					tagSet.Tags = nil
					if _, err := tagsets.Update(octoClient, tagSet); err != nil {
						t.Fatal(err)
					}
				},
				Config: testTagConfig(name, name, "#111111"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(resourceName, plancheck.ResourceActionCreate),
					},
				},
				Check: testAccCheckTagInOctopus(resourceName, name, "#111111", "0"),
			},
		},
	})
}

func TestFindTagIndexPrefersIDOverName(t *testing.T) {
	tags := []*tagsets.Tag{
		{ID: "TagSets-1/Tags-1", Name: "beta"},
		{ID: "TagSets-1/Tags-2", Name: "alpha"},
	}

	assert.Equal(t, 1, findTagIndex(tags, "TagSets-1/Tags-2", "beta"))
	assert.Equal(t, 0, findTagIndex(tags, "TagSets-1/Tags-3", "beta"))
	assert.Equal(t, -1, findTagIndex(tags, "TagSets-1/Tags-3", "gamma"))
}

func testAccStoreTagID(resourceName string, id *string) resource.TestCheckFunc {
	return resource.TestCheckResourceAttrWith(resourceName, "id", func(value string) error {
		*id = value
		return nil
	})
}

func testAccCheckTagInOctopus(resourceName string, name string, color string, sortOrder string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[resourceName]
		if !ok {
			return fmt.Errorf("not found: %s", resourceName)
		}

		tagSet, err := tagsets.GetByID(octoClient, rs.Primary.Attributes["tag_set_space_id"], rs.Primary.Attributes["tag_set_id"])
		if err != nil {
			return err
		}

		for _, tag := range tagSet.Tags {
			if tag.ID != rs.Primary.ID {
				continue
			}
			if tag.Name != name || tag.Color != color || fmt.Sprint(tag.SortOrder) != sortOrder {
				return fmt.Errorf("tag %s is %q, %s, sort order %d; expected %q, %s, %s", tag.ID, tag.Name, tag.Color, tag.SortOrder, name, color, sortOrder)
			}
			return nil
		}

		return fmt.Errorf("tag %s not found in tag set %s", rs.Primary.ID, tagSet.ID)
	}
}

func testAccTagUsedByTenantConfig(name string, tagName string, color string, sortOrder string) string {
	return fmt.Sprintf(`
		resource "octopusdeploy_tag_set" "test" {
			name = "%[1]s"
		}

		resource "octopusdeploy_tag" "sibling" {
			name       = "sibling"
			color      = "#eeeeee"
			sort_order = 9
			tag_set_id = octopusdeploy_tag_set.test.id
		}

		resource "octopusdeploy_tag" "used" {
			name       = "%[2]s"
			color      = "%[3]s"
			tag_set_id = octopusdeploy_tag_set.test.id
			%[4]s
		}

		resource "octopusdeploy_tenant" "test" {
			name        = "%[1]s"
			tenant_tags = [octopusdeploy_tag.used.canonical_tag_name]
		}
	`, name, tagName, color, sortOrder)
}

func testTagMigrationWorksAsExpected(t *testing.T, n string, tagSetMigrationName string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[n]
		if !ok {
			return fmt.Errorf("not found: %s", n)
		}

		if rs.Primary.ID == "" {
			return fmt.Errorf("no ID is set")
		}

		tagSetID := rs.Primary.Attributes["tag_set_id"]
		tagSet, err := tagsets.GetByID(octoClient, rs.Primary.Attributes["tag_set_space_id"], tagSetID)
		assert.Equal(t, tagSet.Name, tagSetMigrationName)

		if err != nil {
			return fmt.Errorf("error retrieving tag set: %s", err)
		}

		for _, tag := range tagSet.Tags {
			if tag.ID == rs.Primary.ID {
				return nil
			}
		}

		return fmt.Errorf("tag not found in tag set")
	}
}

func testTagConfig(tagSetName, tagName, tagColor string) string {
	var tfConfig = fmt.Sprintf(`
		resource "octopusdeploy_tag_set" "%s" {
			name        = "%s"
			description = "Test tag set"
		}

		resource "octopusdeploy_tag" "%s" {
			name        = "%s"
			color       = "%s"
			description = "Test tag"
			tag_set_id  = octopusdeploy_tag_set.%s.id
		}
	`, tagSetName, tagSetName, tagName, tagName, tagColor, tagSetName)
	return tfConfig
}

func testTagConfigUpdate(tagSetName, tagName, tagColor string) string {
	var tfConfig = fmt.Sprintf(`
		resource "octopusdeploy_tag_set" "%s" {
			name        = "%s"
			description = "Test tag set"
		}

		resource "octopusdeploy_tag" "%s" {
			name        = "%s"
			color       = "%s"
			description = "Updated test tag"
			tag_set_id  = octopusdeploy_tag_set.%s.id
		}
	`, tagSetName, tagSetName, tagName, tagName, tagColor, tagSetName)
	return tfConfig
}

func testTagMigrationConfigUpdate(tenantName, tagSetName, tagSetMigrationName, tagName, tagColor string) string {
	var tfConfig = fmt.Sprintf(`
		resource "octopusdeploy_tenant" "tenant1" {
			name        = "%s"
		}

		resource "octopusdeploy_tag_set" "%s" {
			name        = "%s"
			description = "Test tag set"
  			depends_on = [ octopusdeploy_tenant.tenant1 ]
		}

		resource "octopusdeploy_tag_set" "%s" {
			name        = "%s"
			description = "Test tag set"
			depends_on = [ octopusdeploy_tenant.tenant1 ]
		}

		resource "octopusdeploy_tag" "%s" {
			name        = "%s"
			color       = "%s"
			description = "Updated test tag"
			tag_set_id  = octopusdeploy_tag_set.%s.id
			depends_on = [ octopusdeploy_tenant.tenant1 ]
		}
	`, tenantName, tagSetName, tagSetName, tagSetMigrationName, tagSetMigrationName, tagName, tagName, tagColor, tagSetMigrationName)
	return tfConfig
}

func testAccTagDestroy(s *terraform.State) error {

	for _, rs := range s.RootModule().Resources {
		if rs.Type != "octopusdeploy_tag" {
			continue
		}

		tagSetID := rs.Primary.Attributes["tag_set_id"]
		tagSet, err := tagsets.GetByID(octoClient, rs.Primary.Attributes["space_id"], tagSetID)
		if err != nil {
			return nil // If the tag set is gone, the tag is gone too
		}

		for _, tag := range tagSet.Tags {
			if tag.ID == rs.Primary.ID {
				return fmt.Errorf("Tag still exists")
			}
		}
	}

	return nil
}

func testAccTagImportStateIdFunc(resourceName string) resource.ImportStateIdFunc {
	return func(s *terraform.State) (string, error) {
		rs, ok := s.RootModule().Resources[resourceName]
		if !ok {
			return "", fmt.Errorf("Not found: %s", resourceName)
		}

		tagID := rs.Primary.ID

		return tagID, nil
	}
}
