package octopusdeploy_framework

import (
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

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/actiontemplates"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/deployments"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/projectgroups"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/projects"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/runbooks"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/tenants"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/require"
)

// Octopus fails every read while the project group has been renamed outside Terraform. The plan must fail instead of
// answering that nothing changed, and must find the new name once Octopus answers again.
func TestAccFailedReadIsReported(t *testing.T) {
	t.Parallel()
	space := NewTestSpace(t)
	target, err := url.Parse(os.Getenv("OCTOPUS_URL"))
	require.NoError(t, err)

	var status atomic.Int32
	var body atomic.Value
	body.Store("")
	forward := httputil.NewSingleHostReverseProxy(target)
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if status.Load() != 0 && strings.Contains(r.URL.Path, "/projectgroups/") {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(int(status.Load()))
			_, _ = w.Write([]byte(body.Load().(string)))
			return
		}
		forward.ServeHTTP(w, r)
	}))
	defer proxy.Close()

	config := fmt.Sprintf(`
provider "octopusdeploy" {
  address  = %q
  space_id = %q
}

resource "octopusdeploy_project_group" "test" {
  name = "Read failure"
}
`, proxy.URL, space.ID)

	var groupID string
	fail := func(code int32, content string) func() {
		return func() {
			body.Store(content)
			status.Store(code)
		}
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{Config: config, Check: readFailureID("octopusdeploy_project_group.test", &groupID)},
			{
				PreConfig: func() {
					group, err := projectgroups.GetByID(space.Client, space.ID, groupID)
					require.NoError(t, err)
					group.Name = "Renamed outside Terraform"
					_, err = projectgroups.Update(space.Client, *group)
					require.NoError(t, err)
					fail(http.StatusInternalServerError, `{"ErrorMessage": "injected failure"}`)()
				},
				Config:      config,
				PlanOnly:    true,
				ExpectError: regexp.MustCompile("injected failure"),
			},
			{
				PreConfig:   fail(http.StatusBadRequest, `{"ErrorMessage": "injected failure", "Errors": ["injected detail"]}`),
				Config:      config,
				PlanOnly:    true,
				ExpectError: regexp.MustCompile("injected detail"),
			},
			{
				PreConfig:   fail(http.StatusServiceUnavailable, ""),
				Config:      config,
				PlanOnly:    true,
				ExpectError: regexp.MustCompile("503"),
			},
			{
				PreConfig: fail(0, ""),
				Config:    config,
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction("octopusdeploy_project_group.test", plancheck.ResourceActionUpdate),
				}},
				Check: resource.TestCheckResourceAttr("octopusdeploy_project_group.test", "name", "Read failure"),
			},
		},
	})
}

