package octopusdeploy_framework

import (
	"fmt"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

func TestAccDataSourceDeploymentTargetTags(t *testing.T) {
	parallelExclusive(t, "deployment_target_tag")
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	tag := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	tagResourceName := fmt.Sprintf("octopusdeploy_deployment_target_tag.%s", localName)
	nameAttribute := fmt.Sprintf("data.octopusdeploy_deployment_target_tags.%s_name", localName)
	partialAttribute := fmt.Sprintf("data.octopusdeploy_deployment_target_tags.%s_partial", localName)
	idsAttribute := fmt.Sprintf("data.octopusdeploy_deployment_target_tags.%s_ids", localName)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			// The data source reads the tag by its exact name.
			{
				Config: testAccDeploymentTargetTagConfig(localName, tag) +
					testAccDataSourceDeploymentTargetTagsByNameConfig(localName, tag),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDataSourceDeploymentTargetTagsID(nameAttribute),
					resource.TestCheckResourceAttr(nameAttribute, "deployment_target_tags.#", "1"),
					resource.TestCheckResourceAttrPair(nameAttribute, "deployment_target_tags.0.id", tagResourceName, "id"),
					resource.TestCheckResourceAttrPair(nameAttribute, "deployment_target_tags.0.tag", tagResourceName, "tag"),
					resource.TestCheckResourceAttrPair(nameAttribute, "deployment_target_tags.0.space_id", tagResourceName, "space_id"),
				),
			},
			// A partial name that matches nothing returns no tags.
			{
				Config: testAccDeploymentTargetTagConfig(localName, tag) +
					testAccDataSourceDeploymentTargetTagsByPartialNameConfig(localName, tag+"-no-such-suffix"),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDataSourceDeploymentTargetTagsID(partialAttribute),
					resource.TestCheckResourceAttr(partialAttribute, "deployment_target_tags.#", "0"),
				),
			},
			// Octopus stores tags case-insensitively, so both the exact name and
			// the partial name match regardless of case, and ids address a tag
			// directly.
			{
				Config: testAccDeploymentTargetTagConfig(localName, tag) +
					testAccDataSourceDeploymentTargetTagsByNameConfig(localName, strings.ToUpper(tag)) +
					testAccDataSourceDeploymentTargetTagsByPartialNameConfig(localName, strings.ToUpper(tag)) +
					testAccDataSourceDeploymentTargetTagsByIDConfig(localName),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(nameAttribute, "deployment_target_tags.#", "1"),
					resource.TestCheckResourceAttrPair(nameAttribute, "deployment_target_tags.0.tag", tagResourceName, "tag"),
					resource.TestCheckResourceAttr(partialAttribute, "deployment_target_tags.#", "1"),
					resource.TestCheckResourceAttrPair(partialAttribute, "deployment_target_tags.0.tag", tagResourceName, "tag"),
					resource.TestCheckResourceAttr(idsAttribute, "deployment_target_tags.#", "1"),
					resource.TestCheckResourceAttrPair(idsAttribute, "deployment_target_tags.0.id", tagResourceName, "id"),
				),
			},
		},
	})
}

func testAccCheckDataSourceDeploymentTargetTagsID(name string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[name]
		if !ok {
			return fmt.Errorf("cannot find deployment target tags data source: %s", name)
		}

		if rs.Primary.ID == "" {
			return fmt.Errorf("deployment target tags data source ID not set")
		}

		return nil
	}
}

func testAccDataSourceDeploymentTargetTagsByNameConfig(localName string, name string) string {
	return fmt.Sprintf(`
data "octopusdeploy_deployment_target_tags" "%[1]s_name" {
  name       = "%[2]s"
  depends_on = [octopusdeploy_deployment_target_tag.%[1]s]
}
`, localName, name)
}

func testAccDataSourceDeploymentTargetTagsByPartialNameConfig(localName string, partialName string) string {
	return fmt.Sprintf(`
data "octopusdeploy_deployment_target_tags" "%[1]s_partial" {
  partial_name = "%[2]s"
  depends_on   = [octopusdeploy_deployment_target_tag.%[1]s]
}
`, localName, partialName)
}

func testAccDataSourceDeploymentTargetTagsByIDConfig(localName string) string {
	return fmt.Sprintf(`
data "octopusdeploy_deployment_target_tags" "%[1]s_ids" {
  ids        = [octopusdeploy_deployment_target_tag.%[1]s.id]
  depends_on = [octopusdeploy_deployment_target_tag.%[1]s]
}
`, localName)
}
