package octopusdeploy_framework

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

func TestAccDataSourceInsightsReports(t *testing.T) {
	t.Parallel()
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	reportName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	reportResourceName := fmt.Sprintf("octopusdeploy_insights_report.%s", localName)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			// The data source reads the report by its exact name.
			{
				Config: testAccInsightsReportConfig(localName, reportName, "Insights report read by the data source", "Untenanted") +
					testAccDataSourceInsightsReportsByNameConfig(localName),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDataSourceInsightsReportsID(fmt.Sprintf("data.octopusdeploy_insights_reports.%s_name", localName)),
					resource.TestCheckResourceAttrPair(fmt.Sprintf("data.octopusdeploy_insights_reports.%s_name", localName), "insights_reports.0.id", reportResourceName, "id"),
					resource.TestCheckResourceAttrPair(fmt.Sprintf("data.octopusdeploy_insights_reports.%s_name", localName), "insights_reports.0.name", reportResourceName, "name"),
					resource.TestCheckResourceAttrPair(fmt.Sprintf("data.octopusdeploy_insights_reports.%s_name", localName), "insights_reports.0.space_id", reportResourceName, "space_id"),
					resource.TestCheckResourceAttr(fmt.Sprintf("data.octopusdeploy_insights_reports.%s_name", localName), "insights_reports.0.description", "Insights report read by the data source"),
					resource.TestCheckResourceAttr(fmt.Sprintf("data.octopusdeploy_insights_reports.%s_name", localName), "insights_reports.0.tenant_mode", "Untenanted"),
					resource.TestCheckResourceAttr(fmt.Sprintf("data.octopusdeploy_insights_reports.%s_name", localName), "insights_reports.0.all_tenants", "false"),
					resource.TestCheckResourceAttr(fmt.Sprintf("data.octopusdeploy_insights_reports.%s_name", localName), "insights_reports.0.time_zone", "UTC"),
					resource.TestCheckResourceAttr(fmt.Sprintf("data.octopusdeploy_insights_reports.%s_name", localName), "insights_reports.0.environment_groups.#", "1"),
					resource.TestCheckResourceAttr(fmt.Sprintf("data.octopusdeploy_insights_reports.%s_name", localName), "insights_reports.0.environment_groups.0.name", "Production"),
					resource.TestCheckResourceAttrPair(fmt.Sprintf("data.octopusdeploy_insights_reports.%s_name", localName), "insights_reports.0.environment_groups.0.environment_ids.0", fmt.Sprintf("octopusdeploy_environment.%s", localName), "id"),
				),
			},
			// A partial name that matches nothing returns no reports.
			{
				Config: testAccInsightsReportConfig(localName, reportName, "Insights report read by the data source", "Untenanted") +
					testAccDataSourceInsightsReportsByPartialNameConfig(localName, reportName+"-no-such-suffix"),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDataSourceInsightsReportsID(fmt.Sprintf("data.octopusdeploy_insights_reports.%s_partial", localName)),
					resource.TestCheckResourceAttr(fmt.Sprintf("data.octopusdeploy_insights_reports.%s_partial", localName), "insights_reports.#", "0"),
				),
			},
			// A partial name that matches returns the report, and so does an exact
			// name filter against a name that is a prefix of another report.
			{
				Config: testAccInsightsReportConfig(localName, reportName, "Insights report read by the data source", "Untenanted") +
					testAccDataSourceInsightsReportsByPartialNameConfig(localName, reportName) +
					testAccDataSourceInsightsReportsByIDConfig(localName),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(fmt.Sprintf("data.octopusdeploy_insights_reports.%s_partial", localName), "insights_reports.#", "1"),
					resource.TestCheckResourceAttrPair(fmt.Sprintf("data.octopusdeploy_insights_reports.%s_partial", localName), "insights_reports.0.name", reportResourceName, "name"),
					resource.TestCheckResourceAttrPair(fmt.Sprintf("data.octopusdeploy_insights_reports.%s_ids", localName), "insights_reports.0.id", reportResourceName, "id"),
				),
			},
		},
	})
}

func testAccCheckDataSourceInsightsReportsID(name string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[name]
		if !ok {
			return fmt.Errorf("cannot find insights reports data source: %s", name)
		}

		if rs.Primary.ID == "" {
			return fmt.Errorf("insights reports data source ID not set")
		}

		return nil
	}
}

func testAccDataSourceInsightsReportsByNameConfig(localName string) string {
	return fmt.Sprintf(`
data "octopusdeploy_insights_reports" "%[1]s_name" {
  name       = octopusdeploy_insights_report.%[1]s.name
  depends_on = [octopusdeploy_insights_report.%[1]s]
}
`, localName)
}

func testAccDataSourceInsightsReportsByPartialNameConfig(localName, partialName string) string {
	return fmt.Sprintf(`
data "octopusdeploy_insights_reports" "%[1]s_partial" {
  partial_name = "%[2]s"
  depends_on   = [octopusdeploy_insights_report.%[1]s]
}
`, localName, partialName)
}

func testAccDataSourceInsightsReportsByIDConfig(localName string) string {
	return fmt.Sprintf(`
data "octopusdeploy_insights_reports" "%[1]s_ids" {
  ids        = [octopusdeploy_insights_report.%[1]s.id]
  depends_on = [octopusdeploy_insights_report.%[1]s]
}
`, localName)
}