// Octopus deletes what belongs to a project, runbook, tenant or step together with it. All of it has to be planned
// again, where the read of the children used to fail because the parent was gone.
func TestAccChildrenOfADeletedParentAreCreatedAgain(t *testing.T) {
	t.Parallel()
	space := NewTestSpace(t)
	config := readFailureParentsConfig(space.ID)

	var projectID, tenantID, runbookID, processID, templateID string
	remember := resource.ComposeTestCheckFunc(
		readFailureID("octopusdeploy_project.p", &projectID),
		readFailureID("octopusdeploy_tenant.t", &tenantID),
		readFailureID("octopusdeploy_runbook.r", &runbookID),
		readFailureID("octopusdeploy_process.p", &processID),
		readFailureID("octopusdeploy_step_template.st", &templateID),
	)
	// Octopus does not delete the step or the project while this strategy names them
	clearReleaseCreation := func() {
		project, err := projects.GetByID(space.Client, space.ID, projectID)
		require.NoError(t, err)
		project.AutoCreateRelease = false
		project.ReleaseCreationStrategy = nil
		_, err = projects.Update(space.Client, project)
		require.NoError(t, err)
	}
	created := func(addresses ...string) resource.ConfigPlanChecks {
		var checks []plancheck.PlanCheck
		for _, address := range addresses {
			checks = append(checks, plancheck.ExpectResourceAction(address, plancheck.ResourceActionCreate))
		}
		return resource.ConfigPlanChecks{PreApply: checks}
	}

	// The test framework plans once more after every step, and fails when that plan is not empty.
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{Config: config, Check: remember},
			{
				PreConfig: func() { require.NoError(t, runbooks.DeleteByID(space.Client, space.ID, runbookID)) },
				Config:    config,
				ConfigPlanChecks: created("octopusdeploy_runbook.r", "octopusdeploy_process.r",
					"octopusdeploy_process_step.r"),
				Check: remember,
			},
			{
				PreConfig: func() { require.NoError(t, tenants.DeleteByID(space.Client, space.ID, tenantID)) },
				Config:    config,
				ConfigPlanChecks: created("octopusdeploy_tenant.t", "octopusdeploy_tenant_project.tp",
					"octopusdeploy_tenant_project_variable.tpv", "octopusdeploy_tenant_common_variable.tcv"),
				Check: remember,
			},
			{
				PreConfig: func() {
					clearReleaseCreation()
					process, err := deployments.GetDeploymentProcessByID(space.Client, space.ID, processID)
					require.NoError(t, err)
					var steps []*deployments.DeploymentStep
					for _, step := range process.Steps {
						if step.Name != "Parent" {
							steps = append(steps, step)
						}
					}
					process.Steps = steps
					_, err = deployments.UpdateDeploymentProcess(space.Client, process)
					require.NoError(t, err)
				},
				Config: config,
				ConfigPlanChecks: created("octopusdeploy_process_step.s", "octopusdeploy_process_child_step.c",
					"octopusdeploy_process_templated_child_step.tc", "octopusdeploy_process_child_steps_order.co"),
				Check: remember,
			},
			{
				PreConfig: func() {
					clearReleaseCreation()
					require.NoError(t, tenants.DeleteByID(space.Client, space.ID, tenantID))
					require.NoError(t, projects.DeleteByID(space.Client, space.ID, projectID))
					require.NoError(t, actiontemplates.DeleteByID(space.Client, space.ID, templateID))
				},
				Config: config,
				ConfigPlanChecks: created("octopusdeploy_project.p", "octopusdeploy_process.p", "octopusdeploy_process_step.s",
					"octopusdeploy_process_templated_step.ts", "octopusdeploy_process_templated_child_step.tc",
					"octopusdeploy_process_steps_order.so", "octopusdeploy_built_in_trigger.b", "octopusdeploy_runbook.r",
					"octopusdeploy_process_step.r", "octopusdeploy_project_versioning_strategy.vs"),
			},
		},
	})
}

func readFailureID(address string, id *string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		found, ok := s.RootModule().Resources[address]
		if !ok {
			return fmt.Errorf("%s is not in the state", address)
		}
		*id = found.Primary.ID
		return nil
	}
}

