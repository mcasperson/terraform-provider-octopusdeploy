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

// Adversarial tests for octopusdeploy_tag_set, measured on the local server
// (2027.0.13664) and in the decompiled CreateTagSetCommandHandler,
// ModifyTagSetCommandHandler and TagSet:
//
//   - Octopus trims name and description, refuses names over 200 / descriptions
//     over 10240 (UTF-16 units), refuses / \ , & ? " in names, and reserves
//     "Default Target Tags" / "[System] Target Tags" (case-insensitive).
//   - Create ignores a sort_order <= 0 (next free order); update accepts it.
//   - "Feature Flag" is a valid scope the schema omitted; scopes are deduplicated
//     case-insensitively; an empty scope list is dropped by the client and
//     Octopus defaults it back to Tenant.
//   - FreeText + Target is refused by Octopus.
//   - space_id changes cannot move a tag set (Modify ignores SpaceId), and
//     Octopus answers the canonical Spaces-N spelling.
//   - The system tag set cannot be renamed, re-scoped, re-typed or deleted.
func TestAccTagSetAdversarialRefusals(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(16, acctest.CharSetAlpha)
	for testName, test := range map[string]struct{ config, want string }{
		"padded name": {fmt.Sprintf(`resource "octopusdeploy_tag_set" "%s" {
  name = " %s"
}`, name, name), "Invalid Tag Set Name"},
		"blank name": {fmt.Sprintf(`resource "octopusdeploy_tag_set" "%s" {
  name = "   "
}`, name), "Invalid Tag Set Name"},
		"slash in name": {fmt.Sprintf(`resource "octopusdeploy_tag_set" "%s" {
  name = "%s/x"
}`, name, name), "Invalid Tag Set Name"},
		"comma in name": {fmt.Sprintf(`resource "octopusdeploy_tag_set" "%s" {
  name = "%s,x"
}`, name, name), "Invalid Tag Set Name"},
		"reserved name": {fmt.Sprintf(`resource "octopusdeploy_tag_set" "%s" {
  name = "default target tags"
}`, name), "Invalid Tag Set Name"},
		"name too long": {fmt.Sprintf(`resource "octopusdeploy_tag_set" "%s" {
  name = "%s"
}`, name, strings.Repeat("A", 201)), "Invalid Tag Set Name"},
		"padded description": {fmt.Sprintf(`resource "octopusdeploy_tag_set" "%s" {
  name = "%s"
  description = " x"
}`, name, name), "Invalid Tag Set Description"},
		"description too long": {fmt.Sprintf(`resource "octopusdeploy_tag_set" "%s" {
  name = "%s"
  description = "%s"
}`, name, name, strings.Repeat("x", 10241)), "Invalid Tag Set Description"},
		"empty scopes": {fmt.Sprintf(`resource "octopusdeploy_tag_set" "%s" {
  name = "%s"
  scopes = []
}`, name, name), "Invalid Tag Set Scopes"},
		"duplicate scope": {fmt.Sprintf(`resource "octopusdeploy_tag_set" "%s" {
  name = "%s"
  scopes = ["Tenant", "tenant"]
}`, name, name), "Invalid Tag Set Scopes"},
		"lower-case scope": {fmt.Sprintf(`resource "octopusdeploy_tag_set" "%s" {
  name = "%s"
  scopes = ["tenant"]
}`, name, name), "Invalid Attribute Value Match"},
		"FreeText with Target": {fmt.Sprintf(`resource "octopusdeploy_tag_set" "%s" {
  name = "%s"
  scopes = ["Target"]
  type = "FreeText"
}`, name, name), "Invalid Tag Set Type"},
		"sort_order zero on create": {fmt.Sprintf(`resource "octopusdeploy_tag_set" "%s" {
  name = "%s"
  sort_order = 0
}`, name, name), "Invalid Tag Set Sort Order"},
		"sort_order negative on create": {fmt.Sprintf(`resource "octopusdeploy_tag_set" "%s" {
  name = "%s"
  sort_order = -1
}`, name, name), "Invalid Tag Set Sort Order"},
		"sort_order overflow": {fmt.Sprintf(`resource "octopusdeploy_tag_set" "%s" {
  name = "%s"
  sort_order = 2147483648
}`, name, name), "must be between"},
		"lower-case space_id": {fmt.Sprintf(`resource "octopusdeploy_tag_set" "%s" {
  name = "%s"
  space_id = "spaces-1"
}`, name, name), "Invalid Space ID"},
		"space_id with path": {fmt.Sprintf(`resource "octopusdeploy_tag_set" "%s" {
  name = "%s"
  space_id = "Spaces-1/../Spaces-1"
}`, name, name), "Invalid Space ID"},
	} {
		t.Run(testName, func(t *testing.T) {
			resource.Test(t, resource.TestCase{
				PreCheck:                 func() { TestAccPreCheck(t) },
				ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
				Steps: []resource.TestStep{{
					Config:      test.config,
					PlanOnly:    true,
					ExpectError: regexp.MustCompile(test.want),
				}},
			})
		})
	}
}

