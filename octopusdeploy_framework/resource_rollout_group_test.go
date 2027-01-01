package octopusdeploy_framework

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/newclient"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/require"
)

func TestAccRolloutGroupBasic(t *testing.T) {
	t.Parallel()
	resourceID := testAccRolloutGroupResourceID()
	groupPrefix := "octopusdeploy_rollout_group." + resourceID

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccRolloutGroupConfig(resourceID, resourceID+" canary"),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckRolloutGroupExists(groupPrefix),
					resource.TestCheckResourceAttr(groupPrefix, "name", resourceID+" canary"),
					resource.TestCheckResourceAttrPair(groupPrefix, "project_id", "octopusdeploy_project."+resourceID, "id"),
					resource.TestCheckResourceAttrSet(groupPrefix, "id"),
					resource.TestCheckResourceAttrSet(groupPrefix, "space_id"),
					// A group no feature flag has been assigned to still reports
					// an empty list rather than nothing at all.
					resource.TestCheckResourceAttr(groupPrefix, "feature_flags.#", "0"),
				),
			},
			{
				ResourceName:      groupPrefix,
				ImportState:       true,
				ImportStateIdFunc: testAccRolloutGroupImportStateIdFunc(groupPrefix),
				ImportStateVerify: true,
			},
		},
	})
}

// Renaming a group is the one thing its modify endpoint does, so the name is
// the only attribute that can change without replacing the group; the identity
// Octopus gave it, and therefore the flags assigned to it, survive.
func TestAccRolloutGroupRenameKeepsItsIdentity(t *testing.T) {
	t.Parallel()
	resourceID := testAccRolloutGroupResourceID()
	groupPrefix := "octopusdeploy_rollout_group." + resourceID

	var groupID string

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccRolloutGroupConfig(resourceID, resourceID+" first"),
				Check: resource.ComposeTestCheckFunc(
					testAccRolloutGroupCaptureID(groupPrefix, &groupID),
				),
			},
			{
				Config: testAccRolloutGroupConfig(resourceID, resourceID+" second"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(groupPrefix, plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					testAccCheckRolloutGroupExists(groupPrefix),
					resource.TestCheckResourceAttr(groupPrefix, "name", resourceID+" second"),
					testAccRolloutGroupIDUnchanged(groupPrefix, &groupID),
					testAccCheckRolloutGroupAbsentByName(groupPrefix, resourceID+" first"),
				),
			},
		},
	})
}

// A project may hold only one group per name, and Octopus compares names
// case-insensitively, so the provider surfaces the server's message rather than
// letting two resources claim the same group.
func TestAccRolloutGroupRejectsDuplicateName(t *testing.T) {
	t.Parallel()
	resourceID := testAccRolloutGroupResourceID()

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config:      testAccRolloutGroupDuplicateNameConfig(resourceID),
				ExpectError: regexp.MustCompile(`(?s)already\s+exists\s+in\s+project`),
			},
		},
	})
}

// The uniqueness Octopus enforces is scoped to one project, so two projects may
// each hold a group of the same name.
func TestAccRolloutGroupAllowsTheSameNameInAnotherProject(t *testing.T) {
	t.Parallel()
	resourceID := testAccRolloutGroupResourceID()
	firstPrefix := "octopusdeploy_rollout_group." + resourceID
	secondPrefix := "octopusdeploy_rollout_group." + resourceID + "_other"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccRolloutGroupInTwoProjectsConfig(resourceID, resourceID+" shared"),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckRolloutGroupExists(firstPrefix),
					testAccCheckRolloutGroupExists(secondPrefix),
					resource.TestCheckResourceAttr(firstPrefix, "name", resourceID+" shared"),
					resource.TestCheckResourceAttr(secondPrefix, "name", resourceID+" shared"),
					resource.TestCheckResourceAttrPair(secondPrefix, "project_id", "octopusdeploy_project."+resourceID+"_other", "id"),
					testAccCheckRolloutGroupIDsDiffer(firstPrefix, secondPrefix),
				),
			},
		},
	})
}

