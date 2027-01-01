package octopusdeploy_framework

import (
	"fmt"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

// The summary endpoint answers without an ids filter, applies its own name filter
// as a case-sensitive comparison, and counts its results before filtering them,
// so the exact name, the ids, the environments and the health statuses are all
// applied by the provider.
func TestAccDataSourceArgoCDGatewaysByFilter(t *testing.T) {
	t.Parallel()
	resourceID := testAccArgoCDGatewayResourceID()
	firstClientID := uuid.NewString()
	secondClientID := uuid.NewString()
	firstGateway := "octopusdeploy_argocd_gateway." + resourceID + "_first"
	secondGateway := "octopusdeploy_argocd_gateway." + resourceID + "_second"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			// A data source whose filter is a literal is read while the
			// configuration is planned, before the gateways it describes have been
			// registered, so the gateways are registered by a step of their own.
			{
				Config: testAccArgoCDGatewayPairConfig(resourceID, firstClientID, secondClientID),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckArgoCDGatewayExists(firstGateway),
					testAccCheckArgoCDGatewayExists(secondGateway),
				),
			},
			// The exact name of one gateway answers with that gateway, carrying the
			// properties the gateway endpoint reports as well as the summary ones.
			{
				Config: testAccArgoCDGatewayPairConfig(resourceID, firstClientID, secondClientID) +
					testAccDataSourceArgoCDGatewaysByNameConfig(resourceID, resourceID+" first"),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDataSourceArgoCDGatewaysID(fmt.Sprintf("data.octopusdeploy_argocd_gateways.%[1]s_name", resourceID)),
					resource.TestCheckResourceAttr(fmt.Sprintf("data.octopusdeploy_argocd_gateways.%[1]s_name", resourceID), "argocd_gateways.#", "1"),
					resource.TestCheckResourceAttrPair(fmt.Sprintf("data.octopusdeploy_argocd_gateways.%[1]s_name", resourceID), "argocd_gateways.0.id", firstGateway, "id"),
					resource.TestCheckResourceAttrPair(fmt.Sprintf("data.octopusdeploy_argocd_gateways.%[1]s_name", resourceID), "argocd_gateways.0.name", firstGateway, "name"),
					resource.TestCheckResourceAttrPair(fmt.Sprintf("data.octopusdeploy_argocd_gateways.%[1]s_name", resourceID), "argocd_gateways.0.client_id", firstGateway, "client_id"),
					resource.TestCheckResourceAttrPair(fmt.Sprintf("data.octopusdeploy_argocd_gateways.%[1]s_name", resourceID), "argocd_gateways.0.space_id", firstGateway, "space_id"),
					resource.TestCheckTypeSetElemAttrPair(firstGateway, "environment_ids.*", fmt.Sprintf("data.octopusdeploy_argocd_gateways.%[1]s_name", resourceID), "argocd_gateways.0.environment_ids.0"),
					resource.TestCheckResourceAttrPair(fmt.Sprintf("data.octopusdeploy_argocd_gateways.%[1]s_name", resourceID), "argocd_gateways.0.web_ui_uri", firstGateway, "web_ui_uri"),
					resource.TestCheckResourceAttr(fmt.Sprintf("data.octopusdeploy_argocd_gateways.%[1]s_name", resourceID), "argocd_gateways.0.health_status", "Unknown"),
					resource.TestCheckResourceAttr(fmt.Sprintf("data.octopusdeploy_argocd_gateways.%[1]s_name", resourceID), "argocd_gateways.0.application_count", "0"),
					resource.TestCheckResourceAttr(fmt.Sprintf("data.octopusdeploy_argocd_gateways.%[1]s_name", resourceID), "argocd_gateways.0.tenant_ids.#", "0"),
					resource.TestCheckNoResourceAttr(fmt.Sprintf("data.octopusdeploy_argocd_gateways.%[1]s_name", resourceID), "argocd_gateways.0.install_details"),
				),
			},
			// A name that is only part of a gateway's name matches nothing, while
			// the same string as a partial name matches both gateways. The full
			// name in another case still matches, because the provider compares
			// names the way Octopus does elsewhere.
			{
				Config: testAccArgoCDGatewayPairConfig(resourceID, firstClientID, secondClientID) +
					testAccDataSourceArgoCDGatewaysByNameConfig(resourceID, resourceID+" fir") +
					testAccDataSourceArgoCDGatewaysByPartialNameConfig(resourceID, resourceID) +
					testAccDataSourceArgoCDGatewaysByUpperNameConfig(resourceID),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(fmt.Sprintf("data.octopusdeploy_argocd_gateways.%[1]s_name", resourceID), "argocd_gateways.#", "0"),
					resource.TestCheckResourceAttr(fmt.Sprintf("data.octopusdeploy_argocd_gateways.%[1]s_partial", resourceID), "argocd_gateways.#", "2"),
					resource.TestCheckResourceAttrPair(fmt.Sprintf("data.octopusdeploy_argocd_gateways.%[1]s_upper", resourceID), "argocd_gateways.0.id", secondGateway, "id"),
				),
			},
			// A gateway can be read by ID, and by the environment it is scoped to.
			{
				Config: testAccArgoCDGatewayPairConfig(resourceID, firstClientID, secondClientID) +
					testAccDataSourceArgoCDGatewaysByEnvironmentConfig(resourceID) +
					testAccDataSourceArgoCDGatewaysByIDConfig(resourceID, secondGateway),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(fmt.Sprintf("data.octopusdeploy_argocd_gateways.%[1]s_first_environment", resourceID), "argocd_gateways.#", "1"),
					resource.TestCheckResourceAttrPair(fmt.Sprintf("data.octopusdeploy_argocd_gateways.%[1]s_first_environment", resourceID), "argocd_gateways.0.id", firstGateway, "id"),
					resource.TestCheckResourceAttr(fmt.Sprintf("data.octopusdeploy_argocd_gateways.%[1]s_second_environment", resourceID), "argocd_gateways.#", "1"),
					resource.TestCheckResourceAttrPair(fmt.Sprintf("data.octopusdeploy_argocd_gateways.%[1]s_second_environment", resourceID), "argocd_gateways.0.id", secondGateway, "id"),
				),
			},
			// The health status Octopus assigned is a filter of its own, and a
			// gateway that has never been checked is only Unknown.
			{
				Config: testAccArgoCDGatewayPairConfig(resourceID, firstClientID, secondClientID) +
					testAccDataSourceArgoCDGatewaysByHealthStatusConfig(resourceID, "Unknown") +
					testAccDataSourceArgoCDGatewaysByHealthStatusConfig(resourceID, "Healthy"),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(fmt.Sprintf("data.octopusdeploy_argocd_gateways.%[1]s_unknown", resourceID), "argocd_gateways.#", "2"),
					resource.TestCheckResourceAttr(fmt.Sprintf("data.octopusdeploy_argocd_gateways.%[1]s_healthy", resourceID), "argocd_gateways.#", "0"),
				),
			},
		},
	})
}

