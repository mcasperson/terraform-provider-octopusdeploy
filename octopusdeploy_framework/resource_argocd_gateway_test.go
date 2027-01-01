package octopusdeploy_framework

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

func TestAccArgoCDGatewayBasic(t *testing.T) {
	t.Parallel()
	resourceID := testAccArgoCDGatewayResourceID()
	clientID := uuid.NewString()
	gatewayPrefix := "octopusdeploy_argocd_gateway." + resourceID

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccArgoCDGatewayConfig(resourceID, clientID, resourceID+" canary"),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckArgoCDGatewayExists(gatewayPrefix),
					resource.TestCheckResourceAttr(gatewayPrefix, "name", resourceID+" canary"),
					resource.TestCheckResourceAttr(gatewayPrefix, "client_id", clientID),
					resource.TestCheckTypeSetElemAttrPair(gatewayPrefix, "environment_ids.*", "octopusdeploy_environment."+resourceID+"_first", "id"),
					resource.TestCheckResourceAttr(gatewayPrefix, "web_ui_uri", "https://"+resourceID+".example.com"),
					resource.TestCheckResourceAttrSet(gatewayPrefix, "id"),
					resource.TestCheckResourceAttrSet(gatewayPrefix, "space_id"),
					// A gateway that was just registered has never been checked,
					// has no tenants, and has never reported its installation.
					resource.TestCheckResourceAttr(gatewayPrefix, "health_status", "Unknown"),
					resource.TestCheckResourceAttr(gatewayPrefix, "tenant_ids.#", "0"),
					resource.TestCheckNoResourceAttr(gatewayPrefix, "health_last_checked"),
					resource.TestCheckNoResourceAttr(gatewayPrefix, "install_details"),
					// Registration is the only operation that hands out the
					// credentials the gateway installation connects with.
					resource.TestCheckResourceAttrSet(gatewayPrefix, "authentication_token"),
					resource.TestCheckResourceAttrSet(gatewayPrefix, "certificate_thumbprint"),
				),
			},
			{
				ResourceName: gatewayPrefix,
				ImportState:  true,
				// Octopus answers with the token and the thumbprint while a gateway is
				// registered, and never again, so an imported gateway cannot hold
				// them.
				ImportStateVerify: true,
				ImportStateVerifyIgnore: []string{
					"authentication_token",
					"certificate_thumbprint",
				},
			},
		},
	})
}

// The name, the environments and the web URI are the three properties the modify
// endpoint accepts, so changing them updates the gateway in place and keeps the
// identity - and therefore the credentials - the registration gave it.
func TestAccArgoCDGatewayUpdateKeepsItsIdentity(t *testing.T) {
	t.Parallel()
	resourceID := testAccArgoCDGatewayResourceID()
	clientID := uuid.NewString()
	gatewayPrefix := "octopusdeploy_argocd_gateway." + resourceID

	var gatewayID string
	var token string

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccArgoCDGatewayConfig(resourceID, clientID, resourceID+" first"),
				Check: resource.ComposeTestCheckFunc(
					testAccArgoCDGatewayCaptureID(gatewayPrefix, &gatewayID),
					testAccArgoCDGatewayCaptureToken(gatewayPrefix, &token),
				),
			},
			{
				Config: testAccArgoCDGatewayPairedEnvironmentConfig(resourceID, clientID, resourceID+" second"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(gatewayPrefix, plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					testAccCheckArgoCDGatewayExists(gatewayPrefix),
					resource.TestCheckResourceAttr(gatewayPrefix, "name", resourceID+" second"),
					resource.TestCheckResourceAttr(gatewayPrefix, "environment_ids.#", "2"),
					resource.TestCheckResourceAttr(gatewayPrefix, "web_ui_uri", "https://"+resourceID+".example.com/second"),
					testAccArgoCDGatewayIDUnchanged(gatewayPrefix, &gatewayID),
					testAccArgoCDGatewayTokenUnchanged(gatewayPrefix, &token),
					testAccCheckArgoCDGatewayAbsentByName(resourceID+" first"),
				),
			},
		},
	})
}

