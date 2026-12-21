package octopusdeploy_framework

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/require"
)

// The dashboard configuration of a space names the projects, project groups,
// environments and tenants its dashboard shows, by ID, and the tags those
// entities carry, by canonical tag name. Octopus holds one per space for the
// user who set it, which is why every test here gets its own space: the
// configuration the tests write belongs to the API key they run as.
func TestAccDashboardConfigurationFilters(t *testing.T) {
	resourceID := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	resourceName := "octopusdeploy_dashboard_configuration." + resourceID
	space := NewTestSpace(t)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckDashboardConfigurationRetained(space),
		Steps: []resource.TestStep{
			{
				Config: testAccDashboardConfigurationFilteredConfig(resourceID, space.ID, 7, true),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDashboardConfiguration(space, func(configuration *dashboardConfiguration) error {
						if len(configuration.IncludedProjectIDs) != 1 || configuration.IncludedProjectIDs[0] == "" {
							return fmt.Errorf("the dashboard configuration should name one project, but names %v", configuration.IncludedProjectIDs)
						}

						return nil
					}),
					resource.TestCheckResourceAttr(resourceName, "space_id", space.ID),
					// Octopus addresses the configuration of a space by the space
					// itself, which is how this resource is imported as well.
					resource.TestCheckResourceAttr(resourceName, "id", space.ID),
					resource.TestCheckResourceAttr(resourceName, "project_limit", "7"),
					resource.TestCheckResourceAttr(resourceName, "hide_inactive_projects", "true"),
					resource.TestCheckResourceAttrPair(resourceName, "included_project_group_ids.0", "octopusdeploy_project_group."+resourceID, "id"),
					resource.TestCheckResourceAttrPair(resourceName, "included_project_ids.0", "octopusdeploy_project."+resourceID, "id"),
					resource.TestCheckResourceAttrPair(resourceName, "included_environment_ids.0", "octopusdeploy_environment."+resourceID, "id"),
					resource.TestCheckResourceAttrPair(resourceName, "included_tenant_ids.0", "octopusdeploy_tenant."+resourceID, "id"),
					resource.TestCheckResourceAttr(resourceName, "included_project_tags.#", "1"),
					resource.TestCheckResourceAttr(resourceName, "included_project_tags.0", resourceID+"-project/APAC"),
					resource.TestCheckResourceAttr(resourceName, "included_environment_tags.#", "1"),
					resource.TestCheckResourceAttr(resourceName, "included_environment_tags.0", resourceID+"-environment/Sydney"),
					resource.TestCheckResourceAttr(resourceName, "included_tenant_tags.#", "1"),
					resource.TestCheckResourceAttr(resourceName, "included_tenant_tags.0", resourceID+"-tenant/acme"),
				),
			},
			// The modify endpoint replaces the whole configuration, so one change
			// rewrites every filter: the project group and tenant drop out, the
			// limit and the flag change, and a second tag takes the place of the
			// first.
			{
				Config: testAccDashboardConfigurationUpdatedConfig(resourceID, space.ID, 3, false),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDashboardConfiguration(space, func(configuration *dashboardConfiguration) error {
						if len(configuration.IncludedProjectGroupIDs) != 0 {
							return fmt.Errorf("the dashboard configuration should name no project group, but names %v", configuration.IncludedProjectGroupIDs)
						}

						if configuration.ProjectLimit == nil || *configuration.ProjectLimit != 3 {
							return fmt.Errorf("the dashboard configuration should name a limit of 3, but names %v", configuration.ProjectLimit)
						}

						if configuration.HideInactiveProjects {
							return fmt.Errorf("the dashboard configuration should show inactive projects")
						}

						return nil
					}),
					resource.TestCheckResourceAttr(resourceName, "project_limit", "3"),
					resource.TestCheckResourceAttr(resourceName, "hide_inactive_projects", "false"),
					resource.TestCheckResourceAttr(resourceName, "included_project_group_ids.#", "0"),
					resource.TestCheckResourceAttr(resourceName, "included_tenant_ids.#", "0"),
					resource.TestCheckResourceAttrPair(resourceName, "included_project_ids.0", "octopusdeploy_project."+resourceID, "id"),
					resource.TestCheckResourceAttr(resourceName, "included_project_tags.0", resourceID+"-project/EMEA"),
					resource.TestCheckResourceAttr(resourceName, "included_project_tags.#", "1"),
				),
			},
			// The imported state carries everything Octopus reports for the space
			// named by the import ID.
			{
				ResourceName:      resourceName,
				ImportState:       true,
				ImportStateId:     space.ID,
				ImportStateVerify: true,
			},
		},
	})
}