// A rollout group cannot move between projects, so the project it belongs to is
// part of its identity and changing it replaces the group.
func TestAccRolloutGroupRequiresReplacementWhenTheProjectChanges(t *testing.T) {
	t.Parallel()
	resourceID := testAccRolloutGroupResourceID()
	groupPrefix := "octopusdeploy_rollout_group." + resourceID

	var groupID string

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccRolloutGroupInProjectConfig(resourceID, resourceID+" cohort", "octopusdeploy_project."+resourceID),
				Check: resource.ComposeTestCheckFunc(
					testAccRolloutGroupCaptureID(groupPrefix, &groupID),
				),
			},
			{
				Config: testAccRolloutGroupInProjectConfig(resourceID, resourceID+" cohort", "octopusdeploy_project."+resourceID+"_other"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(groupPrefix, plancheck.ResourceActionReplace),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					testAccCheckRolloutGroupExists(groupPrefix),
					resource.TestCheckResourceAttrPair(groupPrefix, "project_id", "octopusdeploy_project."+resourceID+"_other", "id"),
					testAccRolloutGroupIDReplaced(groupPrefix, &groupID),
				),
			},
		},
	})
}

func TestAccRolloutGroupValidatesName(t *testing.T) {
	t.Parallel()
	resourceID := testAccRolloutGroupResourceID()

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config:      testAccRolloutGroupConfig(resourceID, ""),
				ExpectError: regexp.MustCompile(`(?s)string\s+length\s+must\s+be\s+between`),
			},
			{
				Config:      testAccRolloutGroupConfig(resourceID, strings.Repeat("g", schemas.RolloutGroupMaxLength+1)),
				ExpectError: regexp.MustCompile(`(?s)string\s+length\s+must\s+be\s+between`),
			},
		},
	})
}

// Octopus trims a padded name as it stores it, so a padded name would never
// match the state, and it refuses names with `/`, `{` or `}` or made only of
// dots; all of these are refused while planning rather than at apply.
func TestAccRolloutGroupRefusesPaddedAndInvalidNames(t *testing.T) {
	t.Parallel()
	resourceID := testAccRolloutGroupResourceID()

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config:      testAccRolloutGroupConfig(resourceID, "  "+resourceID+" padded  "),
				ExpectError: regexp.MustCompile(`(?s)starts\s+or\s+ends\s+with\s+white\s+space`),
			},
			{
				Config:      testAccRolloutGroupConfig(resourceID, "   "),
				ExpectError: regexp.MustCompile(`(?s)empty\s+or\s+nothing\s+but\s+white\s+space`),
			},
			{
				Config:      testAccRolloutGroupConfig(resourceID, resourceID+"/slash"),
				ExpectError: regexp.MustCompile(`(?s)contains\s+` + "`" + `/` + "`" + `, ` + "`" + `{` + "`" + ` or ` + "`" + `}` + "`"),
			},
			{
				Config:      testAccRolloutGroupConfig(resourceID, "..."),
				ExpectError: regexp.MustCompile(`(?s)made\s+only\s+of\s+dots`),
			},
		},
	})
}

// A blank or padded identifier fails every request it is used in, so it is
// refused while planning rather than at apply.
func TestAccRolloutGroupRefusesBlankIdentifiers(t *testing.T) {
	t.Parallel()
	resourceID := testAccRolloutGroupResourceID()

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config:      testAccRolloutGroupConfigWithProjectID(resourceID, resourceID+" cohort", ""),
				ExpectError: regexp.MustCompile(`(?s)empty\s+or\s+nothing\s+but\s+white\s+space`),
			},
			{
				Config:      testAccRolloutGroupConfigWithSpaceID(resourceID, resourceID+" cohort", " Spaces-1"),
				ExpectError: regexp.MustCompile(`(?s)starts\s+or\s+ends\s+with\s+white\s+space`),
			},
		},
	})
}

