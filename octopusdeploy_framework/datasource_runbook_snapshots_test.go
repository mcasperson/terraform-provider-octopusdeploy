package octopusdeploy_framework

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

func TestAccDataSourceRunbookSnapshots(t *testing.T) {
	t.Parallel()
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	emptyProjectLocalName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	snapshotName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	snapshotResourceName := fmt.Sprintf("octopusdeploy_runbook_snapshot.%s", localName)
	byName := fmt.Sprintf("data.octopusdeploy_runbook_snapshots.%s_name", localName)
	byPartialName := fmt.Sprintf("data.octopusdeploy_runbook_snapshots.%s_partial", localName)
	byIDs := fmt.Sprintf("data.octopusdeploy_runbook_snapshots.%s_ids", localName)
	byProject := fmt.Sprintf("data.octopusdeploy_runbook_snapshots.%s_project", localName)
	byRunbook := fmt.Sprintf("data.octopusdeploy_runbook_snapshots.%s_runbook", localName)
	space := NewTestSpace(t)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			// The data source reads the snapshot by its exact name, and the
			// same snapshot is found through the project and the runbook it
			// belongs to.
			{
				Config: testAccRunbookSnapshotConfig(localName, space, snapshotName, "Run before the upgrade") +
					testAccDataSourceRunbookSnapshotsByNameConfig(localName) +
					testAccDataSourceRunbookSnapshotsByIDsConfig(localName) +
					testAccDataSourceRunbookSnapshotsByProjectConfig(localName) +
					testAccDataSourceRunbookSnapshotsByRunbookConfig(localName),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDataSourceRunbookSnapshotsID(byName),
					resource.TestCheckResourceAttrPair(byName, "runbook_snapshots.0.id", snapshotResourceName, "id"),
					resource.TestCheckResourceAttrPair(byName, "runbook_snapshots.0.name", snapshotResourceName, "name"),
					resource.TestCheckResourceAttrPair(byName, "runbook_snapshots.0.space_id", snapshotResourceName, "space_id"),
					resource.TestCheckResourceAttrPair(byName, "runbook_snapshots.0.project_id", "octopusdeploy_project."+localName, "id"),
					resource.TestCheckResourceAttrPair(byName, "runbook_snapshots.0.runbook_id", "octopusdeploy_runbook."+localName, "id"),
					resource.TestCheckResourceAttr(byName, "runbook_snapshots.0.notes", "Run before the upgrade"),
					resource.TestCheckResourceAttrSet(byName, "runbook_snapshots.0.assembled"),
					resource.TestCheckResourceAttrSet(byName, "runbook_snapshots.0.frozen_runbook_process_id"),
					resource.TestCheckResourceAttrSet(byName, "runbook_snapshots.0.frozen_project_variable_set_id"),
					resource.TestCheckResourceAttrSet(byName, "runbook_snapshots.0.project_variable_set_snapshot_id"),
					resource.TestCheckResourceAttr(byName, "runbook_snapshots.0.library_variable_set_snapshot_ids.#", "0"),
					resource.TestCheckResourceAttr(byName, "runbook_snapshots.0.selected_packages.#", "0"),
					resource.TestCheckResourceAttr(byProject, "runbook_snapshots.#", "1"),
					resource.TestCheckResourceAttrPair(byProject, "runbook_snapshots.0.id", snapshotResourceName, "id"),
					resource.TestCheckResourceAttr(byRunbook, "runbook_snapshots.#", "1"),
					resource.TestCheckResourceAttrPair(byRunbook, "runbook_snapshots.0.id", snapshotResourceName, "id"),
					resource.TestCheckResourceAttr(byIDs, "runbook_snapshots.#", "1"),
					resource.TestCheckResourceAttrPair(byIDs, "runbook_snapshots.0.id", snapshotResourceName, "id"),
				),
			},
			// An exact name that is only part of the snapshot's name returns
			// nothing, while the same string as a partial name, in another
			// case, returns the snapshot. The space wide endpoint ignores the
			// name it is given, so both matches are the provider's own.
			{
				Config: testAccRunbookSnapshotConfig(localName, space, snapshotName, "Run before the upgrade") +
					testAccDataSourceRunbookSnapshotsByNameConfig(localName, snapshotName+"-no-such-snapshot") +
					testAccDataSourceRunbookSnapshotsByPartialNameConfig(localName, partialNameIgnoringCase(snapshotName)),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(byName, "runbook_snapshots.#", "0"),
					resource.TestCheckResourceAttr(byPartialName, "runbook_snapshots.#", "1"),
					resource.TestCheckResourceAttrPair(byPartialName, "runbook_snapshots.0.id", snapshotResourceName, "id"),
				),
			},
			// A project that has no snapshots answers with none, which is what
			// shows the project filter is applied rather than ignored.
			{
				Config: testAccRunbookSnapshotConfig(localName, space, snapshotName, "Run before the upgrade") +
					testAccDataSourceRunbookSnapshotsByProjectIDConfig(localName, "octopusdeploy_project."+emptyProjectLocalName+".id") +
					testAccRunbookSnapshotEmptyProjectConfig(emptyProjectLocalName, space),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(byProject, "runbook_snapshots.#", "0"),
				),
			},
		},
	})
}

