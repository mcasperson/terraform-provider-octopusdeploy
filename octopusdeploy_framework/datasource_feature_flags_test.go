package octopusdeploy_framework

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

func TestAccDataSourceFeatureFlagsByName(t *testing.T) {
	t.Parallel()
	resourceID := testAccFeatureFlagResourceID()
	flagName := resourceID + " flag"
	flagResourceName := "octopusdeploy_feature_flag." + resourceID
	dataSourceName := fmt.Sprintf("data.octopusdeploy_feature_flags.%s_name", resourceID)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			// The data source reads the flag by its exact name and answers with
			// the same shape the resource holds.
			{
				Config: testAccFeatureFlagPhasesConfig(resourceID, "Flag read by the data source") +
					testAccDataSourceFeatureFlagsByNameConfig(resourceID, ""),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDataSourceFeatureFlagsID(dataSourceName),
					resource.TestCheckResourceAttrPair(dataSourceName, "feature_flags.0.id", flagResourceName, "id"),
					resource.TestCheckResourceAttrPair(dataSourceName, "feature_flags.0.name", flagResourceName, "name"),
					resource.TestCheckResourceAttrPair(dataSourceName, "feature_flags.0.slug", flagResourceName, "slug"),
					resource.TestCheckResourceAttrPair(dataSourceName, "feature_flags.0.project_id", flagResourceName, "project_id"),
					resource.TestCheckResourceAttrPair(dataSourceName, "feature_flags.0.space_id", flagResourceName, "space_id"),
					resource.TestCheckResourceAttr(dataSourceName, "feature_flags.0.description", "Flag read by the data source"),
					resource.TestCheckResourceAttr(dataSourceName, "feature_flags.0.default_is_enabled", "false"),
					resource.TestCheckResourceAttrSet(dataSourceName, "feature_flags.0.created"),
					resource.TestCheckResourceAttr(dataSourceName, "feature_flags.0.environments.#", "1"),
					resource.TestCheckResourceAttrPair(dataSourceName, "feature_flags.0.environments.0.environment_id", "octopusdeploy_environment."+resourceID+"_beta", "id"),
					resource.TestCheckResourceAttr(dataSourceName, "feature_flags.0.environments.0.phases.#", "2"),
					resource.TestCheckResourceAttr(dataSourceName, "feature_flags.0.environments.0.phases.0.name", "Beta cohort"),
					resource.TestCheckResourceAttr(dataSourceName, "feature_flags.0.environments.0.phases.0.rules.0.conditions.#", "2"),
					resource.TestCheckResourceAttr(dataSourceName, "feature_flags.0.environments.0.phases.0.rules.0.conditions.0.type", "tenant-is-one-of"),
					resource.TestCheckResourceAttrPair(dataSourceName, "feature_flags.0.environments.0.phases.0.rules.0.conditions.0.tenant_ids.0", "octopusdeploy_tenant."+resourceID, "id"),
					resource.TestCheckResourceAttr(dataSourceName, "feature_flags.0.environments.0.phases.0.rules.0.conditions.1.version", "2.1.0"),
					resource.TestCheckResourceAttr(dataSourceName, "feature_flags.0.environments.0.phases.1.rules.0.conditions.0.percentage", "50"),
					resource.TestCheckResourceAttr(dataSourceName, "feature_flags.0.environments.0.phases.1.triggers.0.unit", "Days"),
					resource.TestCheckResourceAttrPair(dataSourceName, "feature_flags.0.environments.0.phases.0.id", flagResourceName, "environments.0.phases.0.id"),
				),
			},
			// An exact name that is only a prefix of the flag's name returns
			// nothing, while the same string as a partial name returns the flag.
			{
				Config: testAccFeatureFlagPhasesConfig(resourceID, "Flag read by the data source") +
					testAccDataSourceFeatureFlagsByNameConfig(resourceID, flagName+"-no-such-flag") +
					testAccDataSourceFeatureFlagsByPartialNameConfig(resourceID, resourceID),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDataSourceFeatureFlagsID(fmt.Sprintf("data.octopusdeploy_feature_flags.%s_name", resourceID)),
					resource.TestCheckResourceAttr(fmt.Sprintf("data.octopusdeploy_feature_flags.%s_name", resourceID), "feature_flags.#", "0"),
					resource.TestCheckResourceAttr(fmt.Sprintf("data.octopusdeploy_feature_flags.%s_partial", resourceID), "feature_flags.#", "1"),
					resource.TestCheckResourceAttrPair(fmt.Sprintf("data.octopusdeploy_feature_flags.%s_partial", resourceID), "feature_flags.0.name", flagResourceName, "name"),
				),
			},
			// A flag can also be read by ID.
			{
				Config: testAccFeatureFlagPhasesConfig(resourceID, "Flag read by the data source") +
					testAccDataSourceFeatureFlagsByIDConfig(resourceID),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDataSourceFeatureFlagsID(fmt.Sprintf("data.octopusdeploy_feature_flags.%s_id", resourceID)),
					resource.TestCheckResourceAttr(fmt.Sprintf("data.octopusdeploy_feature_flags.%s_id", resourceID), "feature_flags.#", "1"),
					resource.TestCheckResourceAttrPair(fmt.Sprintf("data.octopusdeploy_feature_flags.%s_id", resourceID), "feature_flags.0.id", flagResourceName, "id"),
				),
			},
			// Flags belong to a project, so a project without any answers with an
			// empty list even though the flag above exists in the space.
			{
				Config: testAccFeatureFlagPhasesConfig(resourceID, "Flag read by the data source") +
					testAccDataSourceFeatureFlagsInOtherProjectConfig(resourceID),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDataSourceFeatureFlagsID(fmt.Sprintf("data.octopusdeploy_feature_flags.%s_other", resourceID)),
					resource.TestCheckResourceAttr(fmt.Sprintf("data.octopusdeploy_feature_flags.%s_other", resourceID), "feature_flags.#", "0"),
				),
			},
		},
	})
}

