package octopusdeploy_framework

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

func TestAccDataSourceAwsEcsClusterDeploymentTargets(t *testing.T) {
	t.Parallel()
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	name := acctest.RandStringFromCharSet(16, acctest.CharSetAlpha)
	targetResourceName := fmt.Sprintf("octopusdeploy_aws_ecs_cluster_deployment_target.%s", localName)
	nameAttribute := fmt.Sprintf("data.octopusdeploy_aws_ecs_cluster_deployment_targets.%s_name", localName)
	partialAttribute := fmt.Sprintf("data.octopusdeploy_aws_ecs_cluster_deployment_targets.%s_partial", localName)
	idsAttribute := fmt.Sprintf("data.octopusdeploy_aws_ecs_cluster_deployment_targets.%s_ids", localName)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			// The Octopus machines API matches the name filter exactly, so only
			// the target created by this configuration is returned.
			{
				Config: testAccAwsEcsClusterDeploymentTargetDataSourceConfig(localName, name) +
					testAccDataSourceAwsEcsClusterDeploymentTargetsByNameConfig(localName, name),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDataSourceAwsEcsClusterDeploymentTargetsID(nameAttribute),
					resource.TestCheckResourceAttr(nameAttribute, "aws_ecs_cluster_deployment_targets.#", "1"),
					resource.TestCheckResourceAttrPair(nameAttribute, "aws_ecs_cluster_deployment_targets.0.id", targetResourceName, "id"),
					resource.TestCheckResourceAttrPair(nameAttribute, "aws_ecs_cluster_deployment_targets.0.name", targetResourceName, "name"),
					resource.TestCheckResourceAttrPair(nameAttribute, "aws_ecs_cluster_deployment_targets.0.cluster_name", targetResourceName, "cluster_name"),
					resource.TestCheckResourceAttrPair(nameAttribute, "aws_ecs_cluster_deployment_targets.0.region", targetResourceName, "region"),
				),
			},
			// A partial name that matches nothing returns no targets.
			{
				Config: testAccAwsEcsClusterDeploymentTargetDataSourceConfig(localName, name) +
					testAccDataSourceAwsEcsClusterDeploymentTargetsByPartialNameConfig(localName, name+"-no-such-suffix"),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDataSourceAwsEcsClusterDeploymentTargetsID(partialAttribute),
					resource.TestCheckResourceAttr(partialAttribute, "aws_ecs_cluster_deployment_targets.#", "0"),
				),
			},
			// The partial name matches the target, as does the list of ids.
			{
				Config: testAccAwsEcsClusterDeploymentTargetDataSourceConfig(localName, name) +
					testAccDataSourceAwsEcsClusterDeploymentTargetsByPartialNameConfig(localName, name[:8]) +
					testAccDataSourceAwsEcsClusterDeploymentTargetsByIDConfig(localName),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(partialAttribute, "aws_ecs_cluster_deployment_targets.#", "1"),
					resource.TestCheckResourceAttrPair(partialAttribute, "aws_ecs_cluster_deployment_targets.0.id", targetResourceName, "id"),
					resource.TestCheckResourceAttr(idsAttribute, "aws_ecs_cluster_deployment_targets.#", "1"),
					resource.TestCheckResourceAttrPair(idsAttribute, "aws_ecs_cluster_deployment_targets.0.id", targetResourceName, "id"),
					resource.TestCheckResourceAttrPair(idsAttribute, "aws_ecs_cluster_deployment_targets.0.account_id", targetResourceName, "account_id"),
				),
			},
		},
	})
}

func testAccCheckDataSourceAwsEcsClusterDeploymentTargetsID(name string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[name]
		if !ok {
			return fmt.Errorf("cannot find Amazon ECS cluster deployment target data source: %s", name)
		}

		if rs.Primary.ID == "" {
			return fmt.Errorf("Amazon ECS cluster deployment target data source ID not set")
		}

		return nil
	}
}

func testAccAwsEcsClusterDeploymentTargetDataSourceConfig(localName string, name string) string {
	return fmt.Sprintf(`
resource "octopusdeploy_aws_ecs_cluster_deployment_target" "%[1]s" {
  name              = "%[2]s"
  environments      = [octopusdeploy_environment.%[1]s_environment.id]
  roles             = ["aws-ecs"]
  cluster_name      = "cluster-one"
  region            = "us-east-1"
  account_id        = octopusdeploy_aws_account.%[1]s_account.id
  use_instance_role = false
}

resource "octopusdeploy_environment" "%[1]s_environment" {
  name        = "%[2]s environment"
  description = "Test environment for Amazon ECS cluster deployment target"
}

resource "octopusdeploy_aws_account" "%[1]s_account" {
  name       = "%[2]s account"
  access_key = "AKIAIOSFODNN7EXAMPLE"
  secret_key = "wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY"
}
`, localName, name)
}

func testAccDataSourceAwsEcsClusterDeploymentTargetsByNameConfig(localName string, name string) string {
	return fmt.Sprintf(`
data "octopusdeploy_aws_ecs_cluster_deployment_targets" "%[1]s_name" {
  name       = "%[2]s"
  depends_on = [octopusdeploy_aws_ecs_cluster_deployment_target.%[1]s]
}
`, localName, name)
}

func testAccDataSourceAwsEcsClusterDeploymentTargetsByPartialNameConfig(localName string, partialName string) string {
	return fmt.Sprintf(`
data "octopusdeploy_aws_ecs_cluster_deployment_targets" "%[1]s_partial" {
  partial_name = "%[2]s"
  depends_on   = [octopusdeploy_aws_ecs_cluster_deployment_target.%[1]s]
}
`, localName, partialName)
}

func testAccDataSourceAwsEcsClusterDeploymentTargetsByIDConfig(localName string) string {
	return fmt.Sprintf(`
data "octopusdeploy_aws_ecs_cluster_deployment_targets" "%[1]s_ids" {
  ids        = [octopusdeploy_aws_ecs_cluster_deployment_target.%[1]s.id]
  depends_on = [octopusdeploy_aws_ecs_cluster_deployment_target.%[1]s]
}
`, localName)
}
