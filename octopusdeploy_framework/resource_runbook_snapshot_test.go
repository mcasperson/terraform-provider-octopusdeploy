package octopusdeploy_framework

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/newclient"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/require"
)

// A snapshot is taken by Octopus from a runbook, which names the versions of any
// packages the runbook process uses, so everything the configuration declares
// round-trips and everything Octopus freezes is reported back.
func TestAccRunbookSnapshotCapturesARunbook(t *testing.T) {
	t.Parallel()
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	prefix := "octopusdeploy_runbook_snapshot." + localName
	space := NewTestSpace(t)

	var snapshotID string

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testAccRunbookSnapshotCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccRunbookSnapshotConfig(localName, space, "Maintenance", "Run before the upgrade"),
				Check: resource.ComposeTestCheckFunc(
					testAccRunbookSnapshotExists(prefix),
					testAccRunbookSnapshotCaptureID(prefix, &snapshotID),
					resource.TestCheckResourceAttr(prefix, "name", "Maintenance"),
					resource.TestCheckResourceAttr(prefix, "notes", "Run before the upgrade"),
					resource.TestCheckResourceAttrPair(prefix, "project_id", "octopusdeploy_project."+localName, "id"),
					resource.TestCheckResourceAttrPair(prefix, "runbook_id", "octopusdeploy_runbook."+localName, "id"),
					resource.TestCheckResourceAttrPair(prefix, "space_id", "octopusdeploy_runbook."+localName, "space_id"),
					// The frozen process and variables are what a run of this
					// snapshot executes and reads, and Octopus names them.
					resource.TestCheckResourceAttrSet(prefix, "assembled"),
					resource.TestCheckResourceAttrSet(prefix, "frozen_runbook_process_id"),
					resource.TestCheckResourceAttrSet(prefix, "frozen_project_variable_set_id"),
					resource.TestCheckResourceAttrSet(prefix, "project_variable_set_snapshot_id"),
					resource.TestCheckResourceAttr(prefix, "library_variable_set_snapshot_ids.#", "0"),
					resource.TestCheckResourceAttr(prefix, "selected_packages.#", "0"),
				),
			},
			{
				ResourceName:      prefix,
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				// Renaming and re-noting the same snapshot is an update: the
				// identifier and the frozen copies of the process and the
				// variables survive it.
				Config: testAccRunbookSnapshotConfig(localName, space, "Maintenance window", "Run before the upgrade to 2.0"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(prefix, plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					testAccRunbookSnapshotExists(prefix),
					resource.TestCheckResourceAttr(prefix, "name", "Maintenance window"),
					resource.TestCheckResourceAttr(prefix, "notes", "Run before the upgrade to 2.0"),
					testAccRunbookSnapshotIDUnchanged(prefix, &snapshotID),
				),
			},
			{
				// Leaving the notes out clears them, which is what the modify
				// endpoint does with the empty value the provider sends.
				Config: testAccRunbookSnapshotWithoutNotesConfig(localName, space, "Maintenance window"),
				Check: resource.ComposeTestCheckFunc(
					testAccRunbookSnapshotExists(prefix),
					testAccRunbookSnapshotIDUnchanged(prefix, &snapshotID),
					resource.TestCheckNoResourceAttr(prefix, "notes"),
				),
			},
		},
	})
}

// Deleting a runbook deletes the snapshots Octopus took from it, so a snapshot
// that has gone is dropped from state and recreated rather than reported as an
// error.
func TestAccRunbookSnapshotDeletedWithItsRunbookIsRecreated(t *testing.T) {
	t.Parallel()
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	prefix := "octopusdeploy_runbook_snapshot." + localName
	space := NewTestSpace(t)

	var snapshotID string

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testAccRunbookSnapshotCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccRunbookSnapshotConfig(localName, space, "Maintenance", "Run before the upgrade"),
				Check: resource.ComposeTestCheckFunc(
					testAccRunbookSnapshotCaptureID(prefix, &snapshotID),
				),
			},
			{
				PreConfig: func() {
					if snapshotID == "" {
						t.Fatal("runbook snapshot ID was not captured")
					}
					if err := deleteRunbookSnapshot(octoClient, space.ID, snapshotID); err != nil {
						t.Fatalf("delete runbook snapshot outside Terraform: %s", err)
					}
				},
				Config: testAccRunbookSnapshotConfig(localName, space, "Maintenance", "Run before the upgrade"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(prefix, plancheck.ResourceActionCreate),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					testAccRunbookSnapshotExists(prefix),
					testAccRunbookSnapshotIDReplaced(prefix, &snapshotID),
				),
			},
		},
	})
}