// Octopus answers the configuration of a space that has none with the defaults
// it applies to it, so a resource that names a space and nothing else ends up
// with no filters, no limit, and inactive projects shown.
func TestAccDashboardConfigurationDefaults(t *testing.T) {
	resourceID := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	resourceName := "octopusdeploy_dashboard_configuration." + resourceID
	space := NewTestSpace(t)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckDashboardConfigurationRetained(space),
		Steps: []resource.TestStep{
			{
				Config: testAccDashboardConfigurationDefaultsConfig(resourceID, space.ID),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDashboardConfiguration(space, func(configuration *dashboardConfiguration) error {
						if configuration.ProjectLimit != nil {
							return fmt.Errorf("the dashboard configuration should name no limit, but names %d", *configuration.ProjectLimit)
						}

						if configuration.HideInactiveProjects {
							return fmt.Errorf("the dashboard configuration should show inactive projects")
						}

						return nil
					}),
					resource.TestCheckResourceAttr(resourceName, "id", space.ID),
					resource.TestCheckResourceAttr(resourceName, "space_id", space.ID),
					resource.TestCheckResourceAttr(resourceName, "hide_inactive_projects", "false"),
					resource.TestCheckNoResourceAttr(resourceName, "project_limit"),
					resource.TestCheckResourceAttr(resourceName, "included_environment_ids.#", "0"),
					resource.TestCheckResourceAttr(resourceName, "included_environment_tags.#", "0"),
					resource.TestCheckResourceAttr(resourceName, "included_project_group_ids.#", "0"),
					resource.TestCheckResourceAttr(resourceName, "included_project_ids.#", "0"),
					resource.TestCheckResourceAttr(resourceName, "included_project_tags.#", "0"),
					resource.TestCheckResourceAttr(resourceName, "included_tenant_ids.#", "0"),
					resource.TestCheckResourceAttr(resourceName, "included_tenant_tags.#", "0"),
				),
			},
		},
	})
}

// A filter taken out of the configuration is taken out of Octopus as well,
// because the modify endpoint replaces the whole configuration rather than the
// filters a request happens to name.
func TestAccDashboardConfigurationClearsFilters(t *testing.T) {
	resourceID := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	resourceName := "octopusdeploy_dashboard_configuration." + resourceID
	space := NewTestSpace(t)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckDashboardConfigurationRetained(space),
		Steps: []resource.TestStep{
			{
				Config: testAccDashboardConfigurationFilteredConfig(resourceID, space.ID, 7, true),
			},
			{
				Config: testAccDashboardConfigurationDefaultsConfig(resourceID, space.ID),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDashboardConfiguration(space, func(configuration *dashboardConfiguration) error {
						if len(configuration.IncludedProjectIDs) != 0 {
							return fmt.Errorf("the dashboard configuration should name no project, but names %v", configuration.IncludedProjectIDs)
						}

						if len(configuration.IncludedTenantTags) != 0 {
							return fmt.Errorf("the dashboard configuration should name no tenant tag, but names %v", configuration.IncludedTenantTags)
						}

						if configuration.ProjectLimit != nil {
							return fmt.Errorf("the dashboard configuration should name no limit, but names %d", *configuration.ProjectLimit)
						}

						return nil
					}),
					resource.TestCheckNoResourceAttr(resourceName, "project_limit"),
					resource.TestCheckResourceAttr(resourceName, "included_project_ids.#", "0"),
					resource.TestCheckResourceAttr(resourceName, "included_tenant_ids.#", "0"),
					resource.TestCheckResourceAttr(resourceName, "included_tenant_tags.#", "0"),
				),
			},
		},
	})
}

