package octopusdeploy_framework

import (
	"fmt"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/environments"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/projects"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/tagsets"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/tenants"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/require"
)

// Issue #265: the data source could only read the space of the provider. For a target of another space it answered
// nothing, without an error, or the target of the same name in the space of the provider.
func TestAccMachineDataSourceInAnotherSpace(t *testing.T) {
	t.Parallel()
	space := NewTestSpace(t)
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	target := func(label, spaceID, thumbprint string) string {
		return fmt.Sprintf(`
resource "octopusdeploy_environment" "%[1]s" {
  name     = %[2]q
  space_id = %[3]q
}

resource "octopusdeploy_listening_tentacle_deployment_target" "%[1]s" {
  environments = [octopusdeploy_environment.%[1]s.id]
  name         = %[2]q
  roles        = ["web"]
  space_id     = %[3]q
  tentacle_url = "https://localhost:10933/"
  thumbprint   = %[4]q
}`, label, name, spaceID, thumbprint)
	}
	const other, own = "data.octopusdeploy_machine.other", "data.octopusdeploy_machine.own"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{{
			Config: target("other", space.ID, "1111111111111111111111111111111111111111") + target("own", octoClient.GetSpaceID(), "2222222222222222222222222222222222222222") + fmt.Sprintf(`
data "octopusdeploy_machine" "other" {
  name     = octopusdeploy_listening_tentacle_deployment_target.other.name
  space_id = %q
}

data "octopusdeploy_machine" "own" {
  name = octopusdeploy_listening_tentacle_deployment_target.own.name
}`, space.ID),
			Check: resource.ComposeTestCheckFunc(
				resource.TestCheckResourceAttrPair(other, "id", "octopusdeploy_listening_tentacle_deployment_target.other", "id"),
				resource.TestCheckResourceAttr(other, "space_id", space.ID),
				resource.TestCheckResourceAttrPair(own, "id", "octopusdeploy_listening_tentacle_deployment_target.own", "id"),
				resource.TestCheckResourceAttr(own, "space_id", octoClient.GetSpaceID()),
			),
		}},
	})
}

// An update that leaves the space out looked for the tag set in the space of the provider.
func TestAccTagUpdateStaysInItsSpace(t *testing.T) {
	t.Parallel()
	space := NewTestSpace(t)
	const tag = "octopusdeploy_tag.test"
	config := func(color, tagSetSpace string) string {
		return fmt.Sprintf(`
resource "octopusdeploy_tag_set" "test" {
  name     = "Set"
  space_id = %q
}

resource "octopusdeploy_tag" "test" {
  name       = "one"
  color      = %q
  tag_set_id = octopusdeploy_tag_set.test.id
  %s
}`, space.ID, color, tagSetSpace)
	}
	holds := func(color string) resource.TestCheckFunc {
		return func(s *terraform.State) error {
			tagSet, err := tagsets.GetByID(octoClient, space.ID, s.RootModule().Resources["octopusdeploy_tag_set.test"].Primary.ID)
			if err == nil && (len(tagSet.Tags) != 1 || tagSet.Tags[0].Color != color) {
				err = fmt.Errorf("unexpected tags in Octopus: %+v", tagSet.Tags)
			}
			return err
		}
	}
	named := fmt.Sprintf("tag_set_space_id = %q", space.ID)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{Config: config("#111111", named), Check: holds("#111111")},
			{Config: config("#111111", ""), ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()}}},
			{
				Config: config("#222222", ""),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(tag, plancheck.ResourceActionUpdate),
				}},
				Check: resource.ComposeTestCheckFunc(holds("#222222"), resource.TestCheckResourceAttr(tag, "tag_set_space_id", space.ID)),
			},
			{Config: config("#333333", named), Check: holds("#333333")},
		},
	})
}

