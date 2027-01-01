package octopusdeploy_framework

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestAccOctopusDeploySpace_AdversarialInvalidValues(t *testing.T) {
	t.Parallel()
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	mk := func(attrs string) string {
		return fmt.Sprintf("resource \"octopusdeploy_space\" \"%s\" {\n%s\n}", localName, attrs)
	}
	cases := map[string]struct {
		config string
		err    string
	}{
		"name too long": {
			mk(fmt.Sprintf("\tname = %q\n\tslug = \"adv-name-long\"\n\tspace_managers_teams = [\"teams-managers\"]", strings.Repeat("x", 51))),
			`Invalid Attribute Value`,
		},
		"name whitespace only": {
			mk("\tname = \"   \"\n\tslug = \"adv-name-ws\"\n\tspace_managers_teams = [\"teams-managers\"]"),
			`Blank Space Name`,
		},
		"slug too long": {
			mk(fmt.Sprintf("\tname = \"adv-slug-long\"\n\tslug = %q\n\tspace_managers_teams = [\"teams-managers\"]", strings.Repeat("x", 51))),
			`Invalid Attribute Value`,
		},
		"slug uppercase": {
			mk("\tname = \"adv-slug-upper\"\n\tslug = \"UPPER\"\n\tspace_managers_teams = [\"teams-managers\"]"),
			`Invalid Attribute Value`,
		},
		"padded description": {
			mk("\tname = \"adv-desc-padded\"\n\tslug = \"adv-desc-padded\"\n\tdescription = \"  padded  \"\n\tspace_managers_teams = [\"teams-managers\"]"),
			`Padded Space Description`,
		},
		"blank manager team": {
			mk("\tname = \"adv-mgr-blank\"\n\tslug = \"adv-mgr-blank\"\n\tspace_managers_teams = [\"\"]"),
			`invalid space manager team`,
		},
		"bogus manager team": {
			mk("\tname = \"adv-mgr-bogus\"\n\tslug = \"adv-mgr-bogus\"\n\tspace_managers_teams = [\"bogus\"]"),
			`invalid space manager team`,
		},
		"blank manager member": {
			mk("\tname = \"adv-mgr-member\"\n\tslug = \"adv-mgr-member\"\n\tspace_managers_teams = [\"teams-managers\"]\n\tspace_managers_team_members = [\"\"]"),
			`invalid space manager member`,
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			resource.Test(t, resource.TestCase{
				ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
				PreCheck:                 func() { TestAccPreCheck(t) },
				Steps: []resource.TestStep{
					{Config: c.config, ExpectError: regexp.MustCompile(regexp.QuoteMeta(c.err))},
				},
			})
		})
	}
}

func TestAccOctopusDeploySpace_AdversarialNoManagers(t *testing.T) {
	t.Parallel()
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		PreCheck:                 func() { TestAccPreCheck(t) },
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`resource "octopusdeploy_space" "%s" {
					name = "No Managers"
					slug = "no-managers-%s"
				}`, localName, localName),
				ExpectError: regexp.MustCompile(`space requires at least one manager`),
			},
		},
	})
}

func TestAccOctopusDeploySpace_AdversarialMembersOnly(t *testing.T) {
	t.Parallel()
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	prefix := "octopusdeploy_space." + localName
	resource.Test(t, resource.TestCase{
		CheckDestroy:             testSpaceCheckDestroy,
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		PreCheck:                 func() { TestAccPreCheck(t) },
		Steps: []resource.TestStep{
			{
				Check: resource.ComposeTestCheckFunc(
					testSpaceExists(prefix),
					resource.TestCheckResourceAttr(prefix, "space_managers_teams.#", "0"),
					resource.TestCheckResourceAttr(prefix, "space_managers_team_members.#", "1"),
				),
				Config: fmt.Sprintf(`resource "octopusdeploy_space" "%s" {
					name = "Members Only"
					slug = "members-only-%s"
					space_managers_team_members = ["Users-1"]
				}`, localName, localName),
			},
		},
	})
}

func TestAccOctopusDeploySpace_AdversarialIsDefault(t *testing.T) {
	t.Parallel()
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		PreCheck:                 func() { TestAccPreCheck(t) },
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`resource "octopusdeploy_space" "%s" {
					name = "Second Default"
					slug = "second-default-%s"
					is_default = true
					space_managers_teams = ["teams-managers"]
				}`, localName, localName),
				ExpectError: regexp.MustCompile(`more than one default space`),
			},
		},
	})
}