func readFailureParentsConfig(spaceID string) string {
	return fmt.Sprintf("locals {\n  space = %q\n}\n", spaceID) + `
resource "octopusdeploy_environment" "e" {
  space_id = local.space
  name     = "gh263 env"
}
resource "octopusdeploy_lifecycle" "l" {
  space_id = local.space
  name     = "gh263 lifecycle"
}
resource "octopusdeploy_project_group" "g" {
  space_id = local.space
  name     = "gh263 group"
}
resource "octopusdeploy_library_variable_set" "v" {
  space_id = local.space
  name     = "gh263 set"
  template {
    name = "Email"
  }
}
resource "octopusdeploy_project" "p" {
  space_id                             = local.space
  name                                 = "gh263 project"
  lifecycle_id                         = octopusdeploy_lifecycle.l.id
  project_group_id                     = octopusdeploy_project_group.g.id
  tenanted_deployment_participation    = "TenantedOrUntenanted"
  included_library_variable_sets       = [octopusdeploy_library_variable_set.v.id]
  template {
    name = "Url"
  }
}
resource "octopusdeploy_tenant" "t" {
  space_id = local.space
  name     = "gh263 tenant"
}
resource "octopusdeploy_tenant_project" "tp" {
  space_id        = local.space
  tenant_id       = octopusdeploy_tenant.t.id
  project_id      = octopusdeploy_project.p.id
  environment_ids = [octopusdeploy_environment.e.id]
}
resource "octopusdeploy_tenant_project_variable" "tpv" {
  space_id       = local.space
  tenant_id      = octopusdeploy_tenant.t.id
  project_id     = octopusdeploy_project.p.id
  environment_id = octopusdeploy_environment.e.id
  template_id    = octopusdeploy_project.p.template[0].id
  value          = "https://example.com"
  depends_on     = [octopusdeploy_tenant_project.tp]
}
resource "octopusdeploy_tenant_common_variable" "tcv" {
  space_id                = local.space
  tenant_id               = octopusdeploy_tenant.t.id
  library_variable_set_id = octopusdeploy_library_variable_set.v.id
  template_id             = octopusdeploy_library_variable_set.v.template_ids["Email"]
  value                   = "a@example.com"
  depends_on              = [octopusdeploy_tenant_project.tp]
}
resource "octopusdeploy_step_template" "st" {
  space_id        = local.space
  name            = "gh263 template"
  action_type     = "Octopus.Script"
  step_package_id = "Octopus.Script"
  packages        = []
  parameters      = []
  properties = {
    "Octopus.Action.Script.ScriptBody"   = "echo hi"
    "Octopus.Action.Script.ScriptSource" = "Inline"
    "Octopus.Action.Script.Syntax"       = "Bash"
  }
}
resource "octopusdeploy_process" "p" {
  space_id   = local.space
  project_id = octopusdeploy_project.p.id
}
resource "octopusdeploy_process_step" "s" {
  space_id   = local.space
  process_id = octopusdeploy_process.p.id
  name       = "Parent"
  type       = "Octopus.Script"
  properties = { "Octopus.Action.TargetRoles" = "web" }
  execution_properties = {
    "Octopus.Action.RunOnServer"         = "True"
    "Octopus.Action.Script.ScriptSource" = "Inline"
    "Octopus.Action.Script.Syntax"       = "Bash"
    "Octopus.Action.Script.ScriptBody"   = "echo hi"
  }
  packages = {
    "one" = {
      package_id           = "one"
      feed_id              = data.octopusdeploy_feeds.b.feeds[0].id
      acquisition_location = "Server"
    }
  }
}
data "octopusdeploy_feeds" "b" {
  space_id     = local.space
  feed_type    = "BuiltIn"
  partial_name = ""
  skip         = 0
  take         = 1
}
resource "octopusdeploy_process_child_step" "c" {
  space_id   = local.space
  process_id = octopusdeploy_process.p.id
  parent_id  = octopusdeploy_process_step.s.id
  name       = "Child"
  type       = "Octopus.Script"
  execution_properties = {
    "Octopus.Action.RunOnServer"       = "True"
    "Octopus.Action.Script.ScriptBody" = "echo hi"
  }
}
resource "octopusdeploy_process_templated_child_step" "tc" {
  space_id         = local.space
  process_id       = octopusdeploy_process.p.id
  parent_id        = octopusdeploy_process_step.s.id
  name             = "Templated child"
  template_id      = octopusdeploy_step_template.st.id
  template_version = octopusdeploy_step_template.st.version
  execution_properties = { "Octopus.Action.RunOnServer" = "True" }
}
resource "octopusdeploy_process_child_steps_order" "co" {
  space_id   = local.space
  process_id = octopusdeploy_process.p.id
  parent_id  = octopusdeploy_process_step.s.id
  children   = [octopusdeploy_process_child_step.c.id, octopusdeploy_process_templated_child_step.tc.id]
}
resource "octopusdeploy_process_templated_step" "ts" {
  space_id         = local.space
  process_id       = octopusdeploy_process.p.id
  name             = "Templated"
  template_id      = octopusdeploy_step_template.st.id
  template_version = octopusdeploy_step_template.st.version
  execution_properties = { "Octopus.Action.RunOnServer" = "True" }
}
resource "octopusdeploy_process_steps_order" "so" {
  space_id   = local.space
  process_id = octopusdeploy_process.p.id
  steps      = [octopusdeploy_process_step.s.id, octopusdeploy_process_templated_step.ts.id]
}
resource "octopusdeploy_built_in_trigger" "b" {
  space_id   = local.space
  project_id = octopusdeploy_project.p.id
  channel_id = octopusdeploy_channel.c.id
  release_creation_package = {
    deployment_action = octopusdeploy_process_step.s.name
    package_reference = "one"
  }
}
resource "octopusdeploy_channel" "c" {
  space_id   = local.space
  project_id = octopusdeploy_project.p.id
  name       = "gh263 channel"
}
resource "octopusdeploy_runbook" "r" {
  space_id   = local.space
  project_id = octopusdeploy_project.p.id
  name       = "gh263 runbook"
}
resource "octopusdeploy_process" "r" {
  space_id   = local.space
  project_id = octopusdeploy_project.p.id
  runbook_id = octopusdeploy_runbook.r.id
}
resource "octopusdeploy_process_step" "r" {
  space_id   = local.space
  process_id = octopusdeploy_process.r.id
  name       = "Runbook step"
  type       = "Octopus.Script"
  execution_properties = {
    "Octopus.Action.RunOnServer"       = "True"
    "Octopus.Action.Script.ScriptBody" = "echo hi"
  }
}
resource "octopusdeploy_project_versioning_strategy" "vs" {
  space_id   = local.space
  project_id = octopusdeploy_project.p.id
  template   = "1.0.#{Octopus.Version.NextPatch}"
  depends_on = [octopusdeploy_built_in_trigger.b]
}
`
}
