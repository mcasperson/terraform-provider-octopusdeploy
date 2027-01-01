package octopusdeploy_framework

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/machines"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

const webAppTargetAddress = "octopusdeploy_azure_web_app_deployment_target.test"

type webAppFixture struct {
	name string
	id   string
}

func newWebAppFixture() *webAppFixture {
	return &webAppFixture{name: acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)}
}

// config describes a target next to an environment, an account, a tenant and a worker pool. The attributes are HCL.
func (f *webAppFixture) config(attributes ...string) string {
	text := strings.Join(attributes, "\n  ")
	for name, value := range map[string]string{
		"name": fmt.Sprintf("%q", f.name), "roles": `["web"]`, "account_id": "octopusdeploy_azure_openid_connect.test.id",
		"resource_group_name": `"rg"`, "web_app_name": `"shop"`,
	} {
		if !regexp.MustCompile(`(?m)^\s*` + name + ` = `).MatchString(text) {
			text += fmt.Sprintf("\n  %s = %s", name, value)
		}
	}
	return fmt.Sprintf(`
resource "octopusdeploy_environment" "test" {
  name = "%[1]s"
}
resource "octopusdeploy_static_worker_pool" "test" {
  name = "%[1]s"
}
resource "octopusdeploy_tenant" "test" {
  name = "%[1]s"
}
resource "octopusdeploy_azure_openid_connect" "test" {
  name            = "%[1]s"
  application_id  = "00000000-1111-2222-3333-444444444444"
  subscription_id = "00000000-1111-2222-3333-444444444444"
  tenant_id       = "00000000-1111-2222-3333-444444444444"
}
resource "octopusdeploy_azure_web_app_deployment_target" "test" {
  environments = [octopusdeploy_environment.test.id]
  depends_on   = [octopusdeploy_static_worker_pool.test, octopusdeploy_tenant.test]
  %[2]s
}
`, f.name, text)
}

func (f *webAppFixture) test(t *testing.T, steps ...resource.TestStep) {
	t.Helper()
	resource.Test(t, resource.TestCase{
		CheckDestroy:             testAccAzureWebAppDeploymentTargetCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps:                    steps,
	})
}

func (f *webAppFixture) saveID() resource.TestCheckFunc {
	return resource.TestCheckResourceAttrWith(webAppTargetAddress, "id", func(value string) error {
		f.id = value
		return nil
	})
}

// holds compares the endpoint in Octopus. A value that is an address stands for the ID of that resource.
func (f *webAppFixture) holds(t *testing.T, values map[string]string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		endpoint := octopusDocument(t, "machines/"+f.id, nil)["Endpoint"].(map[string]any)
		for name, expected := range values {
			if other, ok := s.RootModule().Resources[expected]; ok {
				expected = other.Primary.ID
			}
			if held, _ := endpoint[name].(string); held != expected {
				return fmt.Errorf("Octopus holds %s %q instead of %q", name, held, expected)
			}
		}
		return nil
	}
}

func webAppAction(action plancheck.ResourceActionType, checks ...plancheck.PlanCheck) resource.ConfigPlanChecks {
	return resource.ConfigPlanChecks{PreApply: append([]plancheck.PlanCheck{plancheck.ExpectResourceAction(webAppTargetAddress, action)}, checks...)}
}