func testAccCheckDataSourceRunbookSnapshotsID(name string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[name]
		if !ok {
			return fmt.Errorf("cannot find runbook snapshots data source: %s", name)
		}

		if rs.Primary.ID == "" {
			return fmt.Errorf("runbook snapshots data source ID not set")
		}

		return nil
	}
}

// partialNameIgnoringCase flips the case of the first letter of a name, which is
// how a partial name filter is shown to ignore case.
func partialNameIgnoringCase(name string) string {
	if name[0] >= 'a' && name[0] <= 'z' {
		return string(name[0]-'a'+'A') + name[1:]
	}

	return string(name[0]-'A'+'a') + name[1:]
}

func testAccDataSourceRunbookSnapshotsByNameConfig(localName string, name ...string) string {
	exactName := fmt.Sprintf("octopusdeploy_runbook_snapshot.%[1]s.name", localName)
	if len(name) > 0 {
		exactName = fmt.Sprintf("%q", name[0])
	}

	return fmt.Sprintf(`
data "octopusdeploy_runbook_snapshots" "%[1]s_name" {
  name       = %[2]s
  depends_on = [octopusdeploy_runbook_snapshot.%[1]s]
}
`, localName, exactName)
}

func testAccDataSourceRunbookSnapshotsByPartialNameConfig(localName, partialName string) string {
	return fmt.Sprintf(`
data "octopusdeploy_runbook_snapshots" "%[1]s_partial" {
  partial_name = "%[2]s"
  depends_on   = [octopusdeploy_runbook_snapshot.%[1]s]
}
`, localName, partialName)
}

func testAccDataSourceRunbookSnapshotsByIDsConfig(localName string) string {
	return fmt.Sprintf(`
data "octopusdeploy_runbook_snapshots" "%[1]s_ids" {
  ids        = [octopusdeploy_runbook_snapshot.%[1]s.id]
  depends_on = [octopusdeploy_runbook_snapshot.%[1]s]
}
`, localName)
}

func testAccDataSourceRunbookSnapshotsByProjectConfig(localName string) string {
	return testAccDataSourceRunbookSnapshotsByProjectIDConfig(localName, fmt.Sprintf("octopusdeploy_project.%[1]s.id", localName))
}

// testAccDataSourceRunbookSnapshotsByProjectIDConfig reads the snapshots of one
// project. The ID is passed through unquoted so that it can be either a
// reference to a project in the configuration or a literal.
func testAccDataSourceRunbookSnapshotsByProjectIDConfig(localName string, projectId string) string {
	return fmt.Sprintf(`
data "octopusdeploy_runbook_snapshots" "%[1]s_project" {
  project_id = %[2]s
  depends_on = [octopusdeploy_runbook_snapshot.%[1]s]
}
`, localName, projectId)
}

func testAccDataSourceRunbookSnapshotsByRunbookConfig(localName string) string {
	return fmt.Sprintf(`
data "octopusdeploy_runbook_snapshots" "%[1]s_runbook" {
  runbook_id = octopusdeploy_runbook.%[1]s.id
  depends_on = [octopusdeploy_runbook_snapshot.%[1]s]
}
`, localName)
}

// testAccRunbookSnapshotEmptyProjectConfig declares a project that has no
// runbook, and so can have no snapshot.
func testAccRunbookSnapshotEmptyProjectConfig(localName string, space *TestSpace) string {
	return fmt.Sprintf(`
resource "octopusdeploy_project" "%[1]s" {
  name             = "%[1]s"
  lifecycle_id     = "%[2]s"
  project_group_id = "%[3]s"
  space_id         = "%[4]s"
}
`, localName, space.LifecycleID, space.ProjectGroupID, space.ID)
}
