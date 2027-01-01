package octopusdeploy_framework

import (
	"context"
	"fmt"
	"regexp"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/newclient"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/require"
)

func TestAccInsightsReportBasic(t *testing.T) {
	t.Parallel()
	reportName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	reportPrefix := "octopusdeploy_insights_report." + reportName
	environmentPrefix := "octopusdeploy_environment." + reportName

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccInsightsReportConfig(reportName, reportName, "Insights report under test", "Untenanted"),
				Check: resource.ComposeTestCheckFunc(
					testAccInsightsReportExists(reportPrefix),
					resource.TestCheckResourceAttr(reportPrefix, "name", reportName),
					resource.TestCheckResourceAttr(reportPrefix, "description", "Insights report under test"),
					resource.TestCheckResourceAttr(reportPrefix, "tenant_mode", "Untenanted"),
					resource.TestCheckResourceAttr(reportPrefix, "all_tenants", "false"),
					resource.TestCheckResourceAttr(reportPrefix, "time_zone", "UTC"),
					resource.TestCheckResourceAttr(reportPrefix, "environment_groups.#", "1"),
					resource.TestCheckResourceAttr(reportPrefix, "environment_groups.0.name", "Production"),
					resource.TestCheckResourceAttr(reportPrefix, "environment_groups.0.environment_ids.#", "1"),
					resource.TestCheckResourceAttrPair(reportPrefix, "environment_groups.0.environment_ids.0", environmentPrefix, "id"),
					resource.TestCheckResourceAttr(reportPrefix, "project_ids.#", "0"),
					resource.TestCheckResourceAttrSet(reportPrefix, "id"),
					resource.TestCheckResourceAttrSet(reportPrefix, "space_id"),
				),
			},
			{
				Config: testAccInsightsReportConfig(reportName, reportName+"-updated", "Updated insights report", "TenantedAndUntenanted"),
				Check: resource.ComposeTestCheckFunc(
					testAccInsightsReportExists(reportPrefix),
					resource.TestCheckResourceAttr(reportPrefix, "name", reportName+"-updated"),
					resource.TestCheckResourceAttr(reportPrefix, "description", "Updated insights report"),
					resource.TestCheckResourceAttr(reportPrefix, "tenant_mode", "TenantedAndUntenanted"),
				),
			},
			{
				ResourceName:      reportPrefix,
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func TestAccInsightsReportWithMultipleEnvironmentGroups(t *testing.T) {
	t.Parallel()
	reportName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	reportPrefix := "octopusdeploy_insights_report." + reportName

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccInsightsReportWithTwoEnvironmentGroupsConfig(reportName),
				Check: resource.ComposeTestCheckFunc(
					testAccInsightsReportExists(reportPrefix),
					resource.TestCheckResourceAttr(reportPrefix, "environment_groups.#", "2"),
					resource.TestCheckResourceAttr(reportPrefix, "environment_groups.0.name", "Development"),
					resource.TestCheckResourceAttr(reportPrefix, "environment_groups.0.environment_ids.#", "1"),
					resource.TestCheckResourceAttr(reportPrefix, "environment_groups.1.name", "Production"),
					resource.TestCheckResourceAttr(reportPrefix, "environment_groups.1.environment_ids.#", "2"),
				),
			},
		},
	})
}

func TestAccInsightsReportRejectsTenantTagsInUntenantedMode(t *testing.T) {
	t.Parallel()
	reportName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config:      testAccInsightsReportWithTenantTagsInUntenantedModeConfig(reportName),
				ExpectError: refusalPattern("Tenant tags can not be included in untenanted mode"),
			},
		},
	})
}

func TestAccInsightsReportValidatesTenantMode(t *testing.T) {
	t.Parallel()
	reportName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config:      testAccInsightsReportWithInvalidTenantModeConfig(reportName),
				ExpectError: regexp.MustCompile("tenant_mode"),
			},
		},
	})
}