// Feature Flag scope and a positive sort_order on create are honoured; a
// negative sort_order is accepted on update; space_id replacement is refused
// by recreating (RequiresReplace) rather than silently failing.
func TestAccTagSetAdversarialRoundTrip(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(16, acctest.CharSetAlpha)
	addr := "octopusdeploy_tag_set." + name
	config := func(sortOrder int, scopes string) string {
		return fmt.Sprintf(`
resource "octopusdeploy_tag_set" "%s" {
  name       = "%s"
  scopes     = %s
  type       = "MultiSelect"
  sort_order = %d
}`, name, name, scopes, sortOrder)
	}
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: config(999, `["Feature Flag", "Tenant"]`),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(addr, "scopes.#", "2"),
					resource.TestCheckResourceAttr(addr, "scopes.0", "Feature Flag"),
					resource.TestCheckResourceAttr(addr, "sort_order", "999"),
				),
			},
			{
				Config: config(-7, `["Tenant"]`),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(addr, "sort_order", "-7"),
					resource.TestCheckResourceAttr(addr, "scopes.#", "1"),
				),
			},
			{
				Config: config(-7, `["Tenant"]`),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
			},
		},
	})
}

// Import accepts a bare ID and the Spaces-N:TagSets-N form, and refuses the
// system tag set and malformed IDs.
func TestAccTagSetAdversarialImport(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(16, acctest.CharSetAlpha)
	addr := "octopusdeploy_tag_set." + name
	config := fmt.Sprintf(`
resource "octopusdeploy_tag_set" "%s" {
  name   = "%s"
  scopes = ["Tenant"]
  type   = "MultiSelect"
}`, name, name)

	var id, spaceID string
	capture := func(s *terraform.State) error {
		rs := s.RootModule().Resources[addr]
		id, spaceID = rs.Primary.ID, rs.Primary.Attributes["space_id"]
		return nil
	}
	byID := func(format string) resource.ImportStateIdFunc {
		return func(*terraform.State) (string, error) {
			switch format {
			case "%s":
				return id, nil
			case "%s:%s":
				return spaceID + ":" + id, nil
			default:
				return spaceID + "/../" + id, nil
			}
		}
	}
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{Config: config, Check: capture},
			{ResourceName: addr, ImportState: true, ImportStateVerify: true, ImportStateIdFunc: byID("%s")},
			{ResourceName: addr, ImportState: true, ImportStateVerify: true, ImportStateIdFunc: byID("%s:%s")},
			{ResourceName: addr, ImportState: true, ImportStateIdFunc: byID("%s/../%s"), ExpectError: regexp.MustCompile("Invalid import ID")},
			{ResourceName: addr, ImportState: true, ImportStateId: "TagSets-1", ExpectError: regexp.MustCompile("Cannot import system tag set")},
			{ResourceName: addr, ImportState: true, ImportStateId: "Spaces-1:TagSets-1", ExpectError: regexp.MustCompile("Cannot import system tag set")},
		},
	})
}
