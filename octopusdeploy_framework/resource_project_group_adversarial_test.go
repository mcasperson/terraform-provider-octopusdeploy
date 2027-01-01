package octopusdeploy_framework

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

// TestAccOctopusDeployProjectGroupAdversarialRefusals covers values Octopus trims or refuses
// as it stores them, which must be refused while planning instead of at apply.
func TestAccOctopusDeployProjectGroupAdversarialRefusals(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name    string
		config  string
		pattern string
	}{
		{"padded name", `resource "octopusdeploy_project_group" "test" { name = "  Padded  " }`, `white space`},
		{"blank name", `resource "octopusdeploy_project_group" "test" { name = "   " }`, `blank`},
		{"reserved name", `resource "octopusdeploy_project_group" "test" { name = "ALL" }`, `"all"`},
		{"long name", fmt.Sprintf(`resource "octopusdeploy_project_group" "test" { name = %q }`, strings.Repeat("x", 201)), `200 characters`},
		{"padded description", "resource \"octopusdeploy_project_group\" \"test\" {\n  name = \"ok\"\n  description = \" padded \"\n}", `white space`},
		{"empty space_id", "resource \"octopusdeploy_project_group\" \"test\" {\n  name = \"ok\"\n  space_id = \"\"\n}", `space ID`},
		{"wrong-kind space_id", "resource \"octopusdeploy_project_group\" \"test\" {\n  name = \"ok\"\n  space_id = \"Projects-1\"\n}", `space ID`},
		{"uppercase slug", "resource \"octopusdeploy_project_group\" \"test\" {\n  name = \"ok\"\n  slug = \"Bad-Slug\"\n}", `lowercase`},
		{"padded slug", "resource \"octopusdeploy_project_group\" \"test\" {\n  name = \"ok\"\n  slug = \" padded \"\n}", `lowercase`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			resource.Test(t, resource.TestCase{
				PreCheck:                 func() { TestAccPreCheck(t) },
				ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
				Steps: []resource.TestStep{
					{Config: c.config, ExpectError: regexp.MustCompile(regexp.QuoteMeta(c.pattern))},
				},
			})
		})
	}
}

// TestAccOctopusDeployProjectGroupSpaceIDCaseKeepsConfiguredCase checks that a lower-case
// space_id is not rewritten to Octopus's canonical spelling in state, which would diff forever.
func TestAccOctopusDeployProjectGroupSpaceIDCaseKeepsConfiguredCase(t *testing.T) {
	t.Parallel()
	localName := "pgcase"
	name := "PGCaseGroup"
	config := fmt.Sprintf(`resource "octopusdeploy_project_group" "%s" {
		name     = %q
		space_id = "spaces-1"
	}`, localName, name)
	resource.Test(t, resource.TestCase{
		CheckDestroy:             testProjectGroupCheckDestroy,
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		PreCheck:                 func() { TestAccPreCheck(t) },
		Steps: []resource.TestStep{
			{
				Config: config,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("octopusdeploy_project_group."+localName, "space_id", "spaces-1"),
					resource.TestCheckResourceAttr("octopusdeploy_project_group."+localName, "name", name),
				),
			},
			{Config: config}, // second apply must be a no-op, not a perpetual diff
		},
	})
}
