package octopusdeploy_framework

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

func TestAccLibraryVariableSetAdversarialRefusals(t *testing.T) {
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	good := fmt.Sprintf(`resource "octopusdeploy_library_variable_set" "%s" {
		name = "%s"
	}`, localName, name)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{Config: good},
			// Octopus trims the name on write, so a padded name never converges.
			{Config: fmt.Sprintf(`resource "octopusdeploy_library_variable_set" "%s" {
				name = "  %s  "
			}`, localName, name), ExpectError: regexp.MustCompile("Invalid Library Variable Set Name")},
			{Config: fmt.Sprintf(`resource "octopusdeploy_library_variable_set" "%s" {
				name = "%s"
				description = " padded "
			}`, localName, name), ExpectError: regexp.MustCompile("Invalid Library Variable Set Description")},
			{Config: fmt.Sprintf(`resource "octopusdeploy_library_variable_set" "%s" {
				name = "%s"
				space_id = ""
			}`, localName, name), ExpectError: regexp.MustCompile("Invalid Space ID")},
			// Duplicate template names are refused by Octopus only at apply time.
			{Config: fmt.Sprintf(`resource "octopusdeploy_library_variable_set" "%s" {
				name = "%s"
				template { name = "T1" }
				template { name = "T1" }
			}`, localName, name), ExpectError: regexp.MustCompile("Duplicate Template Name")},
			{Config: fmt.Sprintf(`resource "octopusdeploy_library_variable_set" "%s" {
				name = "%s"
				template { name = "  " }
			}`, localName, name), ExpectError: regexp.MustCompile("Invalid Template Name")},
			{Config: fmt.Sprintf(`resource "octopusdeploy_library_variable_set" "%s" {
				name = "%s"
				template { name = " T1 " }
			}`, localName, name), ExpectError: regexp.MustCompile("Invalid Template Name")},
			{Config: good},
		},
	})
}

func TestAccLibraryVariableSetAdversarialImport(t *testing.T) {
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	prefix := "octopusdeploy_library_variable_set." + localName

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{Config: testLibraryVariableSetBasic(localName, name)},
			{
				ResourceName: prefix,
				ImportState:  true,
				ImportStateIdFunc: func(s *terraform.State) (string, error) {
					// The composite form records the space, so Read finds the set
					// even when the provider default space differs.
					return "Spaces-1:" + s.RootModule().Resources[prefix].Primary.ID, nil
				},
				ImportStateVerify: true,
			},
		},
	})
}