func insightsReportGroups(groups ...insightsReportEnvironmentGroup) types.List {
	values := []attr.Value{}
	for _, group := range groups {
		values = append(values, types.ObjectValueMust(schemas.InsightsReportEnvironmentGroupObjectType(), map[string]attr.Value{
			"name":            types.StringValue(group.Name),
			"environment_ids": util.FlattenStringList(group.Environments),
		}))
	}
	return types.ListValueMust(types.ObjectType{AttrTypes: schemas.InsightsReportEnvironmentGroupObjectType()}, values)
}

func TestExpandInsightsReport(t *testing.T) {
	model := schemas.InsightsReportResourceModel{
		Name:              types.StringValue("Release cadence"),
		Description:       types.StringValue("How often we ship"),
		TenantMode:        types.StringValue("Tenanted"),
		AllTenants:        types.BoolValue(true),
		TimeZone:          types.StringValue("UTC"),
		ProjectIDs:        util.FlattenStringList([]string{"Projects-1"}),
		ProjectGroupIDs:   util.FlattenStringList([]string{"ProjectGroups-1"}),
		ChannelIDs:        util.FlattenStringList([]string{"Channels-1"}),
		TenantIDs:         util.FlattenStringList([]string{"Tenants-1"}),
		TenantTags:        util.FlattenStringList([]string{"Tags-1/azure"}),
		EnvironmentGroups: insightsReportGroups(),
	}

	request, diags := expandInsightsReport(context.Background(), &model)
	require.Empty(t, diags)

	require.Equal(t, "Release cadence", request.Name)
	require.Equal(t, "How often we ship", request.Description)
	require.Equal(t, "Tenanted", request.TenantMode)
	require.True(t, request.AllTenants)
	require.Equal(t, "UTC", request.TimeZone)
	require.Equal(t, []string{"Projects-1"}, request.ProjectIDs)
	require.Equal(t, []string{"ProjectGroups-1"}, request.ProjectGroupIDs)
	require.Equal(t, []string{"Channels-1"}, request.ChannelIDs)
	require.Equal(t, []string{"Tenants-1"}, request.TenantIDs)
	require.Equal(t, []string{"Tags-1/azure"}, request.TenantTags)
	require.Empty(t, request.EnvironmentGroups)
}

func TestExpandInsightsReportEnvironmentGroups(t *testing.T) {
	model := schemas.InsightsReportResourceModel{
		Name:       types.StringValue("Release cadence"),
		TenantMode: types.StringValue("Untenanted"),
		TimeZone:   types.StringValue("UTC"),
		EnvironmentGroups: insightsReportGroups(
			insightsReportEnvironmentGroup{Name: "Development", Environments: []string{"Environments-1"}},
			insightsReportEnvironmentGroup{Name: "Production", Environments: []string{"Environments-2", "Environments-3"}},
		),
	}

	request, diags := expandInsightsReport(context.Background(), &model)
	require.Empty(t, diags)

	require.Len(t, request.EnvironmentGroups, 2)
	require.Equal(t, "Development", request.EnvironmentGroups[0].Name)
	require.Equal(t, []string{"Environments-1"}, request.EnvironmentGroups[0].Environments)
	require.Equal(t, "Production", request.EnvironmentGroups[1].Name)
	require.Equal(t, []string{"Environments-2", "Environments-3"}, request.EnvironmentGroups[1].Environments)
}

