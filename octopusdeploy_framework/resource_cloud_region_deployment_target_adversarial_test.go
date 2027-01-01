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

const cloudRegionTargetAddress = "octopusdeploy_cloud_region_deployment_target.test"

type cloudRegionFixture struct {
	name string
	id   string
}

func newCloudRegionFixture() *cloudRegionFixture {
	return &cloudRegionFixture{name: acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)}
}

// config describes a target next to an environment, a tenant and a worker pool. The attributes are HCL.
func (f *cloudRegionFixture) config(attributes ...string) string {
	text := strings.Join(attributes, "\n  ")
	for name, value := range map[string]string{"name": fmt.Sprintf("%q", f.name), "roles": `["web"]`} {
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
resource "octopusdeploy_cloud_region_deployment_target" "test" {
  environments = [octopusdeploy_environment.test.id]
  depends_on   = [octopusdeploy_static_worker_pool.test, octopusdeploy_tenant.test]
  %[2]s
}
`, f.name, text)
}

func (f *cloudRegionFixture) test(t *testing.T, steps ...resource.TestStep) {
	t.Helper()
	resource.Test(t, resource.TestCase{
		CheckDestroy:             testAccCloudRegionDeploymentTargetCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps:                    steps,
	})
}

func (f *cloudRegionFixture) saveID() resource.TestCheckFunc {
	return resource.TestCheckResourceAttrWith(cloudRegionTargetAddress, "id", func(value string) error {
		f.id = value
		return nil
	})
}

// holdsPool compares the worker pool in Octopus with a resource, or with no pool when the address is empty.
func (f *cloudRegionFixture) holdsPool(t *testing.T, address string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		expected := ""
		if address != "" {
			expected = s.RootModule().Resources[address].Primary.ID
		}
		if held, _ := octopusDocument(t, "machines/"+f.id, nil)["Endpoint"].(map[string]any)["DefaultWorkerPoolId"].(string); held != expected {
			return fmt.Errorf("Octopus holds the worker pool %q instead of %q", held, expected)
		}
		return nil
	}
}

func cloudRegionAction(action plancheck.ResourceActionType, checks ...plancheck.PlanCheck) resource.ConfigPlanChecks {
	return resource.ConfigPlanChecks{PreApply: append([]plancheck.PlanCheck{plancheck.ExpectResourceAction(cloudRegionTargetAddress, action)}, checks...)}
}

// A write replaces the whole target. It used the plan for what the configuration does not name, so a target that was
// disabled and limited to a tenant after the plan was opened again, and its steps ran on the Octopus Server instead of
// its worker pool.
func TestAccCloudRegionTargetUpdateKeepsWhatItDoesNotName(t *testing.T) {
	t.Parallel()
	f := newCloudRegionFixture()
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
			Config: f.config(`roles = ["api", "web"]`),
			ConfigPlanChecks: cloudRegionAction(plancheck.ResourceActionUpdate, betweenPlanAndApply(func() error {
				octopusDocument(t, "machines/"+f.id, func(document map[string]any) {
					document["IsDisabled"] = true
					document["TenantIds"] = []string{tenantID}
					document["TenantedDeploymentParticipation"] = "Tenanted"
					document["Endpoint"].(map[string]any)["DefaultWorkerPoolId"] = workerPoolID
				})
				return nil
			})),
			// The next plan shows the pool, which the configuration does not have.
			ExpectNonEmptyPlan: true,
			Check: resource.ComposeTestCheckFunc(
				f.holdsPool(t, "octopusdeploy_static_worker_pool.test"),
				func(*terraform.State) error {
					document := octopusDocument(t, "machines/"+f.id, nil)
					if tenants, _ := document["TenantIds"].([]any); document["IsDisabled"] != true || document["TenantedDeploymentParticipation"] != "Tenanted" || len(tenants) != 1 {
						return fmt.Errorf("the target was opened again: %v %v %v", document["IsDisabled"], document["TenantedDeploymentParticipation"], tenants)
					}
					return nil
				}),
		},
		resource.TestStep{
			Config:           f.config(`roles = ["api", "web"]`),
			ConfigPlanChecks: cloudRegionAction(plancheck.ResourceActionUpdate),
			Check:            f.holdsPool(t, ""),
		},
	)
}

// Octopus stores any text as the worker pool. A blank one means that steps run on the default worker pool.
func TestAccCloudRegionTargetRefusesWhilePlanning(t *testing.T) {
	t.Parallel()
	f := newCloudRegionFixture()
	refused := func(message string, attributes ...string) resource.TestStep {
		return resource.TestStep{Config: f.config(attributes...), PlanOnly: true, ExpectError: regexp.MustCompile(message)}
	}
	f.test(t,
		refused(`not\s+the\s+ID\s+of\s+a\s+worker\s+pool`, `default_worker_pool_id = " "`),
		refused(`not\s+the\s+ID\s+of\s+a\s+worker\s+pool`, `default_worker_pool_id = " WorkerPools-1 "`),
		refused(`not\s+the\s+ID\s+of\s+a\s+worker\s+pool`, `default_worker_pool_id = "Default Worker Pool"`),
		refused("must not be blank", `roles = ["web", ""]`),
		refused(`is\s+Untenanted`, `tenanted_deployment_participation = "Untenanted"`, `tenants = ["Tenants-1"]`),
		resource.TestStep{Config: f.config()},
	)
}

func TestAccCloudRegionTargetRefusesABlankPoolKnownDuringTheApply(t *testing.T) {
	t.Parallel()
	f := newCloudRegionFixture()
	pool := "\nresource \"terraform_data\" \"pool\" {\n  input = \" \"\n}\n"
	f.test(t,
		resource.TestStep{
			Config:      f.config(`default_worker_pool_id = terraform_data.pool.output`) + pool,
			ExpectError: regexp.MustCompile(`not\s+the\s+ID\s+of\s+a\s+worker\s+pool`),
		},
		resource.TestStep{Config: f.config()},
	)
}

func TestAccCloudRegionTargetWorkerPool(t *testing.T) {
	t.Parallel()
	f := newCloudRegionFixture()
	const pool = "octopusdeploy_static_worker_pool.test"
	named := `default_worker_pool_id = octopusdeploy_static_worker_pool.test.id`
	f.test(t,
		resource.TestStep{
			Config: f.config(`default_worker_pool_id = lower(octopusdeploy_static_worker_pool.test.id)`),
			Check:  resource.ComposeTestCheckFunc(f.saveID(), f.holdsPool(t, pool)),
		},
		resource.TestStep{Config: f.config(named), ConfigPlanChecks: cloudRegionAction(plancheck.ResourceActionNoop)},
		resource.TestStep{
			// This is what an older version of the provider stored. No step could find this pool.
			PreConfig: func() {
				octopusDocument(t, "machines/"+f.id, func(document map[string]any) {
					endpoint := document["Endpoint"].(map[string]any)
					endpoint["DefaultWorkerPoolId"] = " " + endpoint["DefaultWorkerPoolId"].(string) + " "
				})
			},
			Config:           f.config(named),
			ConfigPlanChecks: cloudRegionAction(plancheck.ResourceActionUpdate),
			Check:            f.holdsPool(t, pool),
		},
		resource.TestStep{
			Config:           f.config(),
			ConfigPlanChecks: cloudRegionAction(plancheck.ResourceActionUpdate),
			Check:            f.holdsPool(t, ""),
		},
	)
}

// Octopus sorts the lists, ignores case and trims texts. Every step fails when the next plan is not empty.
func TestAccCloudRegionTargetReachesAnEmptyPlan(t *testing.T) {
	t.Parallel()
	f := newCloudRegionFixture()
	f.test(t,
		resource.TestStep{
			Config: f.config(
				fmt.Sprintf(`name = "  %s "`, f.name), `roles = ["zeta", " Beta ", "alpha", "ZETA"]`,
				`tenants = [lower(octopusdeploy_tenant.test.id)]`,
				`space_id = lower(octopusdeploy_environment.test.space_id)`,
				"endpoint {\n    communication_style    = \"None\"\n    default_worker_pool_id = \"WorkerPools-1\"\n  }"),
			Check: f.saveID(),
		},
		// The mode follows from the tenants. Octopus refused this update.
		resource.TestStep{
			Config: f.config(`tenants = []`),
			Check:  resource.TestCheckResourceAttr(cloudRegionTargetAddress, "tenanted_deployment_participation", "Untenanted"),
		},
	)
}

func TestAccCloudRegionTargetAlreadyDeleted(t *testing.T) {
	t.Parallel()
	f := newCloudRegionFixture()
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
func TestAccCloudRegionTargetInAnotherSpace(t *testing.T) {
	t.Parallel()
	space := NewTestSpace(t)
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	config := func(spaceID string, attributes string) string {
		return fmt.Sprintf(`
resource "octopusdeploy_environment" "test" {
  name     = "%[1]s"
  space_id = "%[2]s"
}
resource "octopusdeploy_cloud_region_deployment_target" "test" {
  name         = "%[1]s"
  space_id     = "%[3]s"
  environments = [octopusdeploy_environment.test.id]
  roles        = ["web"]
  %[4]s
}`, name, space.ID, spaceID, attributes)
	}
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{Config: config(space.ID, "is_disabled = true")},
			{
				ResourceName:      cloudRegionTargetAddress,
				ImportState:       true,
				ImportStateVerify: true,
				ImportStateIdFunc: func(s *terraform.State) (string, error) {
					return space.ID + ":" + s.RootModule().Resources[cloudRegionTargetAddress].Primary.ID, nil
				},
			},
			{Config: config(octoClient.GetSpaceID(), ""), PlanOnly: true, ExpectError: regexp.MustCompile(`would\s+lose`)},
			{Config: config(space.ID, "is_disabled = true")},
		},
	})
}
