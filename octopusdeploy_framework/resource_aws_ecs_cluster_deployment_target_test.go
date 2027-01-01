package octopusdeploy_framework

import (
	"fmt"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/machines"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

func TestAccOctopusDeployAwsEcsClusterDeploymentTargetBasic(t *testing.T) {
	t.Parallel()
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	prefix := "octopusdeploy_aws_ecs_cluster_deployment_target." + localName

	name := acctest.RandStringFromCharSet(16, acctest.CharSetAlpha)
	environmentLocalName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	environmentName := acctest.RandStringFromCharSet(16, acctest.CharSetAlpha)
	accountLocalName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	accountName := acctest.RandStringFromCharSet(16, acctest.CharSetAlpha)

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testAccAwsEcsClusterDeploymentTargetCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Check: resource.ComposeTestCheckFunc(
					testAccAwsEcsClusterDeploymentTargetExists(prefix),
					resource.TestCheckResourceAttr(prefix, "name", name),
					resource.TestCheckResourceAttr(prefix, "cluster_name", "cluster-one"),
					resource.TestCheckResourceAttr(prefix, "region", "us-east-1"),
					resource.TestCheckResourceAttr(prefix, "assume_role", "true"),
					resource.TestCheckResourceAttr(prefix, "assumed_role_arn", "arn:aws:iam::123456789012:role/octopus-ecs-deploy"),
					resource.TestCheckResourceAttr(prefix, "assumed_role_session", "octopus"),
					resource.TestCheckResourceAttr(prefix, "assume_role_external_id", "octopus-external-id"),
					resource.TestCheckResourceAttr(prefix, "assume_role_session_duration_seconds", "3600"),
					resource.TestCheckResourceAttr(prefix, "use_instance_role", "false"),
					resource.TestCheckResourceAttr(prefix, "default_worker_pool_id", "WorkerPools-1"),
					resource.TestCheckResourceAttr(prefix, "roles.#", "1"),
					resource.TestCheckResourceAttr(prefix, "roles.0", "aws-ecs"),
					resource.TestCheckResourceAttrSet(prefix, "account_id"),
					resource.TestCheckResourceAttrSet(prefix, "id"),
				),
				Config: testAccAwsEcsClusterDeploymentTargetBasic(localName, environmentLocalName, name, environmentName, accountLocalName, accountName),
			},
		},
	})
}

func TestAccOctopusDeployAwsEcsClusterDeploymentTargetUpdate(t *testing.T) {
	t.Parallel()
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	prefix := "octopusdeploy_aws_ecs_cluster_deployment_target." + localName

	name := acctest.RandStringFromCharSet(16, acctest.CharSetAlpha)
	newName := acctest.RandStringFromCharSet(16, acctest.CharSetAlpha)
	environmentLocalName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	environmentName := acctest.RandStringFromCharSet(16, acctest.CharSetAlpha)
	accountLocalName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	accountName := acctest.RandStringFromCharSet(16, acctest.CharSetAlpha)

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testAccAwsEcsClusterDeploymentTargetCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Check: resource.ComposeTestCheckFunc(
					testAccAwsEcsClusterDeploymentTargetExists(prefix),
					resource.TestCheckResourceAttr(prefix, "name", name),
					resource.TestCheckResourceAttr(prefix, "cluster_name", "cluster-one"),
					resource.TestCheckResourceAttr(prefix, "region", "us-east-1"),
				),
				Config: testAccAwsEcsClusterDeploymentTargetBasic(localName, environmentLocalName, name, environmentName, accountLocalName, accountName),
			},
			{
				Check: resource.ComposeTestCheckFunc(
					testAccAwsEcsClusterDeploymentTargetExists(prefix),
					resource.TestCheckResourceAttr(prefix, "name", newName),
					resource.TestCheckResourceAttr(prefix, "cluster_name", "cluster-two"),
					resource.TestCheckResourceAttr(prefix, "region", "ap-southeast-2"),
					resource.TestCheckResourceAttr(prefix, "assume_role", "false"),
					resource.TestCheckResourceAttr(prefix, "use_instance_role", "true"),
				),
				Config: testAccAwsEcsClusterDeploymentTargetUpdated(localName, environmentLocalName, newName, environmentName, accountLocalName, accountName),
			},
		},
	})
}

func TestAccOctopusDeployAwsEcsClusterDeploymentTargetMinimal(t *testing.T) {
	t.Parallel()
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	prefix := "octopusdeploy_aws_ecs_cluster_deployment_target." + localName

	name := acctest.RandStringFromCharSet(16, acctest.CharSetAlpha)
	environmentLocalName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	environmentName := acctest.RandStringFromCharSet(16, acctest.CharSetAlpha)

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testAccAwsEcsClusterDeploymentTargetCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Check: resource.ComposeTestCheckFunc(
					testAccAwsEcsClusterDeploymentTargetExists(prefix),
					resource.TestCheckResourceAttr(prefix, "name", name),
					resource.TestCheckResourceAttr(prefix, "cluster_name", "cluster-one"),
					resource.TestCheckResourceAttr(prefix, "region", "us-east-1"),
					resource.TestCheckResourceAttr(prefix, "use_instance_role", "true"),
					resource.TestCheckResourceAttr(prefix, "account_id", ""),
					resource.TestCheckResourceAttrSet(prefix, "id"),
				),
				Config: testAccAwsEcsClusterDeploymentTargetMinimal(localName, environmentLocalName, name, environmentName, "cluster-one", "us-east-1"),
			},
		},
	})
}