// A tenant is cloned with a request to the space it names, whether or not the provider uses that space.
func TestAccTenantCloneInAnotherSpace(t *testing.T) {
	t.Parallel()
	space := NewTestSpace(t)
	const clone = "octopusdeploy_tenant.clone"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{{
			Config: fmt.Sprintf(`
resource "octopusdeploy_tenant" "source" {
  name        = "Source"
  is_disabled = true
  space_id    = %[1]q
}

resource "octopusdeploy_tenant" "clone" {
  cloned_from_tenant_id = octopusdeploy_tenant.source.id
  description           = "A clone & more"
  name                  = "Clone"
  space_id              = %[1]q
}`, space.ID),
			Check: resource.ComposeTestCheckFunc(
				resource.TestCheckResourceAttr(clone, "space_id", space.ID),
				resource.TestCheckResourceAttr(clone, "description", "A clone & more"),
				func(s *terraform.State) error {
					tenant, err := tenants.GetByID(octoClient, space.ID, s.RootModule().Resources[clone].Primary.ID)
					if source := s.RootModule().Resources["octopusdeploy_tenant.source"].Primary.ID; err == nil && tenant.ClonedFromTenantID != source {
						err = fmt.Errorf("the tenant was cloned from %q, not from %q", tenant.ClonedFromTenantID, source)
					}
					return err
				},
			),
		}},
	})
}

// Leaving out the environment groups made it impossible to create a report, and an update cleared every list that the
// configuration does not name.
func TestAccInsightsReportWithOnlyAName(t *testing.T) {
	t.Parallel()
	space := NewTestSpace(t)
	const prefix = "octopusdeploy_insights_report.test"
	config := func(description string) string {
		return fmt.Sprintf(`
resource "octopusdeploy_insights_report" "test" {
  name        = "Report"
  description = %q
  space_id    = %q
}`, description, space.ID)
	}
	var reportID, projectID string

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{Config: config("first"), Check: resource.ComposeTestCheckFunc(
				resource.TestCheckResourceAttr(prefix, "environment_groups.#", "0"), readFailureID(prefix, &reportID))},
			{
				PreConfig: func() {
					project, err := projects.Add(space.Client, projects.NewProject("Project", space.LifecycleID, space.ProjectGroupID))
					require.NoError(t, err)
					projectID = project.GetID()
					environment, err := environments.Add(space.Client, environments.NewEnvironment("Environment"))
					require.NoError(t, err)
					report, err := getInsightsReport(octoClient, space.ID, reportID)
					require.NoError(t, err)
					_, err = updateInsightsReport(octoClient, space.ID, reportID, &insightsReportRequest{Name: report.Name, Description: report.Description,
						TenantMode: report.TenantMode, TimeZone: report.TimeZone, ProjectIDs: []string{projectID}, ProjectGroupIDs: []string{}, ChannelIDs: []string{},
						TenantIDs: []string{}, TenantTags: []string{}, EnvironmentGroups: []insightsReportEnvironmentGroup{{Name: "Test", Environments: []string{environment.GetID()}}}})
					require.NoError(t, err)
				},
				Config: config("second"),
				Check: func(*terraform.State) error {
					report, err := getInsightsReport(octoClient, space.ID, reportID)
					if err == nil && (report.Description != "second" || len(report.EnvironmentGroups) != 1 || len(report.ProjectIDs) != 1 || report.ProjectIDs[0] != projectID) {
						err = fmt.Errorf("the update lost values: %+v", report)
					}
					return err
				},
			},
			// An empty list is a value, so it does clear the groups
			{
				Config: fmt.Sprintf(`
resource "octopusdeploy_insights_report" "test" {
  name               = "Report"
  description        = "second"
  environment_groups = []
  space_id           = %q
}`, space.ID),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(prefix, "environment_groups.#", "0"), resource.TestCheckResourceAttr(prefix, "project_ids.#", "1")),
			},
		},
	})
}

// A report that becomes untenanted cannot keep its tenants, so leaving them out has to remove them.
func TestAccInsightsReportBecomesUntenanted(t *testing.T) {
	t.Parallel()
	space := NewTestSpace(t)
	const prefix = "octopusdeploy_insights_report.test"
	config := func(attributes string) string {
		return fmt.Sprintf(`
resource "octopusdeploy_tenant" "test" {
  name     = "Tenant"
  space_id = %[1]q
}

resource "octopusdeploy_insights_report" "test" {
  name     = "Report"
  space_id = %[1]q
  %[2]s
}`, space.ID, attributes)
	}
	const tenanted = "tenant_mode = \"Tenanted\"\n"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{Config: config(tenanted + "tenant_ids = [octopusdeploy_tenant.test.id]"), Check: resource.TestCheckResourceAttr(prefix, "tenant_ids.#", "1")},
			{Config: config(tenanted + "description = \"changed\""), Check: resource.TestCheckResourceAttr(prefix, "tenant_ids.#", "1")},
			{Config: config(""), Check: resource.TestCheckResourceAttr(prefix, "tenant_ids.#", "0")},
		},
	})
}