// Octopus derives a group's membership from the flags that name it, so the
// group reports the flags that use it; that is also what makes an in-use group
// undeletable, which is why the flag is destroyed before the group.
func TestAccRolloutGroupReportsTheFlagsThatUseIt(t *testing.T) {
	t.Parallel()
	resourceID := testAccRolloutGroupResourceID()
	groupPrefix := "octopusdeploy_rollout_group." + resourceID
	flagPrefix := "octopusdeploy_feature_flag." + resourceID

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				// The group has to exist before the flag can name it, so at the
				// end of the first apply the group has not been read since the
				// flag was created and reports no usage yet.
				Config: testAccRolloutGroupWithFeatureFlagConfig(resourceID),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckRolloutGroupExists(groupPrefix),
					resource.TestCheckResourceAttrPair(flagPrefix, "rollout_group_id", groupPrefix, "id"),
					resource.TestCheckResourceAttr(groupPrefix, "feature_flags.#", "0"),
				),
			},
			{
				// Refreshing the group reads the membership Octopus derived, and
				// changes nothing else: the membership is read-only, so it can
				// never make the next plan non-empty.
				Config: testAccRolloutGroupWithFeatureFlagConfig(resourceID),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(groupPrefix, "feature_flags.#", "1"),
					resource.TestCheckResourceAttrPair(groupPrefix, "feature_flags.0.id", flagPrefix, "id"),
					resource.TestCheckResourceAttr(groupPrefix, "feature_flags.0.name", resourceID+" flag"),
				),
			},
		},
	})
}

func TestParseRolloutGroupImportID(t *testing.T) {
	projectID, groupID, ok := parseRolloutGroupImportID("Projects-123:RolloutGroups-1")
	require.True(t, ok)
	require.Equal(t, "Projects-123", projectID)
	require.Equal(t, "RolloutGroups-1", groupID)

	for _, invalid := range []string{"", "Projects-123", "Projects-123:RolloutGroups-1:extra", ":RolloutGroups-1", "Projects-123:", ":"} {
		_, _, ok := parseRolloutGroupImportID(invalid)
		require.False(t, ok, invalid)
	}
}

func TestPreserveRolloutGroupIdentity(t *testing.T) {
	model := schemas.RolloutGroupResourceModel{
		ProjectID: types.StringValue("Projects-2"),
		SpaceID:   types.StringValue("Spaces-1"),
	}

	// The server answers the canonical spelling; a configuration in another
	// case must keep its own spelling, or every plan would replace the group.
	preserveRolloutGroupIdentity(&model, types.StringValue("projects-2"), types.StringValue("spaces-1"))
	require.Equal(t, "projects-2", model.ProjectID.ValueString())
	require.Equal(t, "spaces-1", model.SpaceID.ValueString())

	// Unknown or empty values keep the answer Octopus gave.
	preserveRolloutGroupIdentity(&model, types.StringUnknown(), types.StringValue(""))
	require.Equal(t, "projects-2", model.ProjectID.ValueString())
	require.Equal(t, "spaces-1", model.SpaceID.ValueString())
}

func TestResolveRolloutGroupSpaceID(t *testing.T) {
	client := newclient.NewClientS(&newclient.HttpSession{}, "Spaces-7")

	require.Equal(t, "Spaces-7", resolveRolloutGroupSpaceID(client, types.StringNull()))
	require.Equal(t, "Spaces-7", resolveRolloutGroupSpaceID(client, types.StringValue("")))
	require.Equal(t, "Spaces-9", resolveRolloutGroupSpaceID(client, types.StringValue("Spaces-9")))
}

func TestRolloutGroupPaths(t *testing.T) {
	// Every rollout group endpoint is scoped to the project as well as the
	// space, and the server refuses a group whose project does not match the
	// one in the path.
	require.Equal(t, "/api/Spaces-1/projects/Projects-2/featuretoggles/rollout-groups", rolloutGroupsPath("Spaces-1", "Projects-2"))
	require.Equal(t, "/api/Spaces-1/projects/Projects-2/featuretoggles/rollout-groups/RolloutGroups-3", rolloutGroupPath("Spaces-1", "Projects-2", "RolloutGroups-3"))
}

func TestFlattenRolloutGroup(t *testing.T) {
	group := &rolloutGroup{
		ID:        "RolloutGroups-3",
		SpaceID:   "Spaces-1",
		ProjectID: "Projects-2",
		Name:      "canary",
		FeatureToggleUsages: []rolloutGroupFeatureUsage{
			{ID: "FeatureToggles-9", Name: "Checkout redesign"},
		},
	}

	var model schemas.RolloutGroupResourceModel
	flattenRolloutGroup(group, &model)

	require.Equal(t, "RolloutGroups-3", model.ID.ValueString())
	require.Equal(t, "canary", model.Name.ValueString())
	require.Equal(t, "Projects-2", model.ProjectID.ValueString())
	require.Equal(t, "Spaces-1", model.SpaceID.ValueString())
	require.Len(t, model.FeatureFlags.Elements(), 1)

	usage, ok := model.FeatureFlags.Elements()[0].(types.Object)
	require.True(t, ok)
	require.Equal(t, types.StringValue("FeatureToggles-9"), usage.Attributes()["id"])
	require.Equal(t, types.StringValue("Checkout redesign"), usage.Attributes()["name"])
}