func TestAccDataSourceFeatureFlagsPaging(t *testing.T) {
	t.Parallel()
	resourceID := testAccFeatureFlagResourceID()

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccFeatureFlagPairConfig(resourceID) + testAccDataSourceFeatureFlagsPagedConfig(resourceID),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDataSourceFeatureFlagsID(fmt.Sprintf("data.octopusdeploy_feature_flags.%s_take", resourceID)),
					resource.TestCheckResourceAttr(fmt.Sprintf("data.octopusdeploy_feature_flags.%s_take", resourceID), "feature_flags.#", "1"),
					resource.TestCheckResourceAttr(fmt.Sprintf("data.octopusdeploy_feature_flags.%s_skip", resourceID), "feature_flags.#", "1"),
					resource.TestCheckResourceAttr(fmt.Sprintf("data.octopusdeploy_feature_flags.%s_all", resourceID), "feature_flags.#", "2"),
					// The two pages hold different flags, so paging is not
					// returning the same flag twice.
					testAccDataSourceFeatureFlagsPagesDiffer(resourceID),
					resource.TestCheckResourceAttr(fmt.Sprintf("data.octopusdeploy_feature_flags.%s_beyond", resourceID), "feature_flags.#", "0"),
				),
			},
		},
	})
}

func testAccCheckDataSourceFeatureFlagsID(name string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[name]
		if !ok {
			return fmt.Errorf("not found: %s", name)
		}

		if rs.Primary.ID == "" {
			return fmt.Errorf("no ID is set")
		}

		return nil
	}
}

// testAccDataSourceFeatureFlagsPagesDiffer checks that the first page and the
// skipped page of the same query hold different flags.
func testAccDataSourceFeatureFlagsPagesDiffer(resourceID string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		take, ok := s.RootModule().Resources[fmt.Sprintf("data.octopusdeploy_feature_flags.%s_take", resourceID)]
		if !ok {
			return fmt.Errorf("not found: data.octopusdeploy_feature_flags.%s_take", resourceID)
		}

		skipped, ok := s.RootModule().Resources[fmt.Sprintf("data.octopusdeploy_feature_flags.%s_skip", resourceID)]
		if !ok {
			return fmt.Errorf("not found: data.octopusdeploy_feature_flags.%s_skip", resourceID)
		}

		first := take.Primary.Attributes["feature_flags.0.name"]
		second := skipped.Primary.Attributes["feature_flags.0.name"]
		if first == second {
			return fmt.Errorf("both pages hold %s, so skip did not move the window", first)
		}

		return nil
	}
}

// testAccDataSourceFeatureFlagsByNameConfig reads a flag by its exact name.
// depends_on keeps the read until after the flag exists, which is the only way
// a name filter can be checked against a flag the same configuration creates.
func testAccDataSourceFeatureFlagsByNameConfig(resourceID string, name string) string {
	exactName := fmt.Sprintf("octopusdeploy_feature_flag.%[1]s.name", resourceID)
	if name != "" {
		exactName = fmt.Sprintf("%q", name)
	}

	return fmt.Sprintf(`
data "octopusdeploy_feature_flags" "%[1]s_name" {
  project_id = octopusdeploy_project.%[1]s.id
  name       = %[2]s

  depends_on = [octopusdeploy_feature_flag.%[1]s]
}
`, resourceID, exactName)
}