// A space with no gateway at all answers with an empty list rather than an error,
// which is what a configuration that has not registered one yet expects.
func TestAccDataSourceArgoCDGatewaysWithNoGateways(t *testing.T) {
	t.Parallel()
	resourceID := testAccArgoCDGatewayResourceID()

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccDataSourceArgoCDGatewaysByPartialNameConfig(resourceID, resourceID),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(fmt.Sprintf("data.octopusdeploy_argocd_gateways.%[1]s_partial", resourceID), "argocd_gateways.#", "0"),
				),
			},
		},
	})
}

// Reading by ID narrows the space to the gateways that were asked for, which is
// how the ID of a gateway registered outside Terraform is read back.
func TestAccDataSourceArgoCDGatewaysByID(t *testing.T) {
	t.Parallel()
	resourceID := testAccArgoCDGatewayResourceID()
	firstClientID := uuid.NewString()
	secondClientID := uuid.NewString()
	secondGateway := "octopusdeploy_argocd_gateway." + resourceID + "_second"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccArgoCDGatewayPairConfig(resourceID, firstClientID, secondClientID) +
					testAccDataSourceArgoCDGatewaysByIDConfig(resourceID, secondGateway),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(fmt.Sprintf("data.octopusdeploy_argocd_gateways.%[1]s_id", resourceID), "argocd_gateways.#", "1"),
					resource.TestCheckResourceAttrPair(fmt.Sprintf("data.octopusdeploy_argocd_gateways.%[1]s_id", resourceID), "argocd_gateways.0.id", secondGateway, "id"),
					resource.TestCheckResourceAttrPair(fmt.Sprintf("data.octopusdeploy_argocd_gateways.%[1]s_id", resourceID), "argocd_gateways.0.client_id", secondGateway, "client_id"),
				),
			},
		},
	})
}

