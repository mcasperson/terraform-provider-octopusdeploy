package octopusdeploy_framework

import (
	"fmt"
	"net/http/httptest"
	"net/url"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/machines"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/require"
)

const cloudServiceAddress = "octopusdeploy_azure_cloud_service_deployment_target.test"

type cloudServiceTest struct {
	octopus *azureCloudServiceOctopus
	address string
	name    string
	id      string
}

func newCloudServiceTest(t *testing.T) *cloudServiceTest {
	t.Helper()
	TestAccPreCheck(t)
	target, err := url.Parse(strings.TrimSuffix(os.Getenv("OCTOPUS_URL"), "/"))
	require.NoError(t, err)
	octopus := newAzureCloudServiceOctopus(target, azureCloudServiceSupported)
	server := httptest.NewServer(octopus)
	t.Cleanup(server.Close)
	return &cloudServiceTest{octopus: octopus, address: server.URL, name: acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)}
}

// hcl describes a target next to two environments, two tenants and an account. The attributes are HCL.
func (c *cloudServiceTest) hcl(attributes ...string) string {
	return fmt.Sprintf(`
provider "octopusdeploy" {
  address = "%[1]s"
  api_key = "%[2]s"
}
resource "octopusdeploy_environment" "test" {
  count = 2
  name  = "%[3]s ${count.index}"
}
resource "octopusdeploy_tenant" "test" {
  count = 2
  name  = "%[3]s ${count.index}"
}
resource "octopusdeploy_azure_subscription_account" "test" {
  name            = "%[3]s"
  subscription_id = "00000000-0000-0000-0000-000000000000"
}
resource "octopusdeploy_azure_cloud_service_deployment_target" "test" {
  depends_on = [octopusdeploy_environment.test, octopusdeploy_tenant.test]
  account_id = octopusdeploy_azure_subscription_account.test.id
  %[4]s
}
`, c.address, os.Getenv("OCTOPUS_APIKEY"), c.name, strings.Join(attributes, "\n  "))
}

func (c *cloudServiceTest) target(attributes ...string) string {
	return c.hcl(append([]string{
		fmt.Sprintf("name = %q", c.name), `cloud_service_name = "service"`, `storage_account_name = "storage"`,
		`environments = [octopusdeploy_environment.test[0].id]`}, attributes...)...)
}

func (c *cloudServiceTest) saveID(s *terraform.State) error {
	c.id = s.RootModule().Resources[cloudServiceAddress].Primary.ID
	return nil
}

// stillThere fails when Octopus no longer holds the target that saveID saw.
func (c *cloudServiceTest) stillThere(t *testing.T) func() {
	return func() {
		held, err := machines.GetByID(octoClient, octoClient.GetSpaceID(), c.id)
		require.NoError(t, err)
		require.Equal(t, c.id, held.GetID())
	}
}

func (c *cloudServiceTest) run(t *testing.T, steps ...resource.TestStep) {
	t.Helper()
	resource.Test(t, resource.TestCase{ProtoV6ProviderFactories: ProtoV6ProviderFactories(), Steps: steps})
}

func cloudServiceAction(action plancheck.ResourceActionType, checks ...plancheck.PlanCheck) resource.ConfigPlanChecks {
	return resource.ConfigPlanChecks{PreApply: append([]plancheck.PlanCheck{plancheck.ExpectResourceAction(cloudServiceAddress, action)}, checks...)}
}

// Octopus still updates these targets after it stopped creating them. A replacement deleted the target and then failed,
// and nothing could bring it back. A space ID in another case was enough for that.
func TestAccAzureCloudServiceTargetIsNotReplacedWhenOctopusCannotCreateIt(t *testing.T) {
	t.Parallel()
	c := newCloudServiceTest(t)
	retired := func() { c.octopus.use(azureCloudServiceRetired) }
	c.run(t,
		resource.TestStep{Config: c.target(`roles = ["web"]`), Check: c.saveID},
		resource.TestStep{
			PreConfig:        retired,
			Config:           c.target(`roles = ["web"]`, `space_id = lower(octopusdeploy_environment.test[0].space_id)`),
			ConfigPlanChecks: cloudServiceAction(plancheck.ResourceActionNoop),
		},
		resource.TestStep{Config: c.target(`roles = ["web"]`, `space_id = "Spaces-999999"`), ExpectError: regexp.MustCompile("would\\s+be\\s+deleted")},
		resource.TestStep{PreConfig: c.stillThere(t), Config: c.target(`roles = ["web"]`), Taint: []string{cloudServiceAddress}, ExpectError: regexp.MustCompile("would\\s+be\\s+deleted")},
		resource.TestStep{PreConfig: c.stillThere(t), RefreshState: true, ExpectNonEmptyPlan: true, ExpectError: regexp.MustCompile("cannot\\s+create")},
	)
}