// Octopus holds one configuration per space, so a change of space manages the
// configuration of another space rather than changing this one.
func TestAccDashboardConfigurationChangesSpace(t *testing.T) {
	resourceID := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	resourceName := "octopusdeploy_dashboard_configuration." + resourceID
	firstSpace := NewTestSpace(t)
	secondSpace := NewTestSpace(t)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccDashboardConfigurationSpaceConfig(resourceID, firstSpace.ID),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "id", firstSpace.ID),
					resource.TestCheckResourceAttr(resourceName, "space_id", firstSpace.ID),
				),
			},
			{
				Config: testAccDashboardConfigurationSpaceConfig(resourceID, secondSpace.ID),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDashboardConfiguration(secondSpace, func(configuration *dashboardConfiguration) error {
						if configuration.SpaceID != secondSpace.ID {
							return fmt.Errorf("the dashboard configuration should belong to %s, but belongs to %s", secondSpace.ID, configuration.SpaceID)
						}

						return nil
					}),
					resource.TestCheckResourceAttr(resourceName, "id", secondSpace.ID),
					resource.TestCheckResourceAttr(resourceName, "space_id", secondSpace.ID),
				),
			},
		},
	})
}

// Octopus resolves a tag filter against the tags of its space, so it refuses a
// tag named by its ID and a name that matches nothing.
func TestAccDashboardConfigurationValidatesFilters(t *testing.T) {
	resourceID := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	space := NewTestSpace(t)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config:      testAccDashboardConfigurationTagIDConfig(resourceID, space.ID),
				ExpectError: regexp.MustCompile(`(?i)is\s+not\s+a\s+valid\s+tag`),
			},
			{
				Config:      testAccDashboardConfigurationUnknownTagConfig(resourceID, space.ID),
				ExpectError: regexp.MustCompile(`(?i)unable\s+to\s+find\s+matching\s+tag\s+from\s+canonical\s+tag\s+name`),
			},
			// Octopus keeps one copy of each filter, which Terraform could not
			// report as applied if the configuration named the same filter twice.
			{
				Config:      testAccDashboardConfigurationDuplicateConfig(resourceID, space.ID),
				ExpectError: regexp.MustCompile(`(?i)attribute\s+contains\s+duplicate\s+values`),
			},
		},
	})
}

func testAccCheckDashboardConfiguration(space *TestSpace, check func(*dashboardConfiguration) error) resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		configuration, err := getDashboardConfiguration(space.Client, space.ID)
		if err != nil {
			return fmt.Errorf("error retrieving dashboard configuration: %s", err)
		}

		return check(configuration)
	}
}

// Destroying this resource leaves the configuration in Octopus, because Octopus
// has nothing that removes the document - so the filters the resource last wrote
// are what the space keeps.
func testAccCheckDashboardConfigurationRetained(space *TestSpace) func(*terraform.State) error {
	return func(s *terraform.State) error {
		var found bool
		for _, state := range s.RootModule().Resources {
			if state.Type == "octopusdeploy_dashboard_configuration" {
				found = true
			}
		}

		if !found {
			return nil
		}

		configuration, err := getDashboardConfiguration(space.Client, space.ID)
		if err != nil {
			return fmt.Errorf("the dashboard configuration of %s should have been left in place: %s", space.ID, err)
		}

		if configuration.SpaceID != space.ID {
			return fmt.Errorf("the dashboard configuration should belong to %s, but belongs to %s", space.ID, configuration.SpaceID)
		}

		return nil
	}
}