func TestFlattenInsightsReport(t *testing.T) {
	report := &insightsReport{
		ID:                "InsightsReports-1",
		SpaceID:           "Spaces-1",
		Name:              "Release cadence",
		Description:       "How often we ship",
		ProjectIDs:        []string{"Projects-1"},
		ProjectGroupIDs:   []string{"ProjectGroups-1"},
		ChannelIDs:        []string{"Channels-1"},
		TenantMode:        "Untenanted",
		TimeZone:          "AUS Eastern Standard Time",
		EnvironmentGroups: []insightsReportEnvironmentGroup{{Name: "Production", Environments: []string{"Environments-1"}}},
	}

	var model schemas.InsightsReportResourceModel
	flattenInsightsReport(report, &model)

	require.Equal(t, "InsightsReports-1", model.ID.ValueString())
	require.Equal(t, "Spaces-1", model.SpaceID.ValueString())
	require.Equal(t, "Release cadence", model.Name.ValueString())
	require.Equal(t, "How often we ship", model.Description.ValueString())
	require.Equal(t, "Untenanted", model.TenantMode.ValueString())
	require.False(t, model.AllTenants.ValueBool())
	require.Equal(t, "AUS Eastern Standard Time", model.TimeZone.ValueString())
	require.Equal(t, []string{"Projects-1"}, util.ExpandStringList(model.ProjectIDs))
	require.Equal(t, insightsReportGroups(report.EnvironmentGroups...), model.EnvironmentGroups)
}

func TestFlattenInsightsReportForDataSource(t *testing.T) {
	report := &insightsReport{
		ID:                "InsightsReports-1",
		SpaceID:           "Spaces-1",
		Name:              "Release cadence",
		TenantMode:        "Untenanted",
		TimeZone:          "UTC",
		EnvironmentGroups: []insightsReportEnvironmentGroup{{Name: "Production", Environments: []string{"Environments-1"}}},
	}

	value, diags := flattenInsightsReportForDataSource(context.Background(), report)
	require.False(t, diags.HasError())

	object, ok := value.(types.Object)
	require.True(t, ok)
	require.Equal(t, types.StringValue("InsightsReports-1"), object.Attributes()["id"])
	require.Equal(t, types.StringValue("Release cadence"), object.Attributes()["name"])

	environmentGroups, ok := object.Attributes()["environment_groups"].(types.List)
	require.True(t, ok)
	require.Len(t, environmentGroups.Elements(), 1)
}

func TestInsightsReportPaths(t *testing.T) {
	require.Equal(t, "/api/Spaces-1/insights/reports", insightsReportsPath("Spaces-1"))
	require.Equal(t, "/api/Spaces-1/insights/reports/InsightsReports-1", insightsReportPath("Spaces-1", "InsightsReports-1"))
}

func TestResolveInsightsReportSpaceID(t *testing.T) {
	client := newclient.NewClientS(&newclient.HttpSession{}, "Spaces-7")

	require.Equal(t, "Spaces-7", resolveInsightsReportSpaceID(client, types.StringNull()))
	require.Equal(t, "Spaces-7", resolveInsightsReportSpaceID(client, types.StringValue("")))
	require.Equal(t, "Spaces-9", resolveInsightsReportSpaceID(client, types.StringValue("Spaces-9")))
}

func TestFilterInsightsReports(t *testing.T) {
	reports := []*insightsReport{
		{ID: "InsightsReports-1", Name: "Release cadence"},
		{ID: "InsightsReports-2", Name: "Release cadence archive"},
		{ID: "InsightsReports-3", Name: "Deployment frequency"},
	}

	require.Len(t, filterInsightsReports(reports, nil, "", ""), 3)

	// The name filter is an exact match, so it must not pick up the archive.
	exact := filterInsightsReports(reports, nil, "Release cadence", "")
	require.Len(t, exact, 1)
	require.Equal(t, "InsightsReports-1", exact[0].ID)

	partial := filterInsightsReports(reports, nil, "", "release")
	require.Len(t, partial, 2)

	byID := filterInsightsReports(reports, []string{"InsightsReports-3"}, "", "")
	require.Len(t, byID, 1)
	require.Equal(t, "InsightsReports-3", byID[0].ID)

	require.Empty(t, filterInsightsReports(reports, nil, "missing", ""))
}

