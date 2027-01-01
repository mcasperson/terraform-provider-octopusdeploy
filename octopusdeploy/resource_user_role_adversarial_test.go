package octopusdeploy

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/acctest"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/resource"
)

// Octopus adds the View permission implied by an Edit/Delete grant and stores
// permission names in canonical case. The plan must show the implied grants
// (and canonical case), otherwise every plan diffs.
func TestAccUserRoleAdversarialImpliedViewPermissions(t *testing.T) {
	t.Parallel()
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	name := acctest.RandStringFromCharSet(16, acctest.CharSetAlpha)
	config := fmt.Sprintf(`resource "octopusdeploy_user_role" "%s" {
		name                       = "%s"
		granted_space_permissions  = ["projectdelete", "DeploymentCreate"]
		granted_system_permissions = ["spaceDelete"]
	}`, localName, name)

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testAccUserRoleCheckDestroy,
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: config,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("octopusdeploy_user_role."+localName, "granted_space_permissions.#", "3"),
					resource.TestCheckTypeSetElemAttr("octopusdeploy_user_role."+localName, "granted_space_permissions.*", "ProjectView"),
					resource.TestCheckTypeSetElemAttr("octopusdeploy_user_role."+localName, "granted_space_permissions.*", "ProjectDelete"),
					resource.TestCheckTypeSetElemAttr("octopusdeploy_user_role."+localName, "granted_system_permissions.*", "SpaceView"),
					resource.TestCheckTypeSetElemAttr("octopusdeploy_user_role."+localName, "granted_system_permissions.*", "SpaceDelete"),
					resource.TestCheckResourceAttr("octopusdeploy_user_role."+localName, "can_be_deleted", "true"),
					resource.TestCheckResourceAttr("octopusdeploy_user_role."+localName, "supported_restrictions.#", "0"),
				),
			},
			// Identical config must plan no changes: implied/canonicalised
			// permissions are already in the plan.
			{Config: config},
		},
	})
}

// Unknown, wrong-scope and blank permission names are refused at plan time
// instead of failing (or, for a case variant, silently normalising) at apply.
func TestAccUserRoleAdversarialPermissionValidation(t *testing.T) {
	t.Parallel()
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	name := acctest.RandStringFromCharSet(16, acctest.CharSetAlpha)
	mk := func(space, system string) string {
		return fmt.Sprintf(`resource "octopusdeploy_user_role" "%s" {
			name                       = "%s"
			granted_space_permissions  = %s
			granted_system_permissions = %s
		}`, localName, name, space, system)
	}
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{Config: mk(`["NotAPermission"]`, `[]`), ExpectError: regexp.MustCompile(`not a known Octopus permission`)},
			{Config: mk(`["SpaceCreate"]`, `[]`), ExpectError: regexp.MustCompile(`system-only permission`)},
			{Config: mk(`[]`, `["DeploymentView"]`), ExpectError: regexp.MustCompile(`space-only permission`)},
			{Config: mk(`[""]`, `[]`), ExpectError: regexp.MustCompile(`not a known Octopus permission`)},
		},
	})
}

// Names Octopus rejects (or rejects with a 500) are refused at plan time.
func TestAccUserRoleAdversarialNameValidation(t *testing.T) {
	t.Parallel()
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	mk := func(name string) string {
		return fmt.Sprintf("resource \"octopusdeploy_user_role\" \"%s\" {\n\tname = %q\n}", localName, name)
	}
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{Config: mk(strings.Repeat("x", 201)), ExpectError: regexp.MustCompile(`at most 200 characters`)},
			{Config: mk("all"), ExpectError: regexp.MustCompile(`reserved`)},
			{Config: mk("ALL"), ExpectError: regexp.MustCompile(`reserved`)},
			{Config: mk("   "), ExpectError: regexp.MustCompile(`must not be empty`)},
		},
	})
}

// Octopus trims descriptions on save; a padded description must converge,
// and an over-long one is refused at plan.
func TestAccUserRoleAdversarialDescription(t *testing.T) {
	t.Parallel()
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	name := acctest.RandStringFromCharSet(16, acctest.CharSetAlpha)
	config := fmt.Sprintf(`resource "octopusdeploy_user_role" "%s" {
		name        = "%s"
		description = "  padded description  "
	}`, localName, name)
	resource.Test(t, resource.TestCase{
		CheckDestroy:             testAccUserRoleCheckDestroy,
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{Config: config, Check: resource.TestCheckResourceAttr("octopusdeploy_user_role."+localName, "description", "padded description")},
			{Config: config},
		},
	})
}

func TestAccUserRoleAdversarialDescriptionTooLong(t *testing.T) {
	t.Parallel()
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	name := acctest.RandStringFromCharSet(16, acctest.CharSetAlpha)
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{Config: fmt.Sprintf(`resource "octopusdeploy_user_role" "%s" {
				name        = "%s"
				description = "%s"
			}`, localName, name, strings.Repeat("y", 10241)), ExpectError: regexp.MustCompile(`at most 10240 characters`)},
		},
	})
}

// Removing every permission in the configuration removes them in Octopus,
// and an imported role reads back without perpetual diffs.
func TestAccUserRoleAdversarialUpdateAndImport(t *testing.T) {
	t.Parallel()
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	name := acctest.RandStringFromCharSet(16, acctest.CharSetAlpha)
	withPerms := fmt.Sprintf(`resource "octopusdeploy_user_role" "%s" {
		name                       = "%s"
		granted_space_permissions  = ["DeploymentView"]
		granted_system_permissions = ["SpaceView"]
	}`, localName, name)
	// Clearing requires explicit empty sets: the attributes are
	// Optional+Computed, so omitting them keeps the stored grants.
	withoutPerms := fmt.Sprintf(`resource "octopusdeploy_user_role" "%s" {
		name                       = "%s"
		granted_space_permissions  = []
		granted_system_permissions = []
	}`, localName, name)

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testAccUserRoleCheckDestroy,
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{Config: withPerms},
			{Config: withoutPerms, Check: resource.ComposeTestCheckFunc(
				resource.TestCheckResourceAttr("octopusdeploy_user_role."+localName, "granted_space_permissions.#", "0"),
				resource.TestCheckResourceAttr("octopusdeploy_user_role."+localName, "granted_system_permissions.#", "0"),
			)},
			{Config: withoutPerms},
			{ResourceName: "octopusdeploy_user_role." + localName, ImportState: true, ImportStateVerify: true},
		},
	})
}

// A duplicate name (case-insensitively) is refused by Octopus; the error
// surfaces and no second role is created.
func TestAccUserRoleAdversarialDuplicateName(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(16, acctest.CharSetAlpha)
	resource.Test(t, resource.TestCase{
		CheckDestroy:             testAccUserRoleCheckDestroy,
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{Config: testUserRoleMinimum("first", name)},
			{Config: testUserRoleMinimum("first", name) + "\n" + testUserRoleMinimum("second", strings.ToUpper(name)),
				ExpectError: regexp.MustCompile(`already exists|already|duplicate`)},
		},
	})
}

func TestUserRoleCanonicalPermissionsUnit(t *testing.T) {
	got := canonicalUserRolePermissions([]string{"projectdelete", "ProjectDelete", "VariableEditUnscoped", "bogus"})
	want := []string{"ProjectDelete", "ProjectView", "VariableEditUnscoped", "VariableViewUnscoped"}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("canonicalUserRolePermissions = %v, want %v", got, want)
	}
}