func TestFlattenRolloutGroupForDataSource(t *testing.T) {
	value, diags := flattenRolloutGroupForDataSource(&rolloutGroup{
		ID:                  "RolloutGroups-3",
		SpaceID:             "Spaces-1",
		ProjectID:           "Projects-2",
		Name:                "canary",
		FeatureToggleUsages: nil,
	})
	require.False(t, diags.HasError())

	object, ok := value.(types.Object)
	require.True(t, ok)
	require.Equal(t, types.StringValue("RolloutGroups-3"), object.Attributes()["id"])
	require.Equal(t, types.StringValue("canary"), object.Attributes()["name"])
	require.Equal(t, types.StringValue("Projects-2"), object.Attributes()["project_id"])
	require.Equal(t, types.StringValue("Spaces-1"), object.Attributes()["space_id"])

	// A group that no flag uses still carries an empty list.
	featureFlags, ok := object.Attributes()["feature_flags"].(types.List)
	require.True(t, ok)
	require.Empty(t, featureFlags.Elements())
}

func TestFilterRolloutGroups(t *testing.T) {
	groups := []*rolloutGroup{
		{ID: "RolloutGroups-1", Name: "canary"},
		{ID: "RolloutGroups-2", Name: "Canary archive"},
		{ID: "RolloutGroups-3", Name: "blue-green"},
	}

	require.Len(t, filterRolloutGroups(groups, nil, "", ""), 3)

	// The name filter matches the whole name but ignores case, because Octopus
	// compares rollout group names case-insensitively.
	exact := filterRolloutGroups(groups, nil, "canary", "")
	require.Len(t, exact, 1)
	require.Equal(t, "RolloutGroups-1", exact[0].ID)

	caseInsensitive := filterRolloutGroups(groups, nil, "CANARY ARCHIVE", "")
	require.Len(t, caseInsensitive, 1)
	require.Equal(t, "RolloutGroups-2", caseInsensitive[0].ID)

	// An exact name that is only part of a name matches nothing, which is what
	// separates it from the partial name.
	require.Empty(t, filterRolloutGroups(groups, nil, "canar", ""))

	partial := filterRolloutGroups(groups, nil, "", "CANARY")
	require.Len(t, partial, 2)

	byID := filterRolloutGroups(groups, []string{"RolloutGroups-3"}, "", "")
	require.Len(t, byID, 1)
	require.Equal(t, "blue-green", byID[0].Name)

	require.Empty(t, filterRolloutGroups(groups, []string{"RolloutGroups-9"}, "", ""))
}

func TestPageRolloutGroups(t *testing.T) {
	groups := []*rolloutGroup{
		{ID: "RolloutGroups-1"},
		{ID: "RolloutGroups-2"},
		{ID: "RolloutGroups-3"},
	}

	require.Len(t, pageRolloutGroups(groups, 0, 0), 3)
	require.Len(t, pageRolloutGroups(groups, 1, 0), 2)
	require.Len(t, pageRolloutGroups(groups, 0, 2), 2)
	require.Len(t, pageRolloutGroups(groups, 2, 2), 1)
	require.Empty(t, pageRolloutGroups(groups, 5, 2))
}

func testAccCheckRolloutGroupExists(name string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[name]
		if !ok {
			return fmt.Errorf("not found: %s", name)
		}

		if rs.Primary.ID == "" {
			return fmt.Errorf("no ID is set")
		}

		if _, err := getRolloutGroup(octoClient, octoClient.GetSpaceID(), rs.Primary.Attributes["project_id"], rs.Primary.ID); err != nil {
			return fmt.Errorf("error retrieving rollout group: %s", err)
		}

		return nil
	}
}