// testAccDashboardConfigurationFixtures provides the entities and tags a
// configuration filters a dashboard by. The canonical tag names the filters use
// are the name of the tag set and the name of the tag joined with a slash, which
// is the casing Octopus reports them in, and naming them through those resources
// is also what makes Octopus create the tags before it is asked to filter a
// dashboard by them.
func testAccDashboardConfigurationFixtures(resourceID string) string {
	return fmt.Sprintf(`
data "octopusdeploy_lifecycles" "default" {
  ids          = null
  partial_name = "Default Lifecycle"
  skip         = 0
  take         = 1
}

resource "octopusdeploy_project_group" "%[1]s" {
  name = "%[1]s"
}

resource "octopusdeploy_project" "%[1]s" {
  lifecycle_id     = data.octopusdeploy_lifecycles.default.lifecycles[0].id
  name             = "%[1]s"
  project_group_id = octopusdeploy_project_group.%[1]s.id
}

resource "octopusdeploy_environment" "%[1]s" {
  name = "%[1]s"
}

resource "octopusdeploy_tenant" "%[1]s" {
  name = "%[1]s"
}

resource "octopusdeploy_tag_set" "%[1]s_project" {
  name   = "%[1]s-project"
  scopes = ["Project"]
  type   = "MultiSelect"
}

resource "octopusdeploy_tag" "%[1]s_project_apac" {
  name       = "APAC"
  color      = "#333333"
  tag_set_id = octopusdeploy_tag_set.%[1]s_project.id
}

resource "octopusdeploy_tag" "%[1]s_project_emea" {
  name       = "EMEA"
  color      = "#333333"
  tag_set_id = octopusdeploy_tag_set.%[1]s_project.id
}

resource "octopusdeploy_tag_set" "%[1]s_environment" {
  name   = "%[1]s-environment"
  scopes = ["Environment"]
  type   = "MultiSelect"
}

resource "octopusdeploy_tag" "%[1]s_environment" {
  name       = "Sydney"
  color      = "#333333"
  tag_set_id = octopusdeploy_tag_set.%[1]s_environment.id
}

resource "octopusdeploy_tag_set" "%[1]s_tenant" {
  name   = "%[1]s-tenant"
  scopes = ["Tenant"]
  type   = "MultiSelect"
}

resource "octopusdeploy_tag" "%[1]s_tenant" {
  name       = "acme"
  color      = "#333333"
  tag_set_id = octopusdeploy_tag_set.%[1]s_tenant.id
}
`, resourceID)
}

func testAccDashboardConfigurationFilteredConfig(resourceID, spaceID string, projectLimit int, hideInactiveProjects bool) string {
	return providerSpaceConfig(spaceID) + testAccDashboardConfigurationFixtures(resourceID) + fmt.Sprintf(`
resource "octopusdeploy_dashboard_configuration" "%[1]s" {
  space_id                 = "%[2]s"
  project_limit            = %[3]d
  hide_inactive_projects   = %[4]t
  included_project_group_ids = [octopusdeploy_project_group.%[1]s.id]
  included_project_ids       = [octopusdeploy_project.%[1]s.id]
  included_environment_ids   = [octopusdeploy_environment.%[1]s.id]
  included_tenant_ids        = [octopusdeploy_tenant.%[1]s.id]
  included_project_tags      = ["${octopusdeploy_tag_set.%[1]s_project.name}/${octopusdeploy_tag.%[1]s_project_apac.name}"]
  included_environment_tags  = ["${octopusdeploy_tag_set.%[1]s_environment.name}/${octopusdeploy_tag.%[1]s_environment.name}"]
  included_tenant_tags       = ["${octopusdeploy_tag_set.%[1]s_tenant.name}/${octopusdeploy_tag.%[1]s_tenant.name}"]
}
`, resourceID, spaceID, projectLimit, hideInactiveProjects)
}

func testAccDashboardConfigurationUpdatedConfig(resourceID, spaceID string, projectLimit int, hideInactiveProjects bool) string {
	return providerSpaceConfig(spaceID) + testAccDashboardConfigurationFixtures(resourceID) + fmt.Sprintf(`
resource "octopusdeploy_dashboard_configuration" "%[1]s" {
  space_id                = "%[2]s"
  project_limit           = %[3]d
  hide_inactive_projects  = %[4]t
  included_project_ids    = [octopusdeploy_project.%[1]s.id]
  included_environment_ids = [octopusdeploy_environment.%[1]s.id]
  included_project_tags   = ["${octopusdeploy_tag_set.%[1]s_project.name}/${octopusdeploy_tag.%[1]s_project_emea.name}"]
}
`, resourceID, spaceID, projectLimit, hideInactiveProjects)
}

func testAccDashboardConfigurationDefaultsConfig(resourceID, spaceID string) string {
	return providerSpaceConfig(spaceID) + fmt.Sprintf(`
resource "octopusdeploy_dashboard_configuration" "%[1]s" {
  space_id = "%[2]s"
}
`, resourceID, spaceID)
}