// Octopus keeps snapshot names unique within a project without regard to case,
// so the second snapshot of that name is refused with the reason rather than
// quietly renamed.
func TestAccRunbookSnapshotNameMustBeUniqueWithinAProject(t *testing.T) {
	t.Parallel()
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	space := NewTestSpace(t)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config:      testAccRunbookSnapshotDuplicateNameConfig(localName, space),
				ExpectError: regexp.MustCompile(`(?s)RunbookSnapshot\s+.(maintenance|MAINTENANCE).\s+already\s+exists\s+for\s+this\s+project`),
			},
		},
	})
}

// The provider applies the limit Octopus applies to the notes, so an overlong
// value is reported before a snapshot is taken.
func TestAccRunbookSnapshotRejectsOverlongNotes(t *testing.T) {
	t.Parallel()
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	space := NewTestSpace(t)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config:      testAccRunbookSnapshotConfig(localName, space, "Maintenance", strings.Repeat("x", schemas.RunbookSnapshotNotesMaxLength+1)),
				ExpectError: regexp.MustCompile(`(?s)notes\s+string\s+length\s+must\s+be\s+at\s+most\s+200`),
			},
		},
	})
}

// A snapshot belongs to the runbook it was taken from, and no endpoint repoints
// it at another one, so naming a different runbook replaces the snapshot.
func TestAccRunbookSnapshotChangeOfRunbookReplacesIt(t *testing.T) {
	t.Parallel()
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	prefix := "octopusdeploy_runbook_snapshot." + localName
	space := NewTestSpace(t)

	var snapshotID string

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testAccRunbookSnapshotCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccRunbookSnapshotBetweenTwoRunbooksConfig(localName, space, "first"),
				Check: resource.ComposeTestCheckFunc(
					testAccRunbookSnapshotCaptureID(prefix, &snapshotID),
					resource.TestCheckResourceAttrPair(prefix, "runbook_id", "octopusdeploy_runbook."+localName+"_first", "id"),
				),
			},
			{
				Config: testAccRunbookSnapshotBetweenTwoRunbooksConfig(localName, space, "second"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(prefix, plancheck.ResourceActionReplace),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					testAccRunbookSnapshotExists(prefix),
					resource.TestCheckResourceAttrPair(prefix, "runbook_id", "octopusdeploy_runbook."+localName+"_second", "id"),
					testAccRunbookSnapshotIDReplaced(prefix, &snapshotID),
					// The snapshot of the first runbook is gone rather than
					// left behind, which no endpoint of Octopus could do on
					// its own.
					testAccRunbookSnapshotAbsentFromRunbook(localName, space, "first"),
				),
			},
		},
	})
}

func TestResolveRunbookSnapshotSpaceID(t *testing.T) {
	client := newclient.NewClientS(&newclient.HttpSession{}, "Spaces-7")

	require.Equal(t, "Spaces-7", resolveRunbookSnapshotSpaceID(client, types.StringNull()))
	require.Equal(t, "Spaces-7", resolveRunbookSnapshotSpaceID(client, types.StringValue("")))
	require.Equal(t, "Spaces-9", resolveRunbookSnapshotSpaceID(client, types.StringValue("Spaces-9")))
}

func TestRunbookSnapshotPaths(t *testing.T) {
	require.Equal(t, "/api/Spaces-1/runbookSnapshots", runbookSnapshotsPath("Spaces-1"))
	require.Equal(t, "/api/Spaces-1/runbookSnapshots/RunbookSnapshots-2", runbookSnapshotPath("Spaces-1", "RunbookSnapshots-2"))
}

