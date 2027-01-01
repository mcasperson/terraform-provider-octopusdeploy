package octopusdeploy_framework

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

// Adversarial tests for octopusdeploy_tag, measured on the local server
// (2027.0.13664) and in the decompiled TagSetHelper, TagValidator and
// ModifyTagSetCommandHandler:
//
//   - Octopus trims name, description and colour as it stores them and refuses a
//     blank or "/" name and a colour that is not #RGB/#RRGGBB; every write is a
//     whole-tag-set PUT, so a bad value must be refused at plan, before any write.
//   - sort_order is stored as an int; Octopus accepts negatives but refuses > int32.
//     When every tag in the set has sort_order 0, Octopus writes each tag's position
//     as its sort order, so an explicit 0 for a non-first tag cannot round-trip.
//   - Moving a tag removes it from the source tag set before adding it to the
//     destination; a FreeText destination refuses tag options, so the move must be
//     refused before the source is touched.
//   - tag_set_space_id changes replace (a space-only change used to fall through to
//     an in-place update against the wrong space).
//   - Import accepts Spaces-N:TagSets-N/Tags-M as well as a bare TagSets-N/Tags-M.
func TestAccTagAdversarialPlanRefusals(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(16, acctest.CharSetAlpha)
	tag := func(extra string) string {
		return fmt.Sprintf(`
resource "octopusdeploy_tag_set" "%[1]s" { name = "%[1]s" }
resource "octopusdeploy_tag" "test" {
  name       = "taggy"
  color      = "#112233"
  tag_set_id = octopusdeploy_tag_set.%[1]s.id
  %[2]s
}`, name, extra)
	}
	for testName, test := range map[string]struct{ config, want string }{
		"padded name":          {strings.Replace(tag(""), `name       = "taggy"`, `name       = " taggy"`, 1), "Invalid Tag Name"},
		"blank name":           {strings.Replace(tag(""), `name       = "taggy"`, `name       = "   "`, 1), "Invalid Tag Name"},
		"slash in name":        {strings.Replace(tag(""), `name       = "taggy"`, `name       = "tag/gy"`, 1), "Invalid Tag Name"},
		"named colour":         {strings.Replace(tag(""), `"#112233"`, `"red"`, 1), "Invalid Tag Color"},
		"short colour":         {strings.Replace(tag(""), `"#112233"`, `"#12345"`, 1), "Invalid Tag Color"},
		"long colour":          {strings.Replace(tag(""), `"#112233"`, `"#1234567"`, 1), "Invalid Tag Color"},
		"padded description":   {tag(`description = " x"`), "Invalid Tag Description"},
		"sort_order too large": {tag("sort_order = 2147483648"), "Invalid Tag Sort Order"},
		"bad tag_set_id":       {strings.Replace(tag(""), `tag_set_id = octopusdeploy_tag_set.`+name+`.id`, `tag_set_id = "TagSets-1/../TagSets-2"`, 1), "Invalid Tag Set ID"},
		"bad tag_set_space_id": {tag(`tag_set_space_id = "Spaces-1/../Spaces-2"`), "Invalid Space ID"},
	} {
		t.Run(testName, func(t *testing.T) {
			resource.Test(t, resource.TestCase{
				PreCheck:                 func() { TestAccPreCheck(t) },
				ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
				CheckDestroy:             testAccTagDestroy,
				Steps: []resource.TestStep{{
					Config:      test.config,
					ExpectError: regexp.MustCompile(regexp.QuoteMeta(test.want)),
				}},
			})
		})
	}
}

func TestAccTagAdversarialSortOrderZero(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(16, acctest.CharSetAlpha)
	const resourceName = "octopusdeploy_tag.test"

	config := func(color string, sortOrder string) string {
		return fmt.Sprintf(`
resource "octopusdeploy_tag_set" "%[1]s" { name = "%[1]s" }
resource "octopusdeploy_tag" "first" {
  name       = "first"
  color      = "#111111"
  tag_set_id = octopusdeploy_tag_set.%[1]s.id
}
resource "octopusdeploy_tag" "test" {
  name       = "second"
  color      = "%[2]s"
  tag_set_id = octopusdeploy_tag_set.%[1]s.id
  %[3]s

  # Octopus assigns the position, so this tag has to be created after the first.
  depends_on = [octopusdeploy_tag.first]
}`, name, color, sortOrder)
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccTagDestroy,
		Steps: []resource.TestStep{
			// Both tags omit sort_order: the second is assigned its position.
			{
				Config: config("#222222", ""),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "sort_order", "1"),
					testAccCheckTagInOctopus(resourceName, "second", "#222222", "1"),
				),
			},
			// An explicit 0 for the second tag would be rewritten to its position.
			{
				Config:      config("#333333", "sort_order = 0"),
				ExpectError: regexp.MustCompile(`sort_order 0 would be reassigned`),
			},
			{
				Config: config("#444444", ""),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "sort_order", "1"),
					testAccCheckTagInOctopus(resourceName, "second", "#444444", "1"),
				),
			},
		},
	})
}

func TestAccTagAdversarialFreeTextTransfer(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(16, acctest.CharSetAlpha)
	config := func(destination string) string {
		return fmt.Sprintf(`
resource "octopusdeploy_tag_set" "source" { name = "%[1]s" }
resource "octopusdeploy_tag_set" "free" {
  name = "%[1]sfree"
  type = "FreeText"
}
resource "octopusdeploy_tag" "test" {
  name       = "moveme"
  color      = "#112233"
  tag_set_id = octopusdeploy_tag_set.%[2]s.id
}`, name, destination)
	}
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccTagDestroy,
		Steps: []resource.TestStep{
			{Config: config("source")},
			{
				Config:      config("free"),
				ExpectError: regexp.MustCompile(`destination tag set is FreeText`),
			},
			// The refused move must not have removed the tag from its source:
			// re-applying the source configuration is an empty plan.
			{
				Config: config("source"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
			},
		},
	})
}

func TestAccTagAdversarialCompositeImport(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(16, acctest.CharSetAlpha)
	resourceName := "octopusdeploy_tag." + name
	var tagID string

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccTagDestroy,
		Steps: []resource.TestStep{
			{
				Config: testTagConfig(name, name, "#112233"),
				Check: resource.TestCheckResourceAttrWith(resourceName, "id", func(value string) error {
					tagID = value
					return nil
				}),
			},
			{
				ResourceName:      resourceName,
				ImportState:       true,
				ImportStateVerify: true,
				ImportStateIdFunc: func(s *terraform.State) (string, error) {
					return "Spaces-1:" + tagID, nil
				},
			},
			{
				ResourceName:      resourceName,
				ImportState:       true,
				ImportStateVerify: true,
				ImportStateIdFunc: func(s *terraform.State) (string, error) {
					return tagID, nil
				},
			},
		},
	})
}