func testAccDashboardConfigurationSpaceConfig(resourceID, spaceID string) string {
	return providerSpaceConfig(spaceID) + fmt.Sprintf(`
resource "octopusdeploy_dashboard_configuration" "%[1]s" {
  space_id      = "%[2]s"
  project_limit = 4
}
`, resourceID, spaceID)
}

func testAccDashboardConfigurationTagIDConfig(resourceID, spaceID string) string {
	return providerSpaceConfig(spaceID) + testAccDashboardConfigurationFixtures(resourceID) + fmt.Sprintf(`
resource "octopusdeploy_dashboard_configuration" "%[1]s" {
  space_id              = "%[2]s"
  included_tenant_tags  = ["Tags-1"]
}
`, resourceID, spaceID)
}

func testAccDashboardConfigurationUnknownTagConfig(resourceID, spaceID string) string {
	return providerSpaceConfig(spaceID) + testAccDashboardConfigurationFixtures(resourceID) + fmt.Sprintf(`
resource "octopusdeploy_dashboard_configuration" "%[1]s" {
  space_id              = "%[2]s"
  included_tenant_tags  = ["%[1]s-tenant/nobody"]
}
`, resourceID, spaceID)
}

func testAccDashboardConfigurationDuplicateConfig(resourceID, spaceID string) string {
	return providerSpaceConfig(spaceID) + testAccDashboardConfigurationFixtures(resourceID) + fmt.Sprintf(`
resource "octopusdeploy_dashboard_configuration" "%[1]s" {
  space_id                 = "%[2]s"
  included_environment_ids = [octopusdeploy_environment.%[1]s.id, octopusdeploy_environment.%[1]s.id]
}
`, resourceID, spaceID)
}

func TestDashboardConfigurationPath(t *testing.T) {
	require.Equal(t, "/api/Spaces-1/dashboardconfiguration", dashboardConfigurationPath("Spaces-1"))
}

func TestExpandDashboardConfiguration(t *testing.T) {
	projectLimit := int64(7)

	model := &schemas.DashboardConfigurationResourceModel{
		HideInactiveProjects:    types.BoolValue(true),
		IncludedEnvironmentIDs:  util.FlattenStringList([]string{"Environments-1"}),
		IncludedEnvironmentTags: util.FlattenStringList([]string{"Environment/Production"}),
		IncludedProjectGroupIDs: util.FlattenStringList([]string{"ProjectGroups-1"}),
		IncludedProjectIDs:      util.FlattenStringList([]string{"Projects-1"}),
		IncludedProjectTags:     util.FlattenStringList([]string{"Lifecycle/Major"}),
		IncludedTenantIDs:       util.FlattenStringList([]string{"Tenants-1"}),
		IncludedTenantTags:      util.FlattenStringList([]string{"Tenant/acme"}),
		ProjectLimit:            types.Int64Value(projectLimit),
	}

	request := expandDashboardConfiguration(model)

	require.True(t, request.HideInactiveProjects)
	require.Equal(t, []string{"Environments-1"}, request.IncludedEnvironmentIDs)
	require.Equal(t, []string{"Environment/Production"}, request.IncludedEnvironmentTags)
	require.Equal(t, []string{"ProjectGroups-1"}, request.IncludedProjectGroupIDs)
	require.Equal(t, []string{"Projects-1"}, request.IncludedProjectIDs)
	require.Equal(t, []string{"Lifecycle/Major"}, request.IncludedProjectTags)
	require.Equal(t, []string{"Tenants-1"}, request.IncludedTenantIDs)
	require.Equal(t, []string{"Tenant/acme"}, request.IncludedTenantTags)
	require.NotNil(t, request.ProjectLimit)
	require.Equal(t, int64(7), *request.ProjectLimit)

	// A filter that names nothing is sent as an empty one, which is how Octopus
	// is told to clear it; sending nothing at all would leave it alone.
	model.IncludedProjectIDs = types.ListNull(types.StringType)
	request = expandDashboardConfiguration(model)
	require.NotNil(t, request.IncludedProjectIDs)
	require.Empty(t, request.IncludedProjectIDs)

	// A limit that is not configured is sent as no limit, which is how Octopus
	// is told to show every project the filters leave.
	model.ProjectLimit = types.Int64Null()
	require.Nil(t, expandDashboardConfiguration(model).ProjectLimit)
}