// testAccCheckRolloutGroupAbsentByName checks that no group of the project the
// named resource belongs to still carries a name, which is how a rename is
// told apart from a create that left the old group behind.
func testAccCheckRolloutGroupAbsentByName(name string, absent string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[name]
		if !ok {
			return fmt.Errorf("not found: %s", name)
		}

		groups, err := listRolloutGroups(octoClient, octoClient.GetSpaceID(), rs.Primary.Attributes["project_id"], "")
		if err != nil {
			return fmt.Errorf("error retrieving rollout groups: %s", err)
		}

		for _, group := range groups {
			if strings.EqualFold(group.Name, absent) {
				return fmt.Errorf("the rollout group '%s' should have been renamed away from %s", group.ID, absent)
			}
		}

		return nil
	}
}

func testAccCheckRolloutGroupIDsDiffer(first string, second string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		firstGroup, ok := s.RootModule().Resources[first]
		if !ok {
			return fmt.Errorf("not found: %s", first)
		}

		secondGroup, ok := s.RootModule().Resources[second]
		if !ok {
			return fmt.Errorf("not found: %s", second)
		}

		if firstGroup.Primary.ID == secondGroup.Primary.ID {
			return fmt.Errorf("both projects hold %s, so the group was not created per project", firstGroup.Primary.ID)
		}

		return nil
	}
}

// testAccRolloutGroupCaptureID remembers the identifier Octopus gave a group so
// a later step can check that renaming it or moving it kept or replaced it.
func testAccRolloutGroupCaptureID(name string, destination *string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[name]
		if !ok {
			return fmt.Errorf("not found: %s", name)
		}

		*destination = rs.Primary.ID
		if *destination == "" {
			return fmt.Errorf("no rollout group identifier stored")
		}

		return nil
	}
}

func testAccRolloutGroupIDUnchanged(name string, expected *string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[name]
		if !ok {
			return fmt.Errorf("not found: %s", name)
		}

		if rs.Primary.ID != *expected {
			return fmt.Errorf("the rollout group was replaced: %s became %s", *expected, rs.Primary.ID)
		}

		return nil
	}
}

// testAccRolloutGroupIDReplaced is the inverse: moving a group to another
// project gives it a new identity because its old one belonged to the first
// project.
func testAccRolloutGroupIDReplaced(name string, expected *string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[name]
		if !ok {
			return fmt.Errorf("not found: %s", name)
		}

		if rs.Primary.ID == *expected {
			return fmt.Errorf("the rollout group %s was carried between projects, which Octopus does not allow", *expected)
		}

		return nil
	}
}

func testAccRolloutGroupImportStateIdFunc(resourceName string) resource.ImportStateIdFunc {
	return func(s *terraform.State) (string, error) {
		rs, ok := s.RootModule().Resources[resourceName]
		if !ok {
			return "", fmt.Errorf("not found: %s", resourceName)
		}

		return fmt.Sprintf("%s:%s", rs.Primary.Attributes["project_id"], rs.Primary.ID), nil
	}
}

// testAccRolloutGroupResourceID returns a random identifier that is usable as a
// Terraform resource name and as the name of a project and a group.
func testAccRolloutGroupResourceID() string {
	return strings.ToLower(acctest.RandStringFromCharSet(20, acctest.CharSetAlpha))
}

