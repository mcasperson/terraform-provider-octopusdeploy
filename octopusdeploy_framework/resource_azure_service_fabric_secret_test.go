package octopusdeploy_framework

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

// See https://github.com/OctopusDeploy/terraform-provider-octopusdeploy/issues/273
func TestAccAzureServiceFabricClusterMasksClientSecret(t *testing.T) {
	t.Parallel()
	const target = "octopusdeploy_azure_service_fabric_cluster_deployment_target.test"
	const secret = "aad_client_credential_secret"
	name := acctest.RandStringFromCharSet(16, acctest.CharSetAlpha)

	config := func(value string) string {
		return fmt.Sprintf(`
			resource "octopusdeploy_environment" "test" {
			  name = "%[1]s"
			}

			resource "octopusdeploy_azure_service_fabric_cluster_deployment_target" "test" {
			  name                         = "%[1]s"
			  environments                 = [octopusdeploy_environment.test.id]
			  roles                        = ["azure-service-fabric"]
			  connection_endpoint          = "tcp://example.com:19000"
			  aad_client_credential_secret = "%[2]s"
			}

			data "octopusdeploy_azure_service_fabric_cluster_deployment_targets" "test" {
			  ids = [octopusdeploy_azure_service_fabric_cluster_deployment_target.test.id]
			}

			data "octopusdeploy_deployment_targets" "test" {
			  ids = [octopusdeploy_azure_service_fabric_cluster_deployment_target.test.id]
			}`, name, value)
	}

	// The data sources can't mask the secret, so they must not answer it
	const clusters = "data.octopusdeploy_azure_service_fabric_cluster_deployment_targets.test"
	hidden := resource.ComposeAggregateTestCheckFunc(
		resource.TestCheckResourceAttr(clusters, "azure_service_fabric_cluster_deployment_targets.#", "1"),
		resource.TestCheckResourceAttr(clusters, "azure_service_fabric_cluster_deployment_targets.0."+secret, ""),
		resource.TestCheckResourceAttr(clusters, "azure_service_fabric_cluster_deployment_targets.0.endpoint.0."+secret, ""),
		resource.TestCheckResourceAttr("data.octopusdeploy_deployment_targets.test", "deployment_targets.0.endpoint.0."+secret, ""),
	)
	masked := resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
		plancheck.ExpectSensitiveValue(target, tfjsonpath.New(secret)),
	}}

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testAccAzureServiceFabricClusterDeploymentTargetCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config:           config("first"),
				ConfigPlanChecks: masked,
				Check:            resource.ComposeAggregateTestCheckFunc(hidden, resource.TestCheckResourceAttr(target, secret, "first")),
			},
			{
				Config: config("second"),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectSensitiveValue(target, tfjsonpath.New(secret)),
					plancheck.ExpectSensitiveValue(target, tfjsonpath.New("endpoint").AtSliceIndex(0).AtMapKey(secret)),
				}},
				Check: resource.ComposeAggregateTestCheckFunc(hidden, resource.TestCheckResourceAttr(target, secret, "second")),
			},
			{
				ResourceName:            target,
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"has_latest_calamari", "health_status", "status_summary"},
				ImportStateIdFunc: func(s *terraform.State) (string, error) {
					return s.RootModule().Resources[target].Primary.ID, nil
				},
			},
		},
	})
}
