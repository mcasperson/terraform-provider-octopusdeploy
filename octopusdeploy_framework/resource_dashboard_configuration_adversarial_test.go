package octopusdeploy_framework

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/newclient"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/require"
)

const dashboardAddress = "octopusdeploy_dashboard_configuration.test"

type dashboardFixtures struct {
	space       *TestSpace
	environment string
	other       string
	group       string
	tagSet      string
}

type dashboardTestEntity struct {
	ID   string `json:"Id"`
	Name string `json:"Name"`
}

func dashboardTestPost(t *testing.T, space *TestSpace, path string, body map[string]any) string {
	t.Helper()
	created, err := newclient.Post[dashboardTestEntity](space.Client.HttpSession(), "/api/"+space.ID+"/"+path, body)
	require.NoError(t, err)
	return created.ID
}

func newDashboardFixtures(t *testing.T) dashboardFixtures {
	TestAccPreCheck(t)
	space := NewTestSpace(t)
	fixtures := dashboardFixtures{
		space:       space,
		environment: dashboardTestPost(t, space, "environments", map[string]any{"Name": "One"}),
		other:       dashboardTestPost(t, space, "environments", map[string]any{"Name": "Two"}),
		group:       dashboardTestPost(t, space, "projectgroups", map[string]any{"Name": "Group"}),
		tagSet: dashboardTestPost(t, space, "tagsets", map[string]any{"Name": "Region", "Type": "MultiSelect", "Scopes": []string{"Project", "Environment"},
			"Tags": []any{map[string]any{"Name": "APAC", "Color": "#333333"}, map[string]any{"Name": "EU", "Color": "#333333"}, map[string]any{"Name": "A|B", "Color": "#333333"}}}),
	}
	dashboardTestPost(t, space, "tagsets", map[string]any{"Name": "Free", "Type": "FreeText", "Scopes": []string{"Project", "Environment", "Tenant"}, "Tags": []any{}})
	return fixtures
}

func (f dashboardFixtures) config(settings string) string {
	return providerSpaceConfig(f.space.ID) + fmt.Sprintf("resource \"octopusdeploy_dashboard_configuration\" \"test\" {\n%s\n}\n", settings)
}

func (f dashboardFixtures) write(request dashboardConfigurationRequest) error {
	_, err := modifyDashboardConfiguration(f.space.Client, f.space.ID, &request)
	return err
}

// removeTag deletes a tag the way the portal does.
func (f dashboardFixtures) removeTag(name string) error {
	address := "/api/" + f.space.ID + "/tagsets/" + f.tagSet
	tagSet, err := newclient.Get[map[string]any](f.space.Client.HttpSession(), address)
	if err != nil {
		return err
	}
	var kept []any
	for _, tag := range (*tagSet)["Tags"].([]any) {
		if tag.(map[string]any)["Name"] != name {
			kept = append(kept, tag)
		}
	}
	(*tagSet)["Tags"] = kept
	_, err = newclient.Put[map[string]any](f.space.Client.HttpSession(), address, *tagSet)
	return err
}

// isFiltered asks the dashboard itself, because the configuration does not name every filter.
func (f dashboardFixtures) isFiltered(want bool) resource.TestCheckFunc {
	return func(*terraform.State) error {
		dashboard, err := newclient.Get[struct{ IsFiltered bool }](f.space.Client.HttpSession(), "/api/"+f.space.ID+"/dashboard")
		if err == nil && dashboard.IsFiltered != want {
			err = fmt.Errorf("the dashboard should answer IsFiltered = %t", want)
		}
		return err
	}
}

func (f dashboardFixtures) run(t *testing.T, steps ...resource.TestStep) {
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             resource.ComposeTestCheckFunc(testAccCheckDashboardConfigurationCleared(f.space), f.isFiltered(false)),
		Steps:                    steps,
	})
}

func dashboardAction(action plancheck.ResourceActionType) resource.ConfigPlanChecks {
	return resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(dashboardAddress, action)}}
}

// A space that the configuration leaves out was unknown in every update, which replaced the resource.
func TestAccDashboardConfigurationWithoutASpaceIsUpdated(t *testing.T) {
	t.Parallel()
	f := newDashboardFixtures(t)
	f.run(t,
		resource.TestStep{Config: f.config(`project_limit = 1`), Check: resource.TestCheckResourceAttr(dashboardAddress, "space_id", f.space.ID)},
		resource.TestStep{Config: f.config(`project_limit = 2`), ConfigPlanChecks: dashboardAction(plancheck.ResourceActionUpdate)},
	)
}