func TestFlattenDashboardConfiguration(t *testing.T) {
	projectLimit := int64(7)
	configuration := &dashboardConfiguration{
		ID:                      "DashboardConfigurations-1",
		SpaceID:                 "Spaces-1",
		HideInactiveProjects:    true,
		IncludedEnvironmentIDs:  []string{"Environments-1"},
		IncludedEnvironmentTags: []string{"Environment/Production"},
		IncludedProjectGroupIDs: []string{"ProjectGroups-1"},
		IncludedProjectIDs:      []string{"Projects-1"},
		IncludedProjectTags:     []string{"Lifecycle/Major"},
		IncludedTenantIDs:       []string{"Tenants-1"},
		IncludedTenantTags:      []string{"Tenant/acme"},
		ProjectLimit:            &projectLimit,
	}

	model := &schemas.DashboardConfigurationResourceModel{}
	flattenDashboardConfiguration(configuration, model)

	// The space is how Octopus refers to the configuration of a space, so it is
	// what this resource is addressed by - not the ID Octopus allocates for the
	// document it stores.
	require.Equal(t, "Spaces-1", model.GetID())
	require.Equal(t, "Spaces-1", model.SpaceID.ValueString())
	require.True(t, model.HideInactiveProjects.ValueBool())
	require.Equal(t, int64(7), model.ProjectLimit.ValueInt64())
	require.Equal(t, []string{"Environments-1"}, util.ExpandStringList(model.IncludedEnvironmentIDs))
	require.Equal(t, []string{"Environment/Production"}, util.ExpandStringList(model.IncludedEnvironmentTags))
	require.Equal(t, []string{"ProjectGroups-1"}, util.ExpandStringList(model.IncludedProjectGroupIDs))
	require.Equal(t, []string{"Projects-1"}, util.ExpandStringList(model.IncludedProjectIDs))
	require.Equal(t, []string{"Lifecycle/Major"}, util.ExpandStringList(model.IncludedProjectTags))
	require.Equal(t, []string{"Tenants-1"}, util.ExpandStringList(model.IncludedTenantIDs))
	require.Equal(t, []string{"Tenant/acme"}, util.ExpandStringList(model.IncludedTenantTags))

	// The defaults of a space that has no stored configuration are no filters at
	// all, no limit, and inactive projects shown.
	empty := &dashboardConfiguration{SpaceID: "Spaces-2"}
	flattenDashboardConfiguration(empty, model)

	require.Equal(t, "Spaces-2", model.GetID())
	require.True(t, model.ProjectLimit.IsNull())
	require.False(t, model.HideInactiveProjects.ValueBool())
	require.Len(t, util.ExpandStringList(model.IncludedProjectIDs), 0)
	require.Len(t, util.ExpandStringList(model.IncludedTenantTags), 0)
}

func TestFlattenDashboardConfigurationForDataSource(t *testing.T) {
	projectLimit := int64(7)
	configuration := &dashboardConfiguration{
		ID:                      "DashboardConfigurations-1",
		SpaceID:                 "Spaces-1",
		HideInactiveProjects:    false,
		IncludedProjectIDs:      []string{"Projects-1"},
		IncludedProjectGroupIDs: []string{"ProjectGroups-1"},
		ProjectLimit:            &projectLimit,
	}

	model := &schemas.DashboardConfigurationDataSourceModel{}
	flattenDashboardConfigurationForDataSource(configuration, model)

	require.Equal(t, "Spaces-1", model.ID.ValueString())
	require.Equal(t, "Spaces-1", model.SpaceID.ValueString())
	require.Equal(t, int64(7), model.ProjectLimit.ValueInt64())
	require.Equal(t, []string{"Projects-1"}, util.ExpandStringList(model.IncludedProjectIDs))
	require.Equal(t, []string{"ProjectGroups-1"}, util.ExpandStringList(model.IncludedProjectGroupIDs))

	flattenDashboardConfigurationForDataSource(&dashboardConfiguration{SpaceID: "Spaces-2"}, model)

	require.Equal(t, "Spaces-2", model.ID.ValueString())
	require.True(t, model.ProjectLimit.IsNull())
	require.False(t, model.HideInactiveProjects.ValueBool())
	require.Len(t, util.ExpandStringList(model.IncludedProjectIDs), 0)
}