func TestAccAzureCloudServiceTargetIsUpdatedAfterOctopusStoppedCreatingIt(t *testing.T) {
	t.Parallel()
	c := newCloudServiceTest(t)
	c.run(t,
		resource.TestStep{Config: c.target(`roles = ["web"]`, `slot = "Staging"`), Check: c.saveID},
		resource.TestStep{
			PreConfig:        func() { c.octopus.use(azureCloudServiceRetired) },
			Config:           c.target(`roles = ["web"]`, `slot = "Production"`, `swap_if_possible = true`),
			ConfigPlanChecks: cloudServiceAction(plancheck.ResourceActionUpdate),
			Check: func(*terraform.State) error {
				if held := c.octopus.endpoint(c.id); held["Slot"] != "Production" || held["SwapIfPossible"] != true {
					return fmt.Errorf("Octopus holds %v", held)
				}
				return nil
			},
		},
	)
}

// Without the shim, this is what every current server does.
func TestAccAzureCloudServiceTargetIsRefusedWhilePlanning(t *testing.T) {
	t.Parallel()
	c := newCloudServiceTest(t)
	c.octopus.use(azureCloudServiceRemoved)
	refused := func(message string, attributes ...string) resource.TestStep {
		return resource.TestStep{Config: c.target(attributes...), PlanOnly: true, ExpectError: regexp.MustCompile(message)}
	}
	c.run(t,
		refused("2026.2.4271\\s+cannot\\s+create", `roles = ["web"]`),
		refused("must not be blank", `roles = ["web", ""]`),
		refused("must not be blank", `roles = ["web"]`, `tenants = [""]`),
		refused("pipe", `roles = ["a|b"]`),
	)
	require.Zero(t, c.octopus.writeCount())

	c.octopus.use(azureCloudServiceSupported)
	c.run(t,
		refused("is\\s+Untenanted", `roles = ["web"]`, `tenanted_deployment_participation = "Untenanted"`, `tenants = octopusdeploy_tenant.test[*].id`),
		refused("is\\s+Tenanted", `roles = ["web"]`, `tenanted_deployment_participation = "Tenanted"`),
	)
}

// The upgrade of Octopus turns the target into a cloud region. The read failed on that, which blocked every plan of the
// configuration and also the destroy.
func TestAccAzureCloudServiceTargetConvertedByAnUpgrade(t *testing.T) {
	t.Parallel()
	c := newCloudServiceTest(t)
	c.run(t,
		resource.TestStep{Config: c.target(`roles = ["web"]`, `slot = "Staging"`), Check: c.saveID},
		resource.TestStep{
			PreConfig:        func() { c.octopus.use(azureCloudServiceRemoved) },
			Config:           c.target(`roles = ["web"]`, `slot = "Staging"`),
			ConfigPlanChecks: cloudServiceAction(plancheck.ResourceActionNoop),
			Check:            resource.TestCheckResourceAttr(cloudServiceAddress, "cloud_service_name", "service"),
		},
		// The update fails and leaves the target alone.
		resource.TestStep{Config: c.target(`roles = ["web", "api"]`, `slot = "Staging"`), ExpectError: regexp.MustCompile("cannot\\s+be\\s+updated")},
		resource.TestStep{
			PreConfig: c.stillThere(t),
			// This kept the plan of the destroy from being made in the first version of the fix.
			Config: c.target(`roles = ["web", "api"]`), PlanOnly: true, ExpectNonEmptyPlan: true,
		},
	)
	_, err := machines.GetByID(octoClient, octoClient.GetSpaceID(), c.id)
	require.Error(t, err, "the destroy must delete the cloud region")
}

