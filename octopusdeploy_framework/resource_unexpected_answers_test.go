package octopusdeploy_framework

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/deploymentfreezes"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/projects"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/spaces"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/tenants"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/require"
)

const tenantProjectPrefix = "octopusdeploy_tenant_project.test"

func connectedTenantConfig(name, environments, extra string) string {
	return projectSettingsConfig(name, `tenanted_deployment_participation = "TenantedOrUntenanted"`) + fmt.Sprintf(`
resource "octopusdeploy_environment" "test" {
  name = %[1]q
}

resource "octopusdeploy_tenant" "test" {
  name = %[1]q
}

resource "octopusdeploy_tenant_project" "test" {
  tenant_id  = octopusdeploy_tenant.test.id
  project_id = octopusdeploy_project.test.id
  %[2]s
}
%[3]s`, name, environments, extra)
}

// Issue #286: an import ID with too few parts crashed the provider, and a project that the tenant is not connected to was
// taken for one without environments.
func TestAccTenantProjectImportAndDisconnect(t *testing.T) {
	t.Parallel()
	name := projectSettingsName()
	const connected = "environment_ids = [octopusdeploy_environment.test.id]"
	config := connectedTenantConfig(name, connected, "")

	var tenantID, projectID string
	refused := func(id, message string) resource.TestStep {
		return resource.TestStep{Config: config, ResourceName: tenantProjectPrefix, ImportState: true, ImportStateId: id, ExpectError: regexp.MustCompile(message)}
	}
	imported := func(id func() string, message string) resource.TestStep {
		step := resource.TestStep{Config: config, ResourceName: tenantProjectPrefix, ImportState: true,
			ImportStateIdFunc: func(*terraform.State) (string, error) { return id(), nil }}
		if message == "" {
			step.ImportStateVerify = true
		} else {
			step.ExpectError = regexp.MustCompile(message)
		}
		return step
	}
	space := octoClient.GetSpaceID()

	runProjectSettingsTest(t,
		resource.TestStep{Config: config, Check: resource.ComposeTestCheckFunc(
			readFailureID("octopusdeploy_tenant.test", &tenantID), readFailureID("octopusdeploy_project.test", &projectID))},
		refused("Spaces-1", "Incorrect import identifier"),
		refused("Tenants-1:Projects-1", "Incorrect import identifier"),
		refused("Spaces-1:Tenants-1:", "Incorrect import identifier"),
		refused("Spaces-1:Tenants-1:Projects-1:x", "Incorrect import identifier"),
		imported(func() string { return space + ":" + tenantID + ":Projects-999999" }, "Cannot import non-existent remote object"),
		imported(func() string { return space + ":" + tenantID + ":" + projectID }, ""),
		imported(func() string { return strings.ToLower(space + ":" + tenantID + ":" + projectID) }, ""),
		resource.TestStep{
			PreConfig: func() {
				tenant, err := tenants.GetByID(octoClient, space, tenantID)
				require.NoError(t, err)
				tenant.ProjectEnvironments = map[string][]string{}
				_, err = tenants.Update(octoClient, tenant)
				require.NoError(t, err)
			},
			Config: config,
			ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
				plancheck.ExpectResourceAction(tenantProjectPrefix, plancheck.ResourceActionCreate),
			}},
			Check: resource.TestCheckResourceAttr(tenantProjectPrefix, "environment_ids.#", "1"),
		},
		// leaving the environments out again ended every plan in a change
		resource.TestStep{Config: connectedTenantConfig(name, "", ""), Check: resource.TestCheckNoResourceAttr(tenantProjectPrefix, "environment_ids.#")},
		resource.TestStep{Config: connectedTenantConfig(name, `environment_ids = ["Environments-999999"]`, ""), ExpectError: regexp.MustCompile(`do\s+not\s+exist`)},
		resource.TestStep{Config: config, Check: resource.TestCheckResourceAttr(tenantProjectPrefix, "environment_ids.#", "1")},
	)
}

// betweenPlanAndApply changes Octopus after Terraform has read it.
type betweenPlanAndApply func() error

func (change betweenPlanAndApply) CheckPlan(_ context.Context, _ plancheck.CheckPlanRequest, resp *plancheck.CheckPlanResponse) {
	resp.Error = change()
}