func testAccDataSourceFeatureFlagsByPartialNameConfig(resourceID string, partialName string) string {
	return fmt.Sprintf(`
data "octopusdeploy_feature_flags" "%[1]s_partial" {
  project_id   = octopusdeploy_project.%[1]s.id
  partial_name = "%[2]s"

  depends_on = [octopusdeploy_feature_flag.%[1]s]
}
`, resourceID, partialName)
}

func testAccDataSourceFeatureFlagsByIDConfig(resourceID string) string {
	return fmt.Sprintf(`
data "octopusdeploy_feature_flags" "%[1]s_id" {
  project_id = octopusdeploy_project.%[1]s.id
  ids        = [octopusdeploy_feature_flag.%[1]s.id]
}
`, resourceID)
}

func testAccDataSourceFeatureFlagsInOtherProjectConfig(resourceID string) string {
	return fmt.Sprintf(`
resource "octopusdeploy_project" "%[1]s_other" {
  lifecycle_id     = data.octopusdeploy_lifecycles.default.lifecycles[0].id
  name             = "%[1]s-other"
  project_group_id = octopusdeploy_project_group.%[1]s.id
}

data "octopusdeploy_feature_flags" "%[1]s_other" {
  project_id = octopusdeploy_project.%[1]s_other.id

  depends_on = [octopusdeploy_feature_flag.%[1]s]
}
`, resourceID)
}

// testAccFeatureFlagPairConfig creates two flags in one project so the data
// source has more than one result to page over.
func testAccFeatureFlagPairConfig(resourceID string) string {
	return testAccFeatureFlagFixtures(resourceID) + fmt.Sprintf(`
resource "octopusdeploy_feature_flag" "%[1]s" {
  project_id = octopusdeploy_project.%[1]s.id
  name       = "%[1]s flag"
  slug       = "%[1]s-flag"

  environments = [
    {
      environment_id = octopusdeploy_environment.%[1]s_beta.id
      is_enabled     = true

      phases = [
        {
          name       = "Everyone"
          is_enabled = true

          rules = [
            {
              name = "every tenant"

              conditions = [
                {
                  type       = "percentage-by-tenant"
                  percentage = 100
                }
              ]
            }
          ]
        }
      ]
    }
  ]
}

resource "octopusdeploy_feature_flag" "%[1]s_second" {
  project_id = octopusdeploy_project.%[1]s.id
  name       = "%[1]s second flag"
  slug       = "%[1]s-second-flag"

  environments = [
    {
      environment_id = octopusdeploy_environment.%[1]s_preview.id
      is_enabled     = true

      phases = [
        {
          name       = "Everyone"
          is_enabled = true

          rules = [
            {
              name = "every tenant"

              conditions = [
                {
                  type       = "percentage-by-tenant"
                  percentage = 100
                }
              ]
            }
          ]
        }
      ]
    }
  ]
}
`, resourceID)
}

func testAccDataSourceFeatureFlagsPagedConfig(resourceID string) string {
	return fmt.Sprintf(`
data "octopusdeploy_feature_flags" "%[1]s_take" {
  project_id   = octopusdeploy_project.%[1]s.id
  partial_name = "%[1]s"
  skip         = 0
  take         = 1

  depends_on = [octopusdeploy_feature_flag.%[1]s, octopusdeploy_feature_flag.%[1]s_second]
}

data "octopusdeploy_feature_flags" "%[1]s_skip" {
  project_id   = octopusdeploy_project.%[1]s.id
  partial_name = "%[1]s"
  skip         = 1
  take         = 1

  depends_on = [octopusdeploy_feature_flag.%[1]s, octopusdeploy_feature_flag.%[1]s_second]
}

data "octopusdeploy_feature_flags" "%[1]s_all" {
  project_id   = octopusdeploy_project.%[1]s.id
  partial_name = "%[1]s"

  depends_on = [octopusdeploy_feature_flag.%[1]s, octopusdeploy_feature_flag.%[1]s_second]
}

data "octopusdeploy_feature_flags" "%[1]s_beyond" {
  project_id   = octopusdeploy_project.%[1]s.id
  partial_name = "%[1]s"
  skip         = 5

  depends_on = [octopusdeploy_feature_flag.%[1]s, octopusdeploy_feature_flag.%[1]s_second]
}
`, resourceID)
}