func TestAccOctopusDeployAwsEcsClusterDeploymentTargetImport(t *testing.T) {
	t.Parallel()
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	resourceName := "octopusdeploy_aws_ecs_cluster_deployment_target." + localName

	name := acctest.RandStringFromCharSet(16, acctest.CharSetAlpha)
	environmentLocalName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	environmentName := acctest.RandStringFromCharSet(16, acctest.CharSetAlpha)
	accountLocalName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	accountName := acctest.RandStringFromCharSet(16, acctest.CharSetAlpha)

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testAccAwsEcsClusterDeploymentTargetCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccAwsEcsClusterDeploymentTargetBasic(localName, environmentLocalName, name, environmentName, accountLocalName, accountName),
			},
			{
				ResourceName:            resourceName,
				ImportState:             true,
				ImportStateIdFunc:       testAccAwsEcsClusterDeploymentTargetImportStateIdFunc(resourceName),
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"has_latest_calamari", "health_status", "status_summary"},
			},
		},
	})
}

func testAccAwsEcsClusterDeploymentTargetBasic(localName, environmentLocalName, name, environmentName, accountLocalName, accountName string) string {
	return fmt.Sprintf(`
		resource "octopusdeploy_environment" "%[1]s" {
			name        = "%[2]s"
			description = "Test environment for Amazon ECS cluster deployment target"
		}

		resource "octopusdeploy_aws_account" "%[3]s" {
			name       = "%[4]s"
			access_key = "AKIAIOSFODNN7EXAMPLE"
			secret_key = "wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY"
		}

		resource "octopusdeploy_aws_ecs_cluster_deployment_target" "%[5]s" {
			name                                 = "%[6]s"
			environments                         = [octopusdeploy_environment.%[1]s.id]
			roles                                = ["aws-ecs"]
			account_id                           = octopusdeploy_aws_account.%[3]s.id
			assume_role                          = true
			assumed_role_arn                     = "arn:aws:iam::123456789012:role/octopus-ecs-deploy"
			assumed_role_session                 = "octopus"
			assume_role_external_id              = "octopus-external-id"
			assume_role_session_duration_seconds = 3600
			cluster_name                         = "cluster-one"
			default_worker_pool_id               = "WorkerPools-1"
			region                               = "us-east-1"
		}`, environmentLocalName, environmentName, accountLocalName, accountName, localName, name)
}

func testAccAwsEcsClusterDeploymentTargetUpdated(localName, environmentLocalName, name, environmentName, accountLocalName, accountName string) string {
	return fmt.Sprintf(`
		resource "octopusdeploy_environment" "%[1]s" {
			name        = "%[2]s"
			description = "Test environment for Amazon ECS cluster deployment target"
		}

		resource "octopusdeploy_aws_account" "%[3]s" {
			name       = "%[4]s"
			access_key = "AKIAIOSFODNN7EXAMPLE"
			secret_key = "wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY"
		}

		resource "octopusdeploy_aws_ecs_cluster_deployment_target" "%[5]s" {
			name                   = "%[6]s"
			environments           = [octopusdeploy_environment.%[1]s.id]
			roles                  = ["aws-ecs"]
			account_id             = octopusdeploy_aws_account.%[3]s.id
			cluster_name           = "cluster-two"
			default_worker_pool_id = "WorkerPools-1"
			region                 = "ap-southeast-2"
			use_instance_role      = true
		}`, environmentLocalName, environmentName, accountLocalName, accountName, localName, name)
}

func testAccAwsEcsClusterDeploymentTargetMinimal(localName, environmentLocalName, name, environmentName, clusterName, region string) string {
	return fmt.Sprintf(`
		resource "octopusdeploy_environment" "%[1]s" {
			name        = "%[2]s"
			description = "Test environment for Amazon ECS cluster deployment target"
		}

		resource "octopusdeploy_aws_ecs_cluster_deployment_target" "%[3]s" {
			name              = "%[4]s"
			environments      = [octopusdeploy_environment.%[1]s.id]
			roles             = ["aws-ecs"]
			cluster_name      = "%[5]s"
			region            = "%[6]s"
			use_instance_role = true
		}`, environmentLocalName, environmentName, localName, name, clusterName, region)
}

func testAccAwsEcsClusterDeploymentTargetExists(prefix string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		deploymentTargetID := s.RootModule().Resources[prefix].Primary.ID
		deploymentTarget, err := machines.GetByID(octoClient, octoClient.GetSpaceID(), deploymentTargetID)
		if err != nil {
			return err
		}

		if deploymentTarget.Endpoint.GetCommunicationStyle() != "AwsEcsCluster" {
			return fmt.Errorf("deployment target (%s) is not an Amazon ECS cluster deployment target", deploymentTargetID)
		}

		return nil
	}
}

func testAccAwsEcsClusterDeploymentTargetCheckDestroy(s *terraform.State) error {
	for _, rs := range s.RootModule().Resources {
		if rs.Type != "octopusdeploy_aws_ecs_cluster_deployment_target" {
			continue
		}

		if deploymentTarget, err := machines.GetByID(octoClient, octoClient.GetSpaceID(), rs.Primary.ID); err == nil {
			return fmt.Errorf("Amazon ECS cluster deployment target (%s) still exists", deploymentTarget.GetID())
		}
	}

	return nil
}

func testAccAwsEcsClusterDeploymentTargetImportStateIdFunc(resourceName string) resource.ImportStateIdFunc {
	return func(s *terraform.State) (string, error) {
		rs, ok := s.RootModule().Resources[resourceName]
		if !ok {
			return "", fmt.Errorf("Not found: %s", resourceName)
		}

		return rs.Primary.ID, nil
	}
}