func TestRunbookSnapshotString(t *testing.T) {
	require.True(t, runbookSnapshotString("").IsNull())
	require.Equal(t, "Run before the upgrade", runbookSnapshotString("Run before the upgrade").ValueString())
}

func TestRunbookSnapshotCreateRequestFromPlan(t *testing.T) {
	plan := schemas.RunbookSnapshotResourceModel{
		ProjectID: types.StringValue("Projects-3"),
		RunbookID: types.StringValue("Runbooks-2"),
		Name:      types.StringValue("Maintenance"),
		Notes:     types.StringValue("Run before the upgrade"),
	}

	created := runbookSnapshotCreateRequestFromPlan(plan)
	require.Equal(t, "Projects-3", created.ProjectID)
	require.Equal(t, "Runbooks-2", created.RunbookID)
	require.Equal(t, "Maintenance", created.Name)
	require.Equal(t, "Run before the upgrade", created.Notes)

	// A snapshot whose notes were left out asks Octopus for no notes at all,
	// which is what clears them on a snapshot that has them.
	plan.Notes = types.StringNull()
	require.Empty(t, runbookSnapshotCreateRequestFromPlan(plan).Notes)
}

// The modify endpoint replaces the package selections of a snapshot, so the ones
// it already runs with are sent back with the new name and notes.
func TestRunbookSnapshotModifyRequestKeepsThePackageSelections(t *testing.T) {
	plan := schemas.RunbookSnapshotResourceModel{
		Name:  types.StringValue("Maintenance window"),
		Notes: types.StringNull(),
		SelectedPackages: types.ListValueMust(
			types.ObjectType{AttrTypes: schemas.RunbookSnapshotSelectedPackageObjectType()},
			[]attr.Value{
				types.ObjectValueMust(schemas.RunbookSnapshotSelectedPackageObjectType(), map[string]attr.Value{
					"action_name":            types.StringValue("Deploy the tool"),
					"package_reference_name": types.StringValue("Acme.Tool"),
					"step_name":              types.StringNull(),
					"version":                types.StringValue("2.0.0"),
				}),
			},
		),
	}

	modified := runbookSnapshotModifyRequestFromPlan(plan)
	require.Equal(t, "Maintenance window", modified.Name)
	require.Empty(t, modified.Notes)
	require.Len(t, modified.SelectedPackages, 1)
	require.Equal(t, "Acme.Tool", modified.SelectedPackages[0].PackageReferenceName)
	require.Equal(t, "2.0.0", modified.SelectedPackages[0].Version)
	require.Empty(t, modified.SelectedPackages[0].StepName)
}

func TestRunbookSnapshotSelectedPackagesFromPlan(t *testing.T) {
	elementType := types.ObjectType{AttrTypes: schemas.RunbookSnapshotSelectedPackageObjectType()}

	require.Empty(t, runbookSnapshotSelectedPackagesFromPlan(types.ListNull(elementType)))
	require.Empty(t, runbookSnapshotSelectedPackagesFromPlan(types.ListUnknown(elementType)))
	require.Empty(t, runbookSnapshotSelectedPackagesFromPlan(types.ListValueMust(elementType, []attr.Value{})))
}