// Octopus keeps the environments of a gateway in a set and answers them in an order
// of its own, so the order an author writes them in cannot be part of the value: a
// provider that stored them in the configured order would have an apply disagree
// with its own plan, and one that stored Octopus's order would report a change on
// every plan after that.
func TestAccArgoCDGatewayEnvironmentOrderIsNotSignificant(t *testing.T) {
	t.Parallel()
	resourceID := testAccArgoCDGatewayResourceID()
	clientID := uuid.NewString()
	gatewayPrefix := "octopusdeploy_argocd_gateway." + resourceID

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccArgoCDGatewayReversedEnvironmentConfig(resourceID, clientID, resourceID+" first"),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckArgoCDGatewayExists(gatewayPrefix),
					resource.TestCheckResourceAttr(gatewayPrefix, "environment_ids.#", "2"),
					resource.TestCheckTypeSetElemAttrPair(gatewayPrefix, "environment_ids.*", "octopusdeploy_environment."+resourceID+"_first", "id"),
					resource.TestCheckTypeSetElemAttrPair(gatewayPrefix, "environment_ids.*", "octopusdeploy_environment."+resourceID+"_second", "id"),
				),
			},
			{
				// The modify endpoint replaces the environments of the gateway with
				// what it is sent, so an update carries the reversed scope too.
				Config: testAccArgoCDGatewayReversedEnvironmentConfig(resourceID, clientID, resourceID+" second"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(gatewayPrefix, plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					testAccCheckArgoCDGatewayExists(gatewayPrefix),
					resource.TestCheckResourceAttr(gatewayPrefix, "name", resourceID+" second"),
					resource.TestCheckResourceAttr(gatewayPrefix, "environment_ids.#", "2"),
					resource.TestCheckTypeSetElemAttrPair(gatewayPrefix, "environment_ids.*", "octopusdeploy_environment."+resourceID+"_first", "id"),
					resource.TestCheckTypeSetElemAttrPair(gatewayPrefix, "environment_ids.*", "octopusdeploy_environment."+resourceID+"_second", "id"),
				),
			},
			{
				// Nothing is left to settle: the stored scope is the scope the
				// configuration asks for, however it was written.
				Config: testAccArgoCDGatewayReversedEnvironmentConfig(resourceID, clientID, resourceID+" second"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(gatewayPrefix, plancheck.ResourceActionNoop),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					testAccCheckArgoCDGatewayExists(gatewayPrefix),
					resource.TestCheckResourceAttr(gatewayPrefix, "environment_ids.#", "2"),
					resource.TestCheckTypeSetElemAttrPair(gatewayPrefix, "environment_ids.*", "octopusdeploy_environment."+resourceID+"_first", "id"),
					resource.TestCheckTypeSetElemAttrPair(gatewayPrefix, "environment_ids.*", "octopusdeploy_environment."+resourceID+"_second", "id"),
				),
			},
		},
	})
}

// Octopus has no endpoint that moves a gateway to another client ID, so changing
// it replaces the gateway, which invalidates the installation that connected with
// the old one.
func TestAccArgoCDGatewayClientIDChangeReplacesIt(t *testing.T) {
	t.Parallel()
	resourceID := testAccArgoCDGatewayResourceID()
	firstClientID := uuid.NewString()
	secondClientID := uuid.NewString()
	gatewayPrefix := "octopusdeploy_argocd_gateway." + resourceID

	var gatewayID string

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccArgoCDGatewayConfig(resourceID, firstClientID, resourceID+" gateway"),
				Check: resource.ComposeTestCheckFunc(
					testAccArgoCDGatewayCaptureID(gatewayPrefix, &gatewayID),
				),
			},
			{
				Config: testAccArgoCDGatewayConfig(resourceID, secondClientID, resourceID+" gateway"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(gatewayPrefix, plancheck.ResourceActionReplace),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					testAccCheckArgoCDGatewayExists(gatewayPrefix),
					resource.TestCheckResourceAttr(gatewayPrefix, "client_id", secondClientID),
					testAccArgoCDGatewayIDReplaced(gatewayPrefix, &gatewayID),
				),
			},
		},
	})
}