func TestPageInsightsReports(t *testing.T) {
	reports := []*insightsReport{
		{ID: "InsightsReports-1"},
		{ID: "InsightsReports-2"},
		{ID: "InsightsReports-3"},
	}

	require.Len(t, pageInsightsReports(reports, 0, 0), 3)
	require.Len(t, pageInsightsReports(reports, 1, 0), 2)
	require.Len(t, pageInsightsReports(reports, 0, 2), 2)
	require.Len(t, pageInsightsReports(reports, 2, 2), 1)
	require.Empty(t, pageInsightsReports(reports, 5, 2))
}

func testAccInsightsReportExists(name string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[name]
		if !ok {
			return fmt.Errorf("not found: %s", name)
		}

		if rs.Primary.ID == "" {
			return fmt.Errorf("no ID is set")
		}

		if _, err := getInsightsReport(octoClient, octoClient.GetSpaceID(), rs.Primary.ID); err != nil {
			return fmt.Errorf("error retrieving insights report: %s", err)
		}

		return nil
	}
}

func testAccInsightsReportConfig(resourceID, reportName, description, tenantMode string) string {
	return fmt.Sprintf(`
resource "octopusdeploy_environment" "%[1]s" {
  name        = "%[1]s"
  description = "Environment used by the insights report"
}

resource "octopusdeploy_insights_report" "%[1]s" {
  name        = "%[2]s"
  description = "%[3]s"
  tenant_mode = "%[4]s"
  time_zone   = "UTC"

  environment_groups = [
    {
      name            = "Production"
      environment_ids = [octopusdeploy_environment.%[1]s.id]
    }
  ]
}
`, resourceID, reportName, description, tenantMode)
}

func testAccInsightsReportWithTwoEnvironmentGroupsConfig(name string) string {
	return fmt.Sprintf(`
resource "octopusdeploy_environment" "%[1]s_dev" {
  name = "%[1]s-dev"
}

resource "octopusdeploy_environment" "%[1]s_uat" {
  name = "%[1]s-uat"
}

resource "octopusdeploy_environment" "%[1]s_prod" {
  name = "%[1]s-prod"
}

resource "octopusdeploy_insights_report" "%[1]s" {
  name        = "%[1]s"
  tenant_mode = "Untenanted"

  environment_groups = [
    {
      name            = "Development"
      environment_ids = [octopusdeploy_environment.%[1]s_dev.id]
    },
    {
      name            = "Production"
      environment_ids = [octopusdeploy_environment.%[1]s_uat.id, octopusdeploy_environment.%[1]s_prod.id]
    }
  ]
}
`, name)
}

func testAccInsightsReportWithTenantTagsInUntenantedModeConfig(name string) string {
	return fmt.Sprintf(`
resource "octopusdeploy_environment" "%[1]s" {
  name = "%[1]s"
}

resource "octopusdeploy_tag_set" "%[1]s" {
  name   = "%[1]s"
  scopes = ["Tenant"]
  type   = "MultiSelect"
}

resource "octopusdeploy_tag" "%[1]s" {
  name       = "azure"
  color      = "#333333"
  tag_set_id = octopusdeploy_tag_set.%[1]s.id
}

resource "octopusdeploy_insights_report" "%[1]s" {
  name        = "%[1]s"
  tenant_mode = "Untenanted"
  tenant_tags = [octopusdeploy_tag.%[1]s.canonical_tag_name]

  environment_groups = [
    {
      name            = "Production"
      environment_ids = [octopusdeploy_environment.%[1]s.id]
    }
  ]
}
`, name)
}

func testAccInsightsReportWithInvalidTenantModeConfig(name string) string {
	return fmt.Sprintf(`
resource "octopusdeploy_environment" "%[1]s" {
  name = "%[1]s"
}

resource "octopusdeploy_insights_report" "%[1]s" {
  name        = "%[1]s"
  tenant_mode = "Everywhere"

  environment_groups = [
    {
      name            = "Production"
      environment_ids = [octopusdeploy_environment.%[1]s.id]
    }
  ]
}
`, name)
}