func TestFlattenRunbookSnapshot(t *testing.T) {
	record := &runbookSnapshot{
		ID:                            "RunbookSnapshots-2",
		Name:                          "Maintenance window",
		Notes:                         "",
		RunbookID:                     "Runbooks-2",
		ProjectID:                     "Projects-3",
		SpaceID:                       "Spaces-1",
		Assembled:                     "2026-12-21T02:11:27.229+00:00",
		FrozenRunbookProcessID:        "RunbookProcess-Runbooks-2-s-0-ZMHSK",
		FrozenProjectVariableSetID:    "variableset-Projects-3-s-0-N5LG4",
		ProjectVariableSetSnapshotID:  "variableset-Projects-3-s-0-N5LG4",
		LibraryVariableSetSnapshotIDs: []string{"variableset-Projects-3-s-0-LIBRA"},
		SelectedPackages: []runbookSnapshotSelectedPackage{
			{ActionName: "Deploy the tool", PackageReferenceName: "Acme.Tool", Version: "2.0.0"},
		},
	}

	var model schemas.RunbookSnapshotResourceModel
	flattenRunbookSnapshot(record, &model)

	require.Equal(t, "RunbookSnapshots-2", model.ID.ValueString())
	require.Equal(t, "Spaces-1", model.SpaceID.ValueString())
	require.Equal(t, "Projects-3", model.ProjectID.ValueString())
	require.Equal(t, "Runbooks-2", model.RunbookID.ValueString())
	require.Equal(t, "Maintenance window", model.Name.ValueString())
	// Octopus answers with an empty string for the notes it does not hold,
	// which is stored as absent.
	require.True(t, model.Notes.IsNull())
	require.Equal(t, "2026-12-21T02:11:27.229+00:00", model.Assembled.ValueString())
	require.Equal(t, "RunbookProcess-Runbooks-2-s-0-ZMHSK", model.FrozenRunbookProcessID.ValueString())
	require.Len(t, model.LibraryVariableSetSnapshotIDs.Elements(), 1)

	require.Len(t, model.SelectedPackages.Elements(), 1)
	chosen, ok := model.SelectedPackages.Elements()[0].(types.Object)
	require.True(t, ok)
	require.Equal(t, types.StringValue("Acme.Tool"), chosen.Attributes()["package_reference_name"])
	require.Equal(t, types.StringValue("2.0.0"), chosen.Attributes()["version"])
	// A package of an action that is not part of a named step answers with an
	// empty step name, which is stored as absent.
	require.True(t, chosen.Attributes()["step_name"].(types.String).IsNull())
}

func TestFlattenRunbookSnapshotForDataSource(t *testing.T) {
	value, diags := flattenRunbookSnapshotForDataSource(&runbookSnapshot{
		ID:                           "RunbookSnapshots-2",
		Name:                         "Maintenance window",
		Notes:                        "Run before the upgrade",
		RunbookID:                    "Runbooks-2",
		ProjectID:                    "Projects-3",
		SpaceID:                      "Spaces-1",
		Assembled:                    "2026-12-21T02:11:27.229+00:00",
		FrozenRunbookProcessID:       "RunbookProcess-Runbooks-2-s-0-ZMHSK",
		FrozenProjectVariableSetID:   "variableset-Projects-3-s-0-N5LG4",
		ProjectVariableSetSnapshotID: "variableset-Projects-3-s-0-N5LG4",
	})
	require.False(t, diags.HasError())

	object, ok := value.(types.Object)
	require.True(t, ok)
	require.Equal(t, types.StringValue("RunbookSnapshots-2"), object.Attributes()["id"])
	require.Equal(t, types.StringValue("Spaces-1"), object.Attributes()["space_id"])
	require.Equal(t, types.StringValue("Runbooks-2"), object.Attributes()["runbook_id"])
	require.Equal(t, types.StringValue("Run before the upgrade"), object.Attributes()["notes"])
	require.False(t, object.Attributes()["selected_packages"].(types.List).IsNull())
	require.Empty(t, object.Attributes()["selected_packages"].(types.List).Elements())
	require.Empty(t, object.Attributes()["library_variable_set_snapshot_ids"].(types.List).Elements())
}

func TestFilterRunbookSnapshots(t *testing.T) {
	found := []*runbookSnapshot{
		{ID: "RunbookSnapshots-1", Name: "Maintenance"},
		{ID: "RunbookSnapshots-2", Name: "maintenance notes"},
		{ID: "RunbookSnapshots-3", Name: "Database cleanup"},
	}

	// The name filter is exact, so only the first snapshot matches it, while
	// the partial name filter is a case-insensitive substring.
	require.Len(t, filterRunbookSnapshots(found, nil, "Maintenance", ""), 1)
	require.Equal(t, "RunbookSnapshots-1", filterRunbookSnapshots(found, nil, "Maintenance", "")[0].ID)
	require.Len(t, filterRunbookSnapshots(found, nil, "", "maintenance"), 2)
	require.Len(t, filterRunbookSnapshots(found, []string{"RunbookSnapshots-3"}, "", ""), 1)
	require.Len(t, filterRunbookSnapshots(found, []string{"RunbookSnapshots-1", "RunbookSnapshots-3"}, "", "cleanup"), 1)
	require.Equal(t, "RunbookSnapshots-3", filterRunbookSnapshots(found, []string{"RunbookSnapshots-1", "RunbookSnapshots-3"}, "", "cleanup")[0].ID)
	require.Len(t, filterRunbookSnapshots(found, nil, "", ""), 3)
}