func testAccCheckDataSourceArgoCDGatewaysID(name string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[name]
		if !ok {
			return fmt.Errorf("not found: %s", name)
		}

		if rs.Primary.ID == "" {
			return fmt.Errorf("no Argo CD gateways data source ID is set")
		}

		return nil
	}
}

// testAccArgoCDGatewayPairConfig registers two gateways of the same space, one in
// each of two environments, which is what the filters are checked against.
func testAccArgoCDGatewayPairConfig(resourceID string, firstClientID string, secondClientID string) string {
	return testAccArgoCDGatewayFixtures(resourceID) + fmt.Sprintf(`
resource "octopusdeploy_argocd_gateway" "%[1]s_first" {
  name            = "%[1]s first"
  client_id       = "%[2]s"
  environment_ids = [octopusdeploy_environment.%[1]s_first.id]
  web_ui_uri      = "https://%[1]s.example.com"
}

resource "octopusdeploy_argocd_gateway" "%[1]s_second" {
  name            = "%[1]s second"
  client_id       = "%[3]s"
  environment_ids = [octopusdeploy_environment.%[1]s_second.id]
}
`, resourceID, firstClientID, secondClientID)
}

func testAccDataSourceArgoCDGatewaysByNameConfig(resourceID string, name string) string {
	return fmt.Sprintf(`
data "octopusdeploy_argocd_gateways" "%[1]s_name" {
  name = "%[2]s"
}
`, resourceID, name)
}

func testAccDataSourceArgoCDGatewaysByUpperNameConfig(resourceID string) string {
	return fmt.Sprintf(`
data "octopusdeploy_argocd_gateways" "%[1]s_upper" {
  name = "%[2]s"
}
`, resourceID, strings.ToUpper(resourceID+" second"))
}

func testAccDataSourceArgoCDGatewaysByPartialNameConfig(resourceID string, partialName string) string {
	return fmt.Sprintf(`
data "octopusdeploy_argocd_gateways" "%[1]s_partial" {
  partial_name = "%[2]s"
}
`, resourceID, partialName)
}

func testAccDataSourceArgoCDGatewaysByIDConfig(resourceID string, gateway string) string {
	return fmt.Sprintf(`
data "octopusdeploy_argocd_gateways" "%[1]s_id" {
  ids = [%[2]s.id]
}
`, resourceID, gateway)
}

func testAccDataSourceArgoCDGatewaysByEnvironmentConfig(resourceID string) string {
	return fmt.Sprintf(`
data "octopusdeploy_argocd_gateways" "%[1]s_first_environment" {
  environment_ids = [octopusdeploy_environment.%[1]s_first.id]
}

data "octopusdeploy_argocd_gateways" "%[1]s_second_environment" {
  environment_ids = [octopusdeploy_environment.%[1]s_second.id]
}
`, resourceID)
}

func testAccDataSourceArgoCDGatewaysByHealthStatusConfig(resourceID string, healthStatus string) string {
	return fmt.Sprintf(`
data "octopusdeploy_argocd_gateways" "%[1]s_%[2]s" {
  partial_name    = "%[1]s"
  health_statuses = ["%[3]s"]
}
`, resourceID, strings.ToLower(healthStatus), healthStatus)
}