// The freezes were deleted in Octopus after the plan was made. Destroying a scope then wrote a freeze without an ID, and
// destroying a freeze failed.
func TestAccDestroyOfADeletedFreeze(t *testing.T) {
	t.Parallel()
	name := projectSettingsName()
	freezes := fmt.Sprintf(`
resource "octopusdeploy_deployment_freeze" "test" {
  name  = %[1]q
  start = "2040-01-01T00:00:00+00:00"
  end   = "2040-01-02T00:00:00+00:00"
}

resource "octopusdeploy_project_deployment_freeze" "test" {
  name            = "%[1]s owned"
  owner_id        = octopusdeploy_project.test.id
  environment_ids = [octopusdeploy_environment.test.id]
  start           = "2040-01-01T00:00:00+00:00"
  end             = "2040-01-02T00:00:00+00:00"
}

resource "octopusdeploy_deployment_freeze_project" "test" {
  deploymentfreeze_id = octopusdeploy_deployment_freeze.test.id
  project_id          = octopusdeploy_project.test.id
  environment_ids     = [octopusdeploy_environment.test.id]
}

resource "octopusdeploy_deployment_freeze_tenant" "test" {
  deploymentfreeze_id = octopusdeploy_deployment_freeze.test.id
  tenant_id           = octopusdeploy_tenant.test.id
  project_id          = octopusdeploy_project.test.id
  environment_id      = octopusdeploy_environment.test.id
  depends_on          = [octopusdeploy_tenant_project.test, octopusdeploy_deployment_freeze_project.test]
}`, name)
	const connected = "environment_ids = [octopusdeploy_environment.test.id]"

	var freezeID, ownedID string
	runProjectSettingsTest(t,
		resource.TestStep{Config: connectedTenantConfig(name, connected, freezes), Check: resource.ComposeTestCheckFunc(
			readFailureID("octopusdeploy_deployment_freeze.test", &freezeID), readFailureID("octopusdeploy_project_deployment_freeze.test", &ownedID))},
		resource.TestStep{
			Config: connectedTenantConfig(name, connected, ""),
			ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
				plancheck.ExpectResourceAction("octopusdeploy_deployment_freeze_tenant.test", plancheck.ResourceActionDestroy),
				betweenPlanAndApply(func() error {
					for _, id := range []string{freezeID, ownedID} {
						held, err := deploymentfreezes.GetById(octoClient, id)
						if err != nil {
							return err
						}
						if err := deploymentfreezes.Delete(octoClient, held); err != nil {
							return err
						}
					}
					return nil
				}),
			}},
		},
	)
}

// Octopus keeps the versioning strategy of a version controlled project in the repository and answers none, which crashed
// the provider when the resource was created and on every plan after a project had been converted.
func TestAccVersioningStrategyOfAVersionControlledProject(t *testing.T) {
	t.Parallel()
	server := newLocalGitServer(t)
	name := projectSettingsName()
	server.createRepository(name)
	const strategy = `
resource "octopusdeploy_project_versioning_strategy" "test" {
  project_id = octopusdeploy_project.test.id
  template   = "1.2.#{Octopus.Version.NextPatch}"
}`
	const message = `The\s+versioning\s+strategy\s+is\s+kept\s+in\s+the\s+repository`
	database, versionControlled := projectSettingsConfig(name, ""), projectSettingsConfig(name, server.block(name, "main"))

	runProjectSettingsTest(t,
		resource.TestStep{Config: database + strategy, Check: resource.TestCheckResourceAttr("octopusdeploy_project_versioning_strategy.test", "template", "1.2.#{Octopus.Version.NextPatch}")},
		// The project is converted, and the next plan creates the strategy again because Octopus holds none.
		resource.TestStep{Config: versionControlled + strategy, ExpectNonEmptyPlan: true},
		resource.TestStep{Config: versionControlled + strategy, ExpectError: regexp.MustCompile(message)},
		resource.TestStep{Config: versionControlled, Check: func(s *terraform.State) error {
			project, err := projects.GetByID(octoClient, octoClient.GetSpaceID(), s.RootModule().Resources["octopusdeploy_project.test"].Primary.ID)
			if err == nil && project.PersistenceSettings.Type() != projects.PersistenceSettingsTypeVersionControlled {
				err = fmt.Errorf("the project is not version controlled")
			}
			return err
		}},
	)
}