func TestPageRunbookSnapshots(t *testing.T) {
	found := []*runbookSnapshot{
		{ID: "RunbookSnapshots-1"},
		{ID: "RunbookSnapshots-2"},
		{ID: "RunbookSnapshots-3"},
	}

	require.Len(t, pageRunbookSnapshots(found, 0, 0), 3)
	require.Len(t, pageRunbookSnapshots(found, 1, 0), 2)
	require.Equal(t, "RunbookSnapshots-2", pageRunbookSnapshots(found, 1, 0)[0].ID)
	require.Len(t, pageRunbookSnapshots(found, 0, 2), 2)
	require.Empty(t, pageRunbookSnapshots(found, 5, 0))
}

func testAccRunbookSnapshotExists(name string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[name]
		if !ok {
			return fmt.Errorf("not found: %s", name)
		}

		if rs.Primary.ID == "" {
			return fmt.Errorf("no ID is set")
		}

		if _, err := getRunbookSnapshot(octoClient, rs.Primary.Attributes["space_id"], rs.Primary.ID); err != nil {
			return fmt.Errorf("error retrieving runbook snapshot: %s", err)
		}

		return nil
	}
}

// testAccRunbookSnapshotCheckDestroy checks that Octopus no longer holds the
// snapshot Terraform released.
func testAccRunbookSnapshotCheckDestroy(s *terraform.State) error {
	for _, rs := range s.RootModule().Resources {
		if rs.Type != "octopusdeploy_runbook_snapshot" {
			continue
		}

		if _, err := getRunbookSnapshot(octoClient, rs.Primary.Attributes["space_id"], rs.Primary.ID); err == nil {
			return fmt.Errorf("the runbook snapshot %s still exists", rs.Primary.ID)
		}
	}

	return nil
}

// testAccRunbookSnapshotAbsentFromRunbook checks that the snapshot of the
// runbook that is no longer named has gone, which is what shows the replacement
// released it rather than leaving it behind.
func testAccRunbookSnapshotAbsentFromRunbook(localName string, space *TestSpace, runbookLocalName string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		runbook, ok := s.RootModule().Resources["octopusdeploy_runbook."+localName+"_"+runbookLocalName]
		if !ok {
			return fmt.Errorf("not found: octopusdeploy_runbook.%s_%s", localName, runbookLocalName)
		}

		snapshots, err := listRunbookSnapshots(octoClient, space.ID, "", runbook.Primary.ID)
		if err != nil {
			return fmt.Errorf("error retrieving runbook snapshots: %s", err)
		}

		if len(snapshots) > 0 {
			return fmt.Errorf("the runbook %s still has the snapshot %s", runbook.Primary.ID, snapshots[0].ID)
		}

		return nil
	}
}

func testAccRunbookSnapshotCaptureID(name string, destination *string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[name]
		if !ok {
			return fmt.Errorf("not found: %s", name)
		}

		*destination = rs.Primary.ID
		if *destination == "" {
			return fmt.Errorf("no runbook snapshot identifier stored")
		}

		return nil
	}
}

func testAccRunbookSnapshotIDUnchanged(name string, expected *string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[name]
		if !ok {
			return fmt.Errorf("not found: %s", name)
		}

		if rs.Primary.ID != *expected {
			return fmt.Errorf("the runbook snapshot was replaced: %s became %s", *expected, rs.Primary.ID)
		}

		return nil
	}
}

func testAccRunbookSnapshotIDReplaced(name string, expected *string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[name]
		if !ok {
			return fmt.Errorf("not found: %s", name)
		}

		if rs.Primary.ID == *expected {
			return fmt.Errorf("the runbook snapshot %s carried its identity to another runbook, which Octopus does not do", *expected)
		}

		return nil
	}
}