// testAccRolloutGroupFixtures provides the two projects a rollout group can
// belong to, which is what both the per-project uniqueness rule and the
// replacement on project change are checked against.
func testAccRolloutGroupFixtures(resourceID string) string {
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

resource "octopusdeploy_project" "%[1]s_other" {
  lifecycle_id     = data.octopusdeploy_lifecycles.default.lifecycles[0].id
  name             = "%[1]s-other"
  project_group_id = octopusdeploy_project_group.%[1]s.id
}
`, resourceID)
}

func testAccRolloutGroupConfig(resourceID string, name string) string {
	return testAccRolloutGroupFixtures(resourceID) + fmt.Sprintf(`
resource "octopusdeploy_rollout_group" "%[1]s" {
  project_id = octopusdeploy_project.%[1]s.id
  name       = "%[2]s"
}
`, resourceID, name)
}

// testAccRolloutGroupInProjectConfig places one group in one of the two fixture
// projects, so a later step can move it to the other.
// testAccRolloutGroupConfigWithProjectID names the project by a literal
// identifier, so a blank or padded one can be sent to the validator.
func testAccRolloutGroupConfigWithProjectID(resourceID string, name string, projectID string) string {
	return testAccRolloutGroupFixtures(resourceID) + fmt.Sprintf(`
resource "octopusdeploy_rollout_group" "%[1]s" {
  project_id = "%[3]s"
  name       = "%[2]s"
}
`, resourceID, name, projectID)
}

// testAccRolloutGroupConfigWithSpaceID names the space by a literal
// identifier, so a padded one can be sent to the validator.
func testAccRolloutGroupConfigWithSpaceID(resourceID string, name string, spaceID string) string {
	return testAccRolloutGroupFixtures(resourceID) + fmt.Sprintf(`
resource "octopusdeploy_rollout_group" "%[1]s" {
  project_id = octopusdeploy_project.%[1]s.id
  space_id   = "%[3]s"
  name       = "%[2]s"
}
`, resourceID, name, spaceID)
}

func testAccRolloutGroupInProjectConfig(resourceID string, name string, projectResourceName string) string {
	return testAccRolloutGroupFixtures(resourceID) + fmt.Sprintf(`
resource "octopusdeploy_rollout_group" "%[1]s" {
  project_id = %[3]s.id
  name       = "%[2]s"
}
`, resourceID, name, projectResourceName)
}

func testAccRolloutGroupInTwoProjectsConfig(resourceID string, name string) string {
	return testAccRolloutGroupFixtures(resourceID) + fmt.Sprintf(`
resource "octopusdeploy_rollout_group" "%[1]s" {
  project_id = octopusdeploy_project.%[1]s.id
  name       = "%[2]s"
}

resource "octopusdeploy_rollout_group" "%[1]s_other" {
  project_id = octopusdeploy_project.%[1]s_other.id
  name       = "%[2]s"
}
`, resourceID, name)
}

// The second resource names the group the first one registered, in the other
// case, so the provider has to report the project that already holds it.
// depends_on keeps the two creations ordered, which makes the failure the
// server raises rather than a race between them.
func testAccRolloutGroupDuplicateNameConfig(resourceID string) string {
	return testAccRolloutGroupFixtures(resourceID) + fmt.Sprintf(`
resource "octopusdeploy_rollout_group" "%[1]s_lower" {
  project_id = octopusdeploy_project.%[1]s.id
  name       = "%[2]s"
}

resource "octopusdeploy_rollout_group" "%[1]s_upper" {
  project_id = octopusdeploy_project.%[1]s.id
  name       = "%[3]s"

  depends_on = [octopusdeploy_rollout_group.%[1]s_lower]
}
`, resourceID, strings.ToLower(resourceID)+" cohort", strings.ToUpper(resourceID)+" COHORT")
}

// testAccRolloutGroupWithFeatureFlagConfig assigns a feature flag to a rollout
// group so the group has a usage to report. The flag needs no environments: the
// membership of a group is decided by the flag naming it, not by what the flag
// rolls out.
func testAccRolloutGroupWithFeatureFlagConfig(resourceID string) string {
	return testAccRolloutGroupFixtures(resourceID) + fmt.Sprintf(`
resource "octopusdeploy_rollout_group" "%[1]s" {
  project_id = octopusdeploy_project.%[1]s.id
  name       = "%[1]s cohort"
}

resource "octopusdeploy_feature_flag" "%[1]s" {
  project_id       = octopusdeploy_project.%[1]s.id
  name             = "%[1]s flag"
  slug             = "%[1]s-flag"
  rollout_group_id = octopusdeploy_rollout_group.%[1]s.id

  environments = []
}
`, resourceID)
}

// TestFlattenRolloutGroupFeatureFlagsKeepsAnEmptyList checks the read-only
// usage list is empty rather than null for a group nothing uses, so the element
// count is always readable.
func TestFlattenRolloutGroupFeatureFlagsKeepsAnEmptyList(t *testing.T) {
	require.Empty(t, flattenRolloutGroupFeatureFlags(nil).Elements())
	require.Equal(t, 1, len(flattenRolloutGroupFeatureFlags([]rolloutGroupFeatureUsage{{ID: "FeatureToggles-1", Name: "one"}}).Elements()))
}