// The read after an update dropped its error and used the space it did not get, which crashed the provider.
func TestAccSpaceUpdateReportsAFailedRead(t *testing.T) {
	t.Parallel()
	target, err := url.Parse(os.Getenv("OCTOPUS_URL"))
	require.NoError(t, err)

	var fail, updated atomic.Bool
	forward := httputil.NewSingleHostReverseProxy(target)
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if fail.Load() && updated.Load() && r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/api/spaces/Spaces-") {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`{"ErrorMessage": "injected failure"}`))
			return
		}
		if r.Method == http.MethodPut && fail.Load() {
			updated.Store(true)
		}
		forward.ServeHTTP(w, r)
	}))
	defer proxy.Close()

	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	config := func(description string) string {
		return fmt.Sprintf(`
provider "octopusdeploy" {
  address = %q
}

resource "octopusdeploy_space" "test" {
  name                        = %q
  description                 = %q
  is_task_queue_stopped       = true
  space_managers_team_members = ["Users-1"]
}`, proxy.URL, name, description)
	}

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testSpaceCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{Config: config("first")},
			{PreConfig: func() { fail.Store(true) }, Config: config("second"), ExpectError: regexp.MustCompile(`unable to read updated space[\s\S]*injected failure`)},
			{
				PreConfig: func() { fail.Store(false) },
				Config:    config("third"),
				Check: func(s *terraform.State) error {
					space, err := spaces.GetByID(octoClient, s.RootModule().Resources["octopusdeploy_space.test"].Primary.ID)
					if err == nil && space.Description != "third" {
						err = fmt.Errorf("Octopus holds the description %q", space.Description)
					}
					return err
				},
			},
		},
	})
}

// A retention policy that contradicts its strategy and a single misspelled day passed the plan, and a quantity that was
// not known yet was refused as missing.
func TestAccRetentionStrategyAndDaysAreValidated(t *testing.T) {
	t.Parallel()
	name := projectSettingsName()
	runbook := func(policy string) string {
		return projectSettingsConfig(name, "") + fmt.Sprintf(`
resource "terraform_data" "quantity" {
  input = 7
}

resource "octopusdeploy_runbook" "test" {
  project_id = octopusdeploy_project.test.id
  name       = "Test"
  retention_policy_with_strategy {
    %s
  }
}`, policy)
	}
	freeze := func(day string) string {
		return fmt.Sprintf(`
resource "octopusdeploy_deployment_freeze" "test" {
  name  = %q
  start = "2040-01-01T00:00:00+00:00"
  end   = "2040-01-02T00:00:00+00:00"
  recurring_schedule = {
    type         = "Weekly"
    unit         = 1
    end_type     = "Never"
    days_of_week = [%q]
  }
}`, name, day)
	}

	runProjectSettingsTest(t,
		resource.TestStep{Config: runbook("strategy = \"Default\"\n    unit = \"Items\""), PlanOnly: true, ExpectError: regexp.MustCompile(`must\s+not\s+be\s+set\s+when\s+the\s+strategy\s+is\s+'Default'`)},
		resource.TestStep{Config: runbook("strategy = \"Count\"\n    quantity_to_keep = 3"), PlanOnly: true, ExpectError: regexp.MustCompile(`is\s+required\s+when\s+the\s+strategy\s+is\s+'Count'`)},
		resource.TestStep{Config: runbook("strategy = \"count\"\n    quantity_to_keep = 3\n    unit = \"Days\""), PlanOnly: true, ExpectError: regexp.MustCompile(`value\s+must\s+be\s+one\s+of`)},
		resource.TestStep{Config: freeze("Funday"), PlanOnly: true, ExpectError: regexp.MustCompile(`'Funday'\s+is\s+not\s+a\s+valid\s+day`)},
		resource.TestStep{Config: runbook("strategy = \"Count\"\n    quantity_to_keep = terraform_data.quantity.output\n    unit = \"Days\"") + freeze("Monday"), Check: resource.ComposeTestCheckFunc(
			resource.TestCheckResourceAttr("octopusdeploy_runbook.test", "retention_policy_with_strategy.0.quantity_to_keep", "7"),
			resource.TestCheckResourceAttr("octopusdeploy_deployment_freeze.test", "recurring_schedule.days_of_week.0", "Monday"),
		)},
	)
}