// Tenants are only accepted while a gateway is registered, so adding them
// replaces the gateway; the replacement is what the tenant scope of the new
// gateway is checked against.
func TestAccArgoCDGatewayTenantChangeReplacesIt(t *testing.T) {
	t.Parallel()
	resourceID := testAccArgoCDGatewayResourceID()
	clientID := uuid.NewString()
	gatewayPrefix := "octopusdeploy_argocd_gateway." + resourceID

	var gatewayID string

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccArgoCDGatewayConfig(resourceID, clientID, resourceID+" gateway"),
				Check: resource.ComposeTestCheckFunc(
					testAccArgoCDGatewayCaptureID(gatewayPrefix, &gatewayID),
					resource.TestCheckResourceAttr(gatewayPrefix, "tenant_ids.#", "0"),
				),
			},
			{
				Config: testAccArgoCDGatewayTenantConfig(resourceID, clientID, resourceID+" gateway"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(gatewayPrefix, plancheck.ResourceActionReplace),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					testAccCheckArgoCDGatewayExists(gatewayPrefix),
					resource.TestCheckTypeSetElemAttrPair(gatewayPrefix, "tenant_ids.*", "octopusdeploy_tenant."+resourceID, "id"),
					testAccArgoCDGatewayIDReplaced(gatewayPrefix, &gatewayID),
				),
			},
		},
	})
}

// One gateway installation can be registered in more than one space, and only the
// first registration of a client ID is answered with a token. The second asks
// Octopus to keep the credential the installation already has, so it answers
// without one.
func TestAccArgoCDGatewayRegisteredInTwoSpacesKeepsOneToken(t *testing.T) {
	t.Parallel()
	resourceID := testAccArgoCDGatewayResourceID()
	clientID := uuid.NewString()
	firstPrefix := "octopusdeploy_argocd_gateway." + resourceID + "_first"
	secondPrefix := "octopusdeploy_argocd_gateway." + resourceID + "_second"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccArgoCDGatewayTwoSpaceConfig(resourceID, clientID),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckArgoCDGatewayExists(firstPrefix),
					testAccCheckArgoCDGatewayExistsInSpace(secondPrefix, "octopusdeploy_space."+resourceID),
					resource.TestCheckResourceAttrPair(secondPrefix, "client_id", firstPrefix, "client_id"),
					resource.TestCheckResourceAttrSet(firstPrefix, "authentication_token"),
					// The second registration preserved the token rather than
					// minting a second one, so Octopus answered without it.
					resource.TestCheckNoResourceAttr(secondPrefix, "authentication_token"),
					resource.TestCheckResourceAttrSet(secondPrefix, "certificate_thumbprint"),
				),
			},
		},
	})
}

// Registering a client ID a gateway in the same space already uses retires that
// gateway without warning, so the provider refuses rather than leaving another
// resource pointing at a gateway that no longer exists. The gateway has to be
// registered by an earlier step for the search that protects it to find it.
func TestAccArgoCDGatewayRejectsClientIDInUse(t *testing.T) {
	t.Parallel()
	resourceID := testAccArgoCDGatewayResourceID()
	clientID := uuid.NewString()

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccArgoCDGatewayConfig(resourceID, clientID, resourceID+" gateway"),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckArgoCDGatewayExists("octopusdeploy_argocd_gateway." + resourceID),
				),
			},
			{
				Config:      testAccArgoCDGatewayCopiedClientIDConfig(resourceID, clientID),
				ExpectError: regexp.MustCompile(`(?s)already\s+registers\s+the\s+Argo\s+CD\s+gateway`),
			},
		},
	})
}

// A space holds one gateway per name, and Octopus reports that itself.
func TestAccArgoCDGatewayRejectsDuplicateName(t *testing.T) {
	t.Parallel()
	resourceID := testAccArgoCDGatewayResourceID()

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config:      testAccArgoCDGatewayDuplicateNameConfig(resourceID),
				ExpectError: regexp.MustCompile(`(?s)already\s+exists`),
			},
		},
	})
}

// Octopus stores the client ID as a GUID, and answers a value that is not one
// with a message about .NET types, so the schema rejects it first.
func TestAccArgoCDGatewayRejectsClientIDThatIsNotAGUID(t *testing.T) {
	t.Parallel()
	resourceID := testAccArgoCDGatewayResourceID()

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config:      testAccArgoCDGatewayConfig(resourceID, "not-a-guid", resourceID+" gateway"),
				ExpectError: regexp.MustCompile(`must\s+be\s+a\s+valid\s+UUID`),
			},
		},
	})
}

