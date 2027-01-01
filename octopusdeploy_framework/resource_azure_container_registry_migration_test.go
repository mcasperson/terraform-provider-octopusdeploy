package octopusdeploy_framework

import (
	"fmt"
	internaltest "github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal/test"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"os"
	"regexp"
	"testing"
)

func TestAzureContainerRegistryResource_UpgradeFromSDK_ToPluginFramework(t *testing.T) {
	t.Parallel()
	internaltest.RequireRegistry(t)
	// override the path to check for terraformrc file and test against the real 0.39.0 version
	os.Setenv("TF_CLI_CONFIG_FILE=", "")

	resource.Test(t, resource.TestCase{
		CheckDestroy: testAzureContainerRegistryDestroy,
		Steps: []resource.TestStep{
			{
				ExternalProviders: map[string]resource.ExternalProvider{
					"octopusdeploy": {
						VersionConstraint: "0.39.0",
						Source:            "OctopusDeployLabs/octopusdeploy",
					},
				},
				Config: azureContainerRegistryConfig,
			},
			{
				ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
				Config:                   azureContainerRegistryConfig,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
			{
				ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
				Config:                   azureContainerRegistryUpdatedConfig,
				// 0.39.0 created a Docker feed, and Octopus does not change the type of a feed. The feed has to be created again.
				ExpectError: regexp.MustCompile(`Once\s+created\s+a\s+feed\s+cannot\s+change\s+its\s+type`),
			},
			{
				// The refused update changed neither the feed nor the state.
				ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
				Config:                   azureContainerRegistryConfig,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

const azureContainerRegistryConfig = `resource "octopusdeploy_azure_container_registry" "feed_azure_container_registry_migration" {
						  name                                 = "Azure Container Registry"
						  feed_uri                             = "https://test-azure.azurecr.io"
						  username                             = "username"
						  password                             = "password"
						  registry_path                        = "test-registry"
					   }`

const azureContainerRegistryUpdatedConfig = `resource "octopusdeploy_azure_container_registry" "feed_azure_container_registry_migration" {
						  name                                 = "Updated_Azure_Container_Registry"
						  feed_uri                             = "https://test-azure-updated.azurecr.io"
						  registry_path                        = "test-registry-updated"
						  oidc_authentication = {
						  client_id     = "00000000-0000-0000-0000-000000000000"
						  tenant_id     = "00000000-0000-0000-0000-000000000000"
						  audience      = "audience"
						  subject_keys = ["feed", "space"]
						  } 
					   }`

func testAzureContainerRegistryDestroy(s *terraform.State) error {
	for _, rs := range s.RootModule().Resources {
		if rs.Type != "octopusdeploy_azure_container_registry" {
			continue
		}

		feed, err := octoClient.Feeds.GetByID(rs.Primary.ID)
		if err == nil && feed != nil {
			return fmt.Errorf("feed (%s) still exists", rs.Primary.ID)
		}
	}

	return nil
}