// Octopus answers its own spelling, and has no order.
func TestAccDashboardConfigurationKeepsTheConfiguredSpelling(t *testing.T) {
	t.Parallel()
	f := newDashboardFixtures(t)
	config := f.config(fmt.Sprintf(`
  space_id                   = %q
  included_environment_ids   = [%q, %q]
  included_project_group_ids = [%q]
  included_project_tags      = ["region/apac", "REGION/EU", "Region/A|B"]`,
		strings.ToLower(f.space.ID), strings.ToLower(f.other), f.environment, strings.ToLower(f.group)))
	f.run(t,
		resource.TestStep{Config: config, Check: resource.TestCheckResourceAttr(dashboardAddress, "id", f.space.ID)},
		resource.TestStep{
			PreConfig: func() {
				require.NoError(t, f.write(dashboardConfigurationRequest{
					IncludedEnvironmentIDs: []string{f.environment, f.other}, IncludedProjectGroupIDs: []string{f.group}, IncludedProjectTags: []string{"Region/A|B", "Region/EU", "Region/APAC"},
				}))
			},
			Config: config, ConfigPlanChecks: dashboardAction(plancheck.ResourceActionNoop),
		},
		resource.TestStep{ResourceName: dashboardAddress, ImportState: true, ImportStateId: strings.ToLower(f.space.ID), ImportStateCheck: func(states []*terraform.InstanceState) error {
			if len(states) != 1 || states[0].Attributes["space_id"] != f.space.ID || states[0].Attributes["included_tenant_tags.#"] != "0" {
				return fmt.Errorf("unexpected import: %v", states)
			}
			return nil
		}},
	)
}

// Octopus filters by a deleted tag, and does not say so. Neither the configuration nor the plan showed why the dashboard
// was empty.
func TestAccDashboardConfigurationRemovesADeletedTag(t *testing.T) {
	t.Parallel()
	f := newDashboardFixtures(t)
	f.run(t,
		resource.TestStep{Config: f.config(`included_project_tags = ["Region/APAC"]`), Check: f.isFiltered(true)},
		resource.TestStep{
			PreConfig:        func() { require.NoError(t, f.removeTag("APAC")) },
			Config:           f.config(``),
			ConfigPlanChecks: dashboardAction(plancheck.ResourceActionUpdate),
			Check:            f.isFiltered(false),
		},
	)
}

// The destroy left the filters behind, and the deletion of what they name then emptied the dashboard.
func TestAccDashboardConfigurationDestroyUnfiltersTheDashboard(t *testing.T) {
	t.Parallel()
	f := newDashboardFixtures(t)
	f.run(t, resource.TestStep{
		Config: f.config(`
  included_project_group_ids = [octopusdeploy_project_group.test.id]
  included_project_tags      = ["${octopusdeploy_tag_set.test.name}/${octopusdeploy_tag.test.name}"]`) + `
resource "octopusdeploy_project_group" "test" {
  name = "Managed"
}
resource "octopusdeploy_tag_set" "test" {
  name   = "Managed"
  scopes = ["Project"]
  type   = "MultiSelect"
}
resource "octopusdeploy_tag" "test" {
  name       = "One"
  color      = "#333333"
  tag_set_id = octopusdeploy_tag_set.test.id
}`,
		Check: f.isFiltered(true),
	})
}

// Terraform does not order the destroy and the create of a renamed resource, so the destroy must not clear what the
// create has written. Here it comes last, because it waits for something that depends on the old resource.
func TestAccDashboardConfigurationSurvivesARename(t *testing.T) {
	t.Parallel()
	f := newDashboardFixtures(t)
	config := func(name, dependency string) string {
		return strings.ReplaceAll(f.config(fmt.Sprintf("  included_environment_ids = [%q]", f.environment)), `"test"`, `"`+name+`"`) + fmt.Sprintf(`
resource "terraform_data" "slow" {
  triggers_replace = %q
  depends_on       = [%s]
  provisioner "local-exec" {
    when    = destroy
    command = "sleep 2"
  }
}`, name, dependency)
	}
	f.run(t,
		resource.TestStep{Config: config("test", dashboardAddress), Check: f.isFiltered(true)},
		resource.TestStep{Config: config("renamed", ""), Check: f.isFiltered(true)},
	)
}

