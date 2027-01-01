package octopusdeploy_framework

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

// Octopus stores TeamId/UserRoleId and the scope IDs exactly as written and
// only fails padded, blank or wrong-kind IDs at apply (a TeamId of "users-1"
// is accepted verbatim). Shape them at plan instead.
func TestAccScopedUserRoleAdversarialPlanRefusals(t *testing.T) {
	t.Parallel()
	space := NewTestSpace(t)
	cases := map[string]struct{ cfg, expect string }{
		"team id that is a user": {fmt.Sprintf(`resource "octopusdeploy_scoped_user_role" "x" {
  space_id = "%s"
  team_id = "Users-1"
  user_role_id = "userroles-environmentviewer"
}`, space.ID), "must be the ID of a team"},
		"padded team id": {fmt.Sprintf(`resource "octopusdeploy_scoped_user_role" "x" {
  space_id = "%s"
  team_id = " teams-everyone "
  user_role_id = "userroles-environmentviewer"
}`, space.ID), "must be the ID of a team"},
		"blank team id": {fmt.Sprintf(`resource "octopusdeploy_scoped_user_role" "x" {
  space_id = "%s"
  team_id = " "
  user_role_id = "userroles-environmentviewer"
}`, space.ID), "must be the ID of a team"},
		"user role id that is a team": {fmt.Sprintf(`resource "octopusdeploy_scoped_user_role" "x" {
  space_id = "%s"
  team_id = "teams-everyone"
  user_role_id = "teams-everyone"
}`, space.ID), "must be the ID of a user role"},
		"lowercase space id": {`resource "octopusdeploy_scoped_user_role" "x" {
  space_id = "spaces-1"
  team_id = "teams-everyone"
  user_role_id = "userroles-environmentviewer"
}`, "must be the ID of a space"},
		"scope id of the wrong kind": {fmt.Sprintf(`resource "octopusdeploy_scoped_user_role" "x" {
  space_id = "%s"
  team_id = "teams-everyone"
  user_role_id = "userroles-environmentviewer"
  environment_ids = ["Projects-1"]
}`, space.ID), "must be the ID of an"},
		"blank scope id": {fmt.Sprintf(`resource "octopusdeploy_scoped_user_role" "x" {
  space_id = "%s"
  team_id = "teams-everyone"
  user_role_id = "userroles-environmentviewer"
  tenant_ids = [""]
}`, space.ID), "must be the ID of a tenant"},
	}
	for testName, tc := range cases {
		t.Run(testName, func(t *testing.T) {
			resource.Test(t, resource.TestCase{
				PreCheck:                 func() { TestAccPreCheck(t) },
				ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
				Steps: []resource.TestStep{{
					Config:      providerSpaceConfig(space.ID) + tc.cfg,
					PlanOnly:    true,
					ExpectError: regexp.MustCompile(regexp.QuoteMeta(tc.expect)),
				}},
			})
		})
	}
}

// A space-level role at the system level and a system-only role in a space
// are refused by Octopus at apply; the provider now refuses them before the
// write, naming the mismatch.
func TestAccScopedUserRoleAdversarialRoleLevelMismatch(t *testing.T) {
	t.Parallel()
	space := NewTestSpace(t)
	for testName, cfg := range map[string]string{
		"space-level role at system level": `resource "octopusdeploy_scoped_user_role" "x" {
  team_id = "teams-everyone"
  user_role_id = "userroles-environmentviewer"
}`,
		"system-only role in a space": fmt.Sprintf(`resource "octopusdeploy_scoped_user_role" "x" {
  space_id = "%s"
  team_id = "teams-everyone"
  user_role_id = "userroles-systemmanager"
}`, space.ID),
	} {
		t.Run(testName, func(t *testing.T) {
			resource.Test(t, resource.TestCase{
				PreCheck:                 func() { TestAccPreCheck(t) },
				ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
				Steps: []resource.TestStep{{
					Config:      providerSpaceConfig(space.ID) + cfg,
					ExpectError: regexp.MustCompile(`cannot`),
				}},
			})
		})
	}
}

// Changing space_id replaces the resource instead of failing on the update
// (Octopus resolves the space from SpaceId on update).
func TestAccScopedUserRoleAdversarialSpaceChangeReplaces(t *testing.T) {
	t.Parallel()
	space1 := NewTestSpace(t)
	space2 := NewTestSpace(t)
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	cfg := func(sp string) string {
		return providerSpaceConfig(sp) + fmt.Sprintf(`
resource "octopusdeploy_scoped_user_role" "%s" {
  space_id     = "%s"
  team_id      = "teams-everyone"
  user_role_id = "userroles-environmentviewer"
}`, localName, sp)
	}
	resource.Test(t, resource.TestCase{
		CheckDestroy:             testAccScopedUserRoleCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{Config: cfg(space1.ID), Check: resource.TestCheckResourceAttr("octopusdeploy_scoped_user_role."+localName, "space_id", space1.ID)},
			{Config: cfg(space2.ID), Check: resource.TestCheckResourceAttr("octopusdeploy_scoped_user_role."+localName, "space_id", space2.ID)},
		},
	})
}

// System-level scoped user roles can be updated (their SpaceId stays null).
func TestAccScopedUserRoleAdversarialSystemLevelUpdate(t *testing.T) {
	t.Parallel()
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	prefix := "octopusdeploy_scoped_user_role." + localName
	cfg := func(team string) string {
		return fmt.Sprintf(`
resource "octopusdeploy_scoped_user_role" "%s" {
  team_id      = "%s"
  user_role_id = "userroles-systemmanager"
}`, localName, team)
	}
	resource.Test(t, resource.TestCase{
		CheckDestroy:             testAccScopedUserRoleCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{Config: cfg("teams-managers"), Check: resource.TestCheckResourceAttr(prefix, "team_id", "teams-managers")},
			{Config: cfg("teams-everyone"), Check: resource.TestCheckResourceAttr(prefix, "team_id", "teams-everyone")},
		},
	})
}