// A write replaces the whole target. It used the plan for what the configuration does not name, so a target that was
// disabled and limited to a tenant after the plan was opened again, and deployed to production instead of its slot.
func TestAccWebAppTargetUpdateKeepsWhatItDoesNotName(t *testing.T) {
	t.Parallel()
	f := newWebAppFixture()
	var tenantID, workerPoolID string
	f.test(t,
		resource.TestStep{
			Config: f.config(),
			Check: resource.ComposeTestCheckFunc(f.saveID(), func(s *terraform.State) error {
				tenantID = s.RootModule().Resources["octopusdeploy_tenant.test"].Primary.ID
				workerPoolID = s.RootModule().Resources["octopusdeploy_static_worker_pool.test"].Primary.ID
				return nil
			}),
		},
		resource.TestStep{
			Config: f.config(`roles = ["web", "api"]`),
			ConfigPlanChecks: webAppAction(plancheck.ResourceActionUpdate, betweenPlanAndApply(func() error {
				octopusDocument(t, "machines/"+f.id, func(document map[string]any) {
					document["IsDisabled"] = true
					document["TenantIds"] = []string{tenantID}
					document["TenantedDeploymentParticipation"] = "Tenanted"
					document["Endpoint"].(map[string]any)["WebAppSlotName"] = "staging"
					document["Endpoint"].(map[string]any)["DefaultWorkerPoolId"] = workerPoolID
				})
				return nil
			})),
			// The next plan shows the slot, which the configuration does not have.
			ExpectNonEmptyPlan: true,
			Check: resource.ComposeTestCheckFunc(
				f.holds(t, map[string]string{"WebAppSlotName": "staging", "DefaultWorkerPoolId": "octopusdeploy_static_worker_pool.test"}),
				func(*terraform.State) error {
					document := octopusDocument(t, "machines/"+f.id, nil)
					if tenants, _ := document["TenantIds"].([]any); document["IsDisabled"] != true || document["TenantedDeploymentParticipation"] != "Tenanted" || len(tenants) != 1 {
						return fmt.Errorf("the target was opened again: %v %v %v", document["IsDisabled"], document["TenantedDeploymentParticipation"], tenants)
					}
					return nil
				}),
		},
		resource.TestStep{
			Config:           f.config(`roles = ["web", "api"]`),
			ConfigPlanChecks: webAppAction(plancheck.ResourceActionUpdate),
			Check:            f.holds(t, map[string]string{"WebAppSlotName": "", "DefaultWorkerPoolId": "octopusdeploy_static_worker_pool.test"}),
		},
	)
}

// A step reads a slot from the name of the web app and then ignores the slot of the target.
func TestAccWebAppTargetRefusesWhilePlanning(t *testing.T) {
	t.Parallel()
	f := newWebAppFixture()
	refused := func(message string, attributes ...string) resource.TestStep {
		return resource.TestStep{Config: f.config(attributes...), PlanOnly: true, ExpectError: regexp.MustCompile(message)}
	}
	f.test(t,
		refused(`ignores\s+web_app_slot_name`, `web_app_name = "shop/"`, `web_app_slot_name = "staging"`),
		refused(`ignores\s+web_app_slot_name`, `web_app_name = "shop(blue)"`, `web_app_slot_name = "staging"`),
		refused("must not be blank", `web_app_slot_name = " "`),
		refused("must not be blank", `roles = ["web", ""]`),
		refused("looks like a date", `web_app_name = "2024-01-01T00:00:00Z"`),
		resource.TestStep{Config: f.config()},
	)
}

func TestAccWebAppTargetRefusesASlotKnownDuringTheApply(t *testing.T) {
	t.Parallel()
	f := newWebAppFixture()
	name := "\nresource \"terraform_data\" \"name\" {\n  input = \"shop/\"\n}\n"
	f.test(t,
		resource.TestStep{
			Config:      f.config(`web_app_name = terraform_data.name.output`, `web_app_slot_name = "staging"`) + name,
			ExpectError: regexp.MustCompile(`ignores\s+web_app_slot_name`),
		},
		resource.TestStep{Config: f.config(`web_app_slot_name = "staging"`)},
	)
}

// Octopus stored an account ID in lower case, and then refused every deployment because it did not find the account.
func TestAccWebAppTargetCorrectsTheAccountID(t *testing.T) {
	t.Parallel()
	f := newWebAppFixture()
	lower := `account_id = lower(octopusdeploy_azure_openid_connect.test.id)`
	correct := f.holds(t, map[string]string{"AccountId": "octopusdeploy_azure_openid_connect.test"})
	f.test(t,
		resource.TestStep{Config: f.config(lower), Check: resource.ComposeTestCheckFunc(f.saveID(), correct)},
		resource.TestStep{
			// This is what an older version of the provider stored.
			PreConfig: func() {
				octopusDocument(t, "machines/"+f.id, func(document map[string]any) {
					endpoint := document["Endpoint"].(map[string]any)
					endpoint["AccountId"] = strings.ToLower(endpoint["AccountId"].(string))
				})
			},
			Config:           f.config(lower),
			ConfigPlanChecks: webAppAction(plancheck.ResourceActionUpdate),
			Check:            correct,
		},
		resource.TestStep{Config: f.config(`account_id = "My account"`), ExpectError: regexp.MustCompile(`holds\s+no\s+account`)},
		resource.TestStep{Config: f.config()},
	)
}