// testAccRunbookSnapshotProjectConfig declares the project and the runbook the
// snapshot is taken from, which every snapshot configuration needs.
func testAccRunbookSnapshotProjectConfig(localName string, space *TestSpace) string {
	return providerSpaceConfig(space.ID) + fmt.Sprintf(`
resource "octopusdeploy_project" "%[1]s" {
  name             = "%[1]s"
  lifecycle_id     = "%[2]s"
  project_group_id = "%[3]s"
  space_id         = "%[4]s"
}

resource "octopusdeploy_runbook" "%[1]s" {
  project_id = octopusdeploy_project.%[1]s.id
  name       = "%[1]s"
  space_id   = "%[4]s"
}
`, localName, space.LifecycleID, space.ProjectGroupID, space.ID)
}

func testAccRunbookSnapshotConfig(localName string, space *TestSpace, name string, notes string) string {
	return testAccRunbookSnapshotProjectConfig(localName, space) + fmt.Sprintf(`
resource "octopusdeploy_runbook_snapshot" "%[1]s" {
  project_id = octopusdeploy_project.%[1]s.id
  runbook_id = octopusdeploy_runbook.%[1]s.id
  space_id   = "%[3]s"
  name       = "%[2]s"
  notes      = "%[4]s"
}
`, localName, name, space.ID, notes)
}

func testAccRunbookSnapshotWithoutNotesConfig(localName string, space *TestSpace, name string) string {
	return testAccRunbookSnapshotProjectConfig(localName, space) + fmt.Sprintf(`
resource "octopusdeploy_runbook_snapshot" "%[1]s" {
  project_id = octopusdeploy_project.%[1]s.id
  runbook_id = octopusdeploy_runbook.%[1]s.id
  space_id   = "%[3]s"
  name       = "%[2]s"
}
`, localName, name, space.ID)
}

// The second snapshot names the runbook of the first one, so Octopus refuses the
// duplicate name. depends_on keeps the two creations ordered, which makes the
// failure the server raises rather than a race between them.
func testAccRunbookSnapshotDuplicateNameConfig(localName string, space *TestSpace) string {
	return testAccRunbookSnapshotProjectConfig(localName, space) + fmt.Sprintf(`
resource "octopusdeploy_runbook_snapshot" "%[1]s_first" {
  project_id = octopusdeploy_project.%[1]s.id
  runbook_id = octopusdeploy_runbook.%[1]s.id
  space_id   = "%[2]s"
  name       = "maintenance"
}

resource "octopusdeploy_runbook_snapshot" "%[1]s_second" {
  project_id = octopusdeploy_project.%[1]s.id
  runbook_id = octopusdeploy_runbook.%[1]s.id
  space_id   = "%[2]s"
  name       = "MAINTENANCE"

  depends_on = [octopusdeploy_runbook_snapshot.%[1]s_first]
}
`, localName, space.ID)
}

// testAccRunbookSnapshotBetweenTwoRunbooksConfig declares two runbooks of one
// project and snapshots whichever one is named.
func testAccRunbookSnapshotBetweenTwoRunbooksConfig(localName string, space *TestSpace, which string) string {
	return providerSpaceConfig(space.ID) + fmt.Sprintf(`
resource "octopusdeploy_project" "%[1]s" {
  name             = "%[1]s"
  lifecycle_id     = "%[2]s"
  project_group_id = "%[3]s"
  space_id         = "%[4]s"
}

resource "octopusdeploy_runbook" "%[1]s_first" {
  project_id = octopusdeploy_project.%[1]s.id
  name       = "%[1]s-first"
  space_id   = "%[4]s"
}

resource "octopusdeploy_runbook" "%[1]s_second" {
  project_id = octopusdeploy_project.%[1]s.id
  name       = "%[1]s-second"
  space_id   = "%[4]s"
}

resource "octopusdeploy_runbook_snapshot" "%[1]s" {
  project_id = octopusdeploy_project.%[1]s.id
  runbook_id = octopusdeploy_runbook.%[1]s_%[5]s.id
  space_id   = "%[4]s"
  name       = "Maintenance"
}
`, localName, space.LifecycleID, space.ProjectGroupID, space.ID, which)
}
