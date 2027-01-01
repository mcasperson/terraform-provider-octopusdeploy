package octopusdeploy_framework

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

// Octopus trims names, refuses blank names, names over 200 characters and the reserved name
// "all" (Team.ChangeName); the provider refuses all of these at plan instead of storing a
// trimmed name and failing with an inconsistent result after apply.
func TestAccOctopusDeployTeamAdversarialNameValidation(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, pattern string }{
		{"  padded  ", "Padded Team Name"},
		{"   ", "Blank Team Name"},
		{"all", "Reserved Team Name"},
		{"ALL", "Reserved Team Name"},
		{strings.Repeat("x", 201), "Team Name Too Long"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			resource.Test(t, resource.TestCase{
				PreCheck:                 func() { TestAccPreCheck(t) },
				ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
				Steps: []resource.TestStep{{
					Config:      testAccTeamWithUsers(tc.name, "", ""),
					PlanOnly:    true,
					ExpectError: regexp.MustCompile(tc.pattern),
				}},
			})
		})
	}
}

// Octopus trims descriptions and refuses one over 10240 characters (Team.ChangeDescription).
func TestAccOctopusDeployTeamAdversarialDescriptionValidation(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ desc, pattern string }{
		{" padded ", "Padded Team Description"},
		{strings.Repeat("d", 10241), "Team Description Too Long"},
	} {
		t.Run(tc.pattern, func(t *testing.T) {
			resource.Test(t, resource.TestCase{
				PreCheck:                 func() { TestAccPreCheck(t) },
				ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
				Steps: []resource.TestStep{{
					Config:      testAccTeamWithUsers("desc-probe", tc.desc, ""),
					PlanOnly:    true,
					ExpectError: regexp.MustCompile(tc.pattern),
				}},
			})
		})
	}
}

// The can_be_* flags are derived by Octopus from the team type and ignored on write, so an
// explicit false used to be stored in state while Octopus reported true.
func TestAccOctopusDeployTeamAdversarialDerivedFlagRefused(t *testing.T) {
	t.Parallel()
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{{
			Config: fmt.Sprintf(`resource "octopusdeploy_team" "team" {
				name           = "flag-probe"
				can_be_deleted = false
			}`),
			PlanOnly:    true,
			ExpectError: regexp.MustCompile("Server-Derived Team Flag"),
		}},
	})
}

// A blank member is refused by Octopus at apply; refuse it at plan instead.
func TestAccOctopusDeployTeamAdversarialBlankUser(t *testing.T) {
	t.Parallel()
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{{
			Config:      testAccTeamWithUsers("blank-user", "", `users = [""]`),
			PlanOnly:    true,
			ExpectError: regexp.MustCompile("Blank Set Element"),
		}},
	})
}

// An unknown user ID is only discoverable by asking Octopus, so it fails at apply.
func TestAccOctopusDeployTeamAdversarialUnknownUser(t *testing.T) {
	t.Parallel()
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{{
			Config:      testAccTeamWithUsers("unknown-user", "", `users = ["Users-999999999"]`),
			ExpectError: regexp.MustCompile("Error creating team"),
		}},
	})
}

// ModifyTeamCommandHandler never changes SpaceId, so a space change must replace the team
// instead of answering 200 and keeping the old space.
func TestAccOctopusDeployTeamAdversarialSpaceChangeReplaces(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	space := NewTestSpace(t)
	space2 := NewTestSpace(t)
	resource.Test(t, resource.TestCase{
		CheckDestroy:             testAccTeamCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{Config: testAccTeamBasic("team", name, "d", space.ID)},
			{
				Config:           testAccTeamBasic("team", name, "d", space2.ID),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction("octopusdeploy_team.team", plancheck.ResourceActionReplace)}},
			},
		},
	})
}

// Omitting external_security_group used to clear groups added outside Terraform, because the
// update sent an empty collection. Groups added out-of-band must survive an unrelated update.
func TestAccOctopusDeployTeamAdversarialOmittedSecurityGroupsKept(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	prefix := "octopusdeploy_team.team"
	var teamID string
	resource.Test(t, resource.TestCase{
		CheckDestroy:             testAccTeamCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccTeamWithUsers(name, "before", ""),
				Check: func(s *terraform.State) error {
					teamID = s.RootModule().Resources[prefix].Primary.ID
					return nil
				},
			},
			{
				PreConfig: func() { testAccSetTeamSecurityGroups(t, teamID, "adv-grp", "Adv Grp") },
				Config:    testAccTeamWithUsers(name, "after", ""),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(prefix, "description", "after"),
					testAccCheckTeamSecurityGroups(prefix, "adv-grp"),
				),
			},
		},
	})
}

func testAccSetTeamSecurityGroups(t *testing.T, teamID, groupID, displayName string) {
	t.Helper()
	team, err := octoClient.Teams.GetByID(teamID)
	if err != nil {
		t.Fatalf("read team %s: %s", teamID, err)
	}
	team.ExternalSecurityGroups = append(team.ExternalSecurityGroups, core.NamedReferenceItem{
		ID:               groupID,
		DisplayName:      displayName,
		DisplayIDAndName: true,
	})
	if _, err := octoClient.Teams.Update(team); err != nil {
		t.Fatalf("set security groups on team %s: %s", teamID, err)
	}
}

func testAccCheckTeamSecurityGroups(prefix, groupID string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		team, err := octoClient.Teams.GetByID(s.RootModule().Resources[prefix].Primary.ID)
		if err != nil {
			return err
		}
		for _, g := range team.ExternalSecurityGroups {
			if g.ID == groupID {
				return nil
			}
		}
		return fmt.Errorf("expected security group %s on team, got %+v", groupID, team.ExternalSecurityGroups)
	}
}

// Destroying a team already deleted in Octopus answered 404 and failed; it must be idempotent.
func TestAccOctopusDeployTeamAdversarialDestroyAlreadyDeleted(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	var teamID string
	resource.Test(t, resource.TestCase{
		CheckDestroy:             testAccTeamCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccTeamWithUsers(name, "", ""),
				Check: func(s *terraform.State) error {
					teamID = s.RootModule().Resources["octopusdeploy_team.team"].Primary.ID
					return nil
				},
			},
			{
				PreConfig: func() {
					if err := octoClient.Teams.DeleteByID(teamID); err != nil {
						t.Fatalf("delete team out-of-band: %s", err)
					}
				},
				Config: `terraform {}`,
			},
		},
	})
}