func TestAccAzureCloudServiceTargetConvertedBetweenPlanAndApply(t *testing.T) {
	t.Parallel()
	c := newCloudServiceTest(t)
	c.run(t,
		resource.TestStep{Config: c.target(`roles = ["web"]`), Check: c.saveID},
		resource.TestStep{
			Config: c.target(`roles = ["api"]`),
			ConfigPlanChecks: cloudServiceAction(plancheck.ResourceActionUpdate, betweenPlanAndApply(func() error {
				c.octopus.use(azureCloudServiceRemoved)
				return nil
			})),
			ExpectError: regexp.MustCompile("into\\s+a\\s+cloud\\s+region"),
		},
	)
}

// An update wrote the values of the plan for what the configuration does not name, and enabled a target that was disabled
// after the plan.
func TestAccAzureCloudServiceTargetUpdateKeepsWhatItDoesNotName(t *testing.T) {
	t.Parallel()
	c := newCloudServiceTest(t)
	c.run(t,
		resource.TestStep{Config: c.target(`roles = ["web"]`), Check: c.saveID},
		resource.TestStep{
			Config: c.target(`roles = ["web", "api"]`),
			ConfigPlanChecks: cloudServiceAction(plancheck.ResourceActionUpdate, betweenPlanAndApply(func() error {
				tenant := octopusDocument(t, "tenants?partialName="+c.name, nil)["Items"].([]any)[0].(map[string]any)
				octopusDocument(t, "machines/"+c.id, func(document map[string]any) {
					document["IsDisabled"] = true
					document["TenantIds"] = []any{tenant["Id"]}
					document["TenantedDeploymentParticipation"] = "Tenanted"
				})
				return nil
			})),
			Check: func(*terraform.State) error {
				held := octopusDocument(t, "machines/"+c.id, nil)
				if held["IsDisabled"] != true || held["TenantedDeploymentParticipation"] != "Tenanted" || len(held["TenantIds"].([]any)) != 1 || len(held["Roles"].([]any)) != 2 {
					return fmt.Errorf("Octopus holds %v", held)
				}
				return nil
			},
		},
	)
}

// Every step of the test fails when the next plan is not empty.
func TestAccAzureCloudServiceTargetReachesAnEmptyPlan(t *testing.T) {
	t.Parallel()
	c := newCloudServiceTest(t)
	c.run(t,
		resource.TestStep{
			Config: c.hcl(fmt.Sprintf(`name = "  %s "`, c.name), `cloud_service_name = " service "`, `storage_account_name = "storage "`, `slot = " Staging"`,
				`environments = reverse(sort(octopusdeploy_environment.test[*].id))`, `tenants = reverse(sort(octopusdeploy_tenant.test[*].id))`,
				`roles = ["zeta", " Beta ", "alpha", "ZETA"]`, `default_worker_pool_id = "workerpools-1"`),
			Check: resource.TestCheckResourceAttr(cloudServiceAddress, "tenanted_deployment_participation", "Tenanted"),
		},
	)
}

func TestAccAzureCloudServiceTargetAlreadyDeleted(t *testing.T) {
	t.Parallel()
	c := newCloudServiceTest(t)
	c.run(t,
		resource.TestStep{Config: c.target(`roles = ["web"]`), Check: c.saveID},
		resource.TestStep{
			ResourceName:      cloudServiceAddress,
			ImportState:       true,
			ImportStateVerify: true,
			ImportStateIdFunc: func(s *terraform.State) (string, error) {
				target := s.RootModule().Resources[cloudServiceAddress].Primary
				return strings.ToLower(target.Attributes["space_id"] + ":" + target.ID), nil
			},
		},
		resource.TestStep{
			Config:  c.target(`roles = ["web"]`),
			Destroy: true,
			ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{betweenPlanAndApply(func() error {
				return machines.DeleteByID(octoClient, octoClient.GetSpaceID(), c.id)
			})}},
		},
	)
}