// testAccCheckArgoCDGatewayExists reads the gateway back from Octopus through the
// gateway endpoint rather than the summary endpoint.
func testAccCheckArgoCDGatewayExists(name string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[name]
		if !ok {
			return fmt.Errorf("not found: %s", name)
		}

		if rs.Primary.ID == "" {
			return fmt.Errorf("no ID is set")
		}

		gateway, err := getArgoCDGateway(octoClient, octoClient.GetSpaceID(), rs.Primary.ID)
		if err != nil {
			return fmt.Errorf("error retrieving Argo CD gateway: %s", err)
		}

		if gateway.ClientID != rs.Primary.Attributes["client_id"] {
			return fmt.Errorf("the gateway %s registers %s, not %s", gateway.ID, gateway.ClientID, rs.Primary.Attributes["client_id"])
		}

		return nil
	}
}

// testAccCheckArgoCDGatewayExistsInSpace reads a gateway back from the space its
// configuration put it in, which is the space its own space_id names rather than
// the one the provider is bound to.
func testAccCheckArgoCDGatewayExistsInSpace(name string, spaceName string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[name]
		if !ok {
			return fmt.Errorf("not found: %s", name)
		}

		space, ok := s.RootModule().Resources[spaceName]
		if !ok {
			return fmt.Errorf("not found: %s", spaceName)
		}

		if rs.Primary.Attributes["space_id"] != space.Primary.ID {
			return fmt.Errorf("the gateway %s is held by %s, not %s", rs.Primary.ID, rs.Primary.Attributes["space_id"], space.Primary.ID)
		}

		gateway, err := getArgoCDGateway(octoClient, space.Primary.ID, rs.Primary.ID)
		if err != nil {
			return fmt.Errorf("error retrieving Argo CD gateway: %s", err)
		}

		if gateway.ClientID != rs.Primary.Attributes["client_id"] {
			return fmt.Errorf("the gateway %s registers %s, not %s", gateway.ID, gateway.ClientID, rs.Primary.Attributes["client_id"])
		}

		return nil
	}
}

// testAccCheckArgoCDGatewayAbsentByName answers when no gateway of the space
// carries a name, which is how a replacement is told apart from an update that
// left the old gateway behind.
func testAccCheckArgoCDGatewayAbsentByName(name string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		gateways, err := listArgoCDGatewaySummaries(octoClient, octoClient.GetSpaceID())
		if err != nil {
			return fmt.Errorf("error listing Argo CD gateways: %s", err)
		}

		for _, gateway := range gateways {
			if strings.EqualFold(gateway.Name, name) {
				return fmt.Errorf("the Argo CD gateway %s (%s) is still registered", gateway.Name, gateway.ID)
			}
		}

		return nil
	}
}

func testAccArgoCDGatewayCaptureID(name string, destination *string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[name]
		if !ok {
			return fmt.Errorf("not found: %s", name)
		}

		*destination = rs.Primary.ID
		if *destination == "" {
			return fmt.Errorf("no Argo CD gateway identifier stored")
		}

		return nil
	}
}

// testAccArgoCDGatewayCaptureToken records the credential a registration handed
// out, which is what an update is checked against.
func testAccArgoCDGatewayCaptureToken(name string, destination *string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[name]
		if !ok {
			return fmt.Errorf("not found: %s", name)
		}

		*destination = rs.Primary.Attributes["authentication_token"]
		if *destination == "" {
			return fmt.Errorf("no Argo CD gateway authentication token stored")
		}

		return nil
	}
}

// testAccArgoCDGatewayIDUnchanged asserts a gateway survived an update with the
// identity Octopus gave it.
func testAccArgoCDGatewayIDUnchanged(name string, expected *string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[name]
		if !ok {
			return fmt.Errorf("not found: %s", name)
		}

		if rs.Primary.ID != *expected {
			return fmt.Errorf("the Argo CD gateway was replaced: %s became %s", *expected, rs.Primary.ID)
		}

		return nil
	}
}