// Octopus stored these and then could not read them, or matched nothing.
func TestAccDashboardConfigurationRefusesBrokenFilters(t *testing.T) {
	t.Parallel()
	f := newDashboardFixtures(t)
	var steps []resource.TestStep
	for settings, problem := range map[string]string{
		`included_tenant_tags = ["Free/a|b"]`:                                                    `free\s+text\s+tag\s+with\s+a\s+\|`,
		`included_project_group_ids = [" "]`:                                                     `must\s+be\s+an\s+ID`,
		`included_project_group_ids = [null]`:                                                    `must\s+be\s+an\s+ID`,
		`included_environment_ids = ["Environments-1|Environments-2"]`:                           `must\s+be\s+an\s+ID`,
		`included_project_ids = ["Projects-1 "]`:                                                 `must\s+be\s+an\s+ID`,
		`included_project_ids = ["Projects-1", "projects-1"]`:                                    `already\s+in\s+the\s+list`,
		`included_project_tags = ["Region/APAC "]`:                                               `canonical\s+name`,
		`project_limit = 2147483648`:                                                             `between`,
		`space_id = ""`:                                                                          `ID\s+of\s+a\s+space`,
		fmt.Sprintf(`space_id = "Spaces-999999/../%s"`, f.space.ID):                              `ID\s+of\s+a\s+space`,
		"}\nresource \"octopusdeploy_dashboard_configuration\" \"second\" {\n project_limit = 3": `different\s+settings`,
	} {
		steps = append(steps, resource.TestStep{Config: f.config(settings), ExpectError: regexp.MustCompile(problem)})
	}
	f.run(t, append(steps, resource.TestStep{Config: f.config(``), Check: f.isFiltered(false)})...)
}

// The provider and Octopus could not read the configuration any more, so nothing but a write from outside repaired it.
func TestAccDashboardConfigurationRepairsAnUnreadableOne(t *testing.T) {
	t.Parallel()
	f := newDashboardFixtures(t)
	f.run(t,
		resource.TestStep{Config: f.config(`included_project_tags = ["Region/EU"]`)},
		resource.TestStep{
			PreConfig: func() {
				require.NoError(t, f.write(dashboardConfigurationRequest{IncludedTenantTags: []string{"Free/a|b"}}))
			},
			Config:           f.config(`included_project_tags = ["Region/EU"]`),
			ConfigPlanChecks: dashboardAction(plancheck.ResourceActionUpdate),
			Check:            f.isFiltered(true),
		},
	)
}

// Two clients that write the first configuration of a user at the same moment both add it, and Octopus refuses one.
func TestDashboardConfigurationRepeatsTheFirstWrite(t *testing.T) {
	t.Parallel()
	writes := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if writes++; writes == 1 {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`{"ErrorMessage": "Cannot insert duplicate key row in object 'dbo.DashboardConfiguration' with unique index 'IX_DashboardConfiguration_SpaceId_UserId'."}`))
			return
		}
		_, _ = w.Write([]byte(`{"SpaceId": "Spaces-1", "ProjectLimit": 3}`))
	}))
	defer server.Close()
	configuration, err := putDashboardConfiguration(t.Context(), newTestClient(t, server), "Spaces-1", &dashboardConfigurationRequest{})
	require.NoError(t, err)
	require.Equal(t, 2, writes)
	require.Equal(t, int64(3), *configuration.ProjectLimit)
}

func TestDashboardConfigurationHiddenTags(t *testing.T) {
	list := util.FlattenStringList
	for name, test := range map[string]struct {
		state  types.List
		held   []string
		hidden bool
	}{
		"same, other case and order": {list([]string{"a/b", "a/c"}), []string{"A/C", "A/B"}, false},
		"lost":                       {list([]string{"a/b", "a/c"}), []string{"a/b"}, true},
		"lost all":                   {list([]string{"a/b"}), nil, true},
		"gained":                     {list([]string{"a/b"}), []string{"a/b", "a/c"}, false},
		"replaced":                   {list([]string{"a/b"}), []string{"a/c"}, false},
		"not written yet":            {types.ListNull(types.StringType), []string{"a/c"}, true},
	} {
		t.Run(name, func(t *testing.T) {
			empty := list([]string{})
			state := &schemas.DashboardConfigurationResourceModel{IncludedProjectTags: test.state, IncludedEnvironmentTags: empty, IncludedTenantTags: empty}
			hidden := dashboardConfigurationHiddenTags(state, &dashboardConfiguration{IncludedProjectTags: test.held})
			require.Equal(t, test.hidden, len(hidden) == 1)
		})
	}
}