func TestAccWebAppTargetWorkerPool(t *testing.T) {
	t.Parallel()
	f := newWebAppFixture()
	held := f.holds(t, map[string]string{"DefaultWorkerPoolId": "octopusdeploy_static_worker_pool.test"})
	f.test(t,
		resource.TestStep{
			Config: f.config(`default_worker_pool_id = lower(octopusdeploy_static_worker_pool.test.id)`),
			Check:  resource.ComposeTestCheckFunc(f.saveID(), held),
		},
		resource.TestStep{Config: f.config(`roles = ["api"]`), Check: held},
		resource.TestStep{
			Config:           f.config(`roles = ["api"]`, `default_worker_pool_id = ""`),
			ConfigPlanChecks: webAppAction(plancheck.ResourceActionUpdate),
			Check:            f.holds(t, map[string]string{"DefaultWorkerPoolId": ""}),
		},
	)
}

// Octopus sorts the lists, ignores case and trims texts. Every step fails when the next plan is not empty.
func TestAccWebAppTargetReachesAnEmptyPlan(t *testing.T) {
	t.Parallel()
	f := newWebAppFixture()
	f.test(t,
		resource.TestStep{
			Config: f.config(
				fmt.Sprintf(`name = "  %s "`, f.name), `roles = ["zeta", " Beta ", "alpha", "ZETA"]`,
				`resource_group_name = " rg "`, `web_app_name = " shop "`, `web_app_slot_name = " staging "`,
				`tenants = [lower(octopusdeploy_tenant.test.id)]`,
				`space_id = lower(octopusdeploy_environment.test.space_id)`),
			Check: resource.ComposeTestCheckFunc(f.saveID(), f.holds(t, map[string]string{"WebAppName": "shop", "WebAppSlotName": "staging"})),
		},
		// The mode follows from the tenants. Octopus refused this update.
		resource.TestStep{
			Config: f.config(`tenants = []`),
			Check:  resource.TestCheckResourceAttr(webAppTargetAddress, "tenanted_deployment_participation", "Untenanted"),
		},
	)
}

func TestAccWebAppTargetAlreadyDeleted(t *testing.T) {
	t.Parallel()
	f := newWebAppFixture()
	f.test(t,
		resource.TestStep{Config: f.config(), Check: f.saveID()},
		resource.TestStep{
			Config:  f.config(),
			Destroy: true,
			ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{betweenPlanAndApply(func() error {
				return machines.DeleteByID(octoClient, octoClient.GetSpaceID(), f.id)
			})}},
		},
	)
}

// A new space_id replaces the target, and the new one would be enabled when only Octopus holds that it is disabled.
func TestAccWebAppTargetInAnotherSpace(t *testing.T) {
	t.Parallel()
	space := NewTestSpace(t)
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	config := func(spaceID string, attributes string) string {
		return fmt.Sprintf(`
resource "octopusdeploy_environment" "test" {
  name     = "%[1]s"
  space_id = "%[2]s"
}
resource "octopusdeploy_azure_openid_connect" "test" {
  name            = "%[1]s"
  space_id        = "%[2]s"
  application_id  = "00000000-1111-2222-3333-444444444444"
  subscription_id = "00000000-1111-2222-3333-444444444444"
  tenant_id       = "00000000-1111-2222-3333-444444444444"
}
resource "octopusdeploy_azure_web_app_deployment_target" "test" {
  name                = "%[1]s"
  space_id            = "%[3]s"
  account_id          = octopusdeploy_azure_openid_connect.test.id
  environments        = [octopusdeploy_environment.test.id]
  roles               = ["web"]
  resource_group_name = "rg"
  web_app_name        = "shop"
  %[4]s
}`, name, space.ID, spaceID, attributes)
	}
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{Config: config(space.ID, "is_disabled = true")},
			{
				ResourceName:            webAppTargetAddress,
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"has_latest_calamari", "health_status", "status_summary"},
				ImportStateIdFunc: func(s *terraform.State) (string, error) {
					return space.ID + ":" + s.RootModule().Resources[webAppTargetAddress].Primary.ID, nil
				},
			},
			{Config: config(octoClient.GetSpaceID(), ""), PlanOnly: true, ExpectError: regexp.MustCompile(`would\s+lose`)},
			{Config: config(space.ID, "is_disabled = true")},
		},
	})
}