// testAccArgoCDGatewayTokenUnchanged asserts an update kept the credential the
// gateway installation is configured with, which the modify endpoint does not
// answer with and the provider therefore carries forward from state.
func testAccArgoCDGatewayTokenUnchanged(name string, expected *string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[name]
		if !ok {
			return fmt.Errorf("not found: %s", name)
		}

		if rs.Primary.Attributes["authentication_token"] != *expected {
			return fmt.Errorf("the authentication token of the Argo CD gateway was changed by an update")
		}

		return nil
	}
}

// testAccArgoCDGatewayIDReplaced is the inverse: changing a property Octopus only
// accepts during registration gives the gateway a new identity.
func testAccArgoCDGatewayIDReplaced(name string, expected *string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[name]
		if !ok {
			return fmt.Errorf("not found: %s", name)
		}

		if rs.Primary.ID == *expected {
			return fmt.Errorf("the Argo CD gateway %s survived a change Octopus cannot apply to an existing gateway", *expected)
		}

		return nil
	}
}

// testAccArgoCDGatewayResourceID returns a random identifier that is usable as a
// Terraform resource name, as the name of an environment and as part of the name
// of a gateway.
func testAccArgoCDGatewayResourceID() string {
	return strings.ToLower(acctest.RandStringFromCharSet(20, acctest.CharSetAlpha))
}

// testAccArgoCDGatewayFixtures provides the environment a gateway is scoped to
// and the tenant it can be scoped to, which every configuration needs.
func testAccArgoCDGatewayFixtures(resourceID string) string {
	return fmt.Sprintf(`
resource "octopusdeploy_environment" "%[1]s_first" {
  name = "%[1]s-first"
}

resource "octopusdeploy_environment" "%[1]s_second" {
  name = "%[1]s-second"
}

resource "octopusdeploy_tenant" "%[1]s" {
  name = "%[1]s"
}
`, resourceID)
}

func testAccArgoCDGatewayConfig(resourceID string, clientID string, name string) string {
	return testAccArgoCDGatewayFixtures(resourceID) + fmt.Sprintf(`
resource "octopusdeploy_argocd_gateway" "%[1]s" {
  name            = "%[2]s"
  client_id       = "%[3]s"
  environment_ids = [octopusdeploy_environment.%[1]s_first.id]
  web_ui_uri      = "https://%[1]s.example.com"
}
`, resourceID, name, clientID)
}

// testAccArgoCDGatewayPairedEnvironmentConfig changes all three properties the
// modify endpoint accepts: the name, the environments and the web URI.
func testAccArgoCDGatewayPairedEnvironmentConfig(resourceID string, clientID string, name string) string {
	return testAccArgoCDGatewayFixtures(resourceID) + fmt.Sprintf(`
resource "octopusdeploy_argocd_gateway" "%[1]s" {
  name            = "%[2]s"
  client_id       = "%[3]s"
  environment_ids = [
    octopusdeploy_environment.%[1]s_first.id,
    octopusdeploy_environment.%[1]s_second.id,
  ]
  web_ui_uri = "https://%[1]s.example.com/second"
}
`, resourceID, name, clientID)
}

// testAccArgoCDGatewayReversedEnvironmentConfig asks for the two fixture
// environments in the reverse of the order the provider stores them in. The order
// is derived from the pair itself because Octopus allocates the two IDs in an order
// the test does not control, and the list has to be out of order whichever way
// round they came out.
func testAccArgoCDGatewayReversedEnvironmentConfig(resourceID string, clientID string, name string) string {
	return testAccArgoCDGatewayFixtures(resourceID) + fmt.Sprintf(`
locals {
  environment_pair = [
    octopusdeploy_environment.%[1]s_first.id,
    octopusdeploy_environment.%[1]s_second.id,
  ]
}

resource "octopusdeploy_argocd_gateway" "%[1]s" {
  name            = "%[3]s"
  client_id       = "%[2]s"
  environment_ids = [sort(local.environment_pair)[1], sort(local.environment_pair)[0]]
  web_ui_uri      = "https://%[1]s.example.com"
}
`, resourceID, clientID, name)
}

func testAccArgoCDGatewayTenantConfig(resourceID string, clientID string, name string) string {
	return testAccArgoCDGatewayFixtures(resourceID) + fmt.Sprintf(`
resource "octopusdeploy_argocd_gateway" "%[1]s" {
  name            = "%[2]s"
  client_id       = "%[3]s"
  environment_ids = [octopusdeploy_environment.%[1]s_first.id]
  tenant_ids      = [octopusdeploy_tenant.%[1]s.id]
}
`, resourceID, name, clientID)
}

// testAccArgoCDGatewayCopiedClientIDConfig keeps the gateway of
// testAccArgoCDGatewayConfig and adds a second one presenting the same client ID,
// which Octopus resolves by retiring the gateway that is already registered.
func testAccArgoCDGatewayCopiedClientIDConfig(resourceID string, clientID string) string {
	return testAccArgoCDGatewayFixtures(resourceID) + fmt.Sprintf(`
resource "octopusdeploy_argocd_gateway" "%[1]s" {
  name            = "%[1]s gateway"
  client_id       = "%[2]s"
  environment_ids = [octopusdeploy_environment.%[1]s_first.id]
  web_ui_uri      = "https://%[1]s.example.com"
}

resource "octopusdeploy_argocd_gateway" "%[1]s_copy" {
  name            = "%[1]s copy"
  client_id       = "%[2]s"
  environment_ids = [octopusdeploy_environment.%[1]s_first.id]
}
`, resourceID, clientID)
}

// testAccArgoCDGatewayTwoSpaceConfig registers one gateway installation in two
// spaces, which is what the second registration asks Octopus to preserve its
// token for. A space holds one gateway per name, so both gateways may share one.
//
// The second registration waits for the first because Octopus keeps one
// system-level credential per client ID, shared by every space, and reads it
// before deciding whether to mint a token for it. Two registrations that arrive
// together both find nothing and both insert, and the loser is answered with the
// unique-constraint message of that table - "An error occurred when generating an
// authentication token." - rather than with the second registration.
//
// The space starts with its task queue stopped because registering a gateway
// queues an initial health check for it, and Octopus refuses to delete a space
// holding a task that is still running. A stopped queue leaves that check queued
// rather than running, so the space goes away with the gateway.
func testAccArgoCDGatewayTwoSpaceConfig(resourceID string, clientID string) string {
	return testAccArgoCDGatewayFixtures(resourceID) + fmt.Sprintf(`
resource "octopusdeploy_space" "%[1]s" {
  name                  = "%[1]s"
  space_managers_teams  = ["teams-everyone"]
  is_task_queue_stopped = true
}

resource "octopusdeploy_environment" "%[1]s_other" {
  name     = "%[1]s-other"
  space_id = octopusdeploy_space.%[1]s.id
}

resource "octopusdeploy_argocd_gateway" "%[1]s_first" {
  name            = "%[1]s gateway"
  client_id       = "%[2]s"
  environment_ids = [octopusdeploy_environment.%[1]s_first.id]
}

resource "octopusdeploy_argocd_gateway" "%[1]s_second" {
  space_id                      = octopusdeploy_space.%[1]s.id
  name                          = "%[1]s gateway"
  client_id                     = "%[2]s"
  environment_ids               = [octopusdeploy_environment.%[1]s_other.id]
  preserve_authentication_token = true

  depends_on = [octopusdeploy_argocd_gateway.%[1]s_first]
}
`, resourceID, clientID)
}

// testAccArgoCDGatewayDuplicateNameConfig asks for two gateways sharing a name,
// which the space refuses.
func testAccArgoCDGatewayDuplicateNameConfig(resourceID string) string {
	return testAccArgoCDGatewayFixtures(resourceID) + fmt.Sprintf(`
resource "octopusdeploy_argocd_gateway" "%[1]s_first" {
  name            = "%[1]s shared"
  client_id       = "%[2]s"
  environment_ids = [octopusdeploy_environment.%[1]s_first.id]
}

resource "octopusdeploy_argocd_gateway" "%[1]s_second" {
  name            = "%[1]s shared"
  client_id       = "%[3]s"
  environment_ids = [octopusdeploy_environment.%[1]s_first.id]
}
`, resourceID, uuid.NewString(), uuid.NewString())
}
