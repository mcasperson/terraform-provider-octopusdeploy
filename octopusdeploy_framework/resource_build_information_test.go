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

// A record is addressed by the identifier Octopus gave it, and everything the
// configuration declares round-trips, including the commits, which Octopus
// answers with in the order they were declared and with a link it built itself.
func TestAccBuildInformationDescribesAPackage(t *testing.T) {
	t.Parallel()
	resourceID := testAccBuildInformationResourceID()
	prefix := "octopusdeploy_build_information." + resourceID

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccBuildInformationFullConfig(resourceID, "1.0.0"),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckBuildInformationExists(prefix),
					resource.TestCheckResourceAttr(prefix, "package_id", resourceID),
					resource.TestCheckResourceAttr(prefix, "version", "1.0.0"),
					resource.TestCheckResourceAttr(prefix, "branch", "main"),
					resource.TestCheckResourceAttr(prefix, "build_environment", "TeamCity"),
					resource.TestCheckResourceAttr(prefix, "build_number", "142"),
					resource.TestCheckResourceAttr(prefix, "build_url", "https://ci.example.com/build/142"),
					resource.TestCheckResourceAttr(prefix, "vcs_type", "Git"),
					resource.TestCheckResourceAttr(prefix, "vcs_root", "https://github.com/acme/checkout"),
					resource.TestCheckResourceAttr(prefix, "vcs_commit_number", "6c1f9a4"),
					resource.TestCheckResourceAttrSet(prefix, "space_id"),
					resource.TestCheckResourceAttrSet(prefix, "created"),
					// Octopus builds the link from the VCS root, so it is
					// reported rather than declared.
					resource.TestCheckResourceAttrSet(prefix, "vcs_commit_url"),
					resource.TestCheckResourceAttr(prefix, "commits.#", "2"),
					resource.TestCheckResourceAttr(prefix, "commits.0.id", "b7d2f10"),
					resource.TestCheckResourceAttr(prefix, "commits.0.comment", "Add the promo code field"),
					resource.TestCheckResourceAttrSet(prefix, "commits.0.link_url"),
					resource.TestCheckResourceAttr(prefix, "commits.1.id", "6c1f9a4"),
					// Nothing recognised the work items in the commit
					// messages, so there is nothing to report.
					resource.TestCheckResourceAttr(prefix, "work_items.#", "0"),
				),
			},
			{
				ResourceName:      prefix,
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

// Editing a record goes back through the create endpoint with the overwrite mode
// that replaces it, so the identifier Octopus gave it and the date it was created
// both survive, and the values that were changed are the only ones left behind.
func TestAccBuildInformationEditKeepsTheRecord(t *testing.T) {
	t.Parallel()
	resourceID := testAccBuildInformationResourceID()
	prefix := "octopusdeploy_build_information." + resourceID

	var recordID string
	var created string

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccBuildInformationFullConfig(resourceID, "1.0.0"),
				Check: resource.ComposeTestCheckFunc(
					testAccBuildInformationCaptureID(prefix, &recordID),
					testAccBuildInformationCaptureCreated(prefix, &created),
				),
			},
			{
				Config: testAccBuildInformationEditedConfig(resourceID, "1.0.0"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(prefix, plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					testAccCheckBuildInformationExists(prefix),
					resource.TestCheckResourceAttr(prefix, "branch", "release/1.0"),
					resource.TestCheckResourceAttr(prefix, "build_number", "168"),
					resource.TestCheckResourceAttr(prefix, "commits.#", "3"),
					testAccBuildInformationIDUnchanged(prefix, &recordID),
					testAccBuildInformationCreatedUnchanged(prefix, &created),
					testAccCheckBuildInformationCommitsAbsent(prefix, "Add the promo code field"),
				),
			},
		},
	})
}

// The package ID and the version together are how Octopus identifies a record, so
// either one changing means a different record: the old one goes and a new one
// arrives with a new identifier.
func TestAccBuildInformationIdentityChangeReplacesTheRecord(t *testing.T) {
	t.Parallel()
	resourceID := testAccBuildInformationResourceID()
	prefix := "octopusdeploy_build_information." + resourceID

	var recordID string

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccBuildInformationFullConfig(resourceID, "1.0.0"),
				Check: resource.ComposeTestCheckFunc(
					testAccBuildInformationCaptureID(prefix, &recordID),
				),
			},
			{
				Config: testAccBuildInformationFullConfig(resourceID, "1.1.0"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(prefix, plancheck.ResourceActionReplace),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					testAccCheckBuildInformationExists(prefix),
					resource.TestCheckResourceAttr(prefix, "version", "1.1.0"),
					testAccBuildInformationIDReplaced(prefix, &recordID),
					// The record for the old version is gone rather than
					// left behind, which the create endpoint cannot do on
					// its own.
					testAccCheckBuildInformationAbsent(resourceID, "1.0.0"),
				),
			},
		},
	})
}

// Leaving an attribute out of the configuration asks for it to be absent, which is
// what the replace-the-whole-record update then does.
func TestAccBuildInformationOmittedAttributeIsCleared(t *testing.T) {
	t.Parallel()
	resourceID := testAccBuildInformationResourceID()
	prefix := "octopusdeploy_build_information." + resourceID

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccBuildInformationWithBranchConfig(resourceID),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(prefix, "branch", "main"),
				),
			},
			{
				Config: testAccBuildInformationWithoutBranchConfig(resourceID),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckBuildInformationExists(prefix),
					resource.TestCheckNoResourceAttr(prefix, "branch"),
					resource.TestCheckResourceAttr(prefix, "build_environment", "TeamCity"),
				),
			},
		},
	})
}

// Octopus refuses a package and version that already have a record unless it is
// told to overwrite it, so a second resource claiming the same pair fails with
// the reason rather than quietly taking the record over.
func TestAccBuildInformationRejectsADuplicatePackageAndVersion(t *testing.T) {
	t.Parallel()
	resourceID := testAccBuildInformationResourceID()

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config:      testAccBuildInformationDuplicateConfig(resourceID),
				ExpectError: regexp.MustCompile(`(?s)Metadata\s+for\s+the\s+specified\s+Package\s+ID\s+and\s+version\s+already\s+exists`),
			},
		},
	})
}

// A version Octopus cannot parse is refused while planning, before a replacement
// deletes the old record.
func TestAccBuildInformationRejectsAnUnparseableVersion(t *testing.T) {
	t.Parallel()
	resourceID := testAccBuildInformationResourceID()

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config:      testAccBuildInformationInvalidVersionConfig(resourceID),
				ExpectError: regexp.MustCompile(`(?s)not\s+a\s+version`),
			},
		},
	})
}

func TestResolveBuildInformationSpaceID(t *testing.T) {
	client := newclient.NewClientS(&newclient.HttpSession{}, "Spaces-7")

	require.Equal(t, "Spaces-7", resolveBuildInformationSpaceID(client, types.StringNull()))
	require.Equal(t, "Spaces-7", resolveBuildInformationSpaceID(client, types.StringValue("")))
	require.Equal(t, "Spaces-9", resolveBuildInformationSpaceID(client, types.StringValue("Spaces-9")))
}

func TestBuildInformationPaths(t *testing.T) {
	require.Equal(t, "/api/Spaces-1/build-information", buildInformationPath("Spaces-1"))
	require.Equal(t, "/api/Spaces-1/build-information/BuildInformation-2", buildInformationRecordPath("Spaces-1", "BuildInformation-2"))
}

func TestBuildInformationString(t *testing.T) {
	require.True(t, buildInformationString("").IsNull())
	require.Equal(t, "TeamCity", buildInformationString("TeamCity").ValueString())
}

func TestBuildInformationRequestFromPlan(t *testing.T) {
	plan := schemas.BuildInformationResourceModel{
		PackageID:        types.StringValue("Acme.Checkout"),
		Version:          types.StringValue("1.0.0"),
		Branch:           types.StringValue("main"),
		BuildEnvironment: types.StringValue("TeamCity"),
		BuildNumber:      types.StringNull(),
		VcsType:          types.StringValue("Git"),
		VcsRoot:          types.StringValue("https://github.com/acme/checkout"),
		VcsCommitNumber:  types.StringValue("6c1f9a4"),
		Commits: types.ListValueMust(
			types.ObjectType{AttrTypes: schemas.BuildInformationCommitObjectType()},
			[]attr.Value{
				types.ObjectValueMust(schemas.BuildInformationCommitObjectType(), map[string]attr.Value{
					"id":      types.StringValue("b7d2f10"),
					"comment": types.StringValue("Add the promo code field"),
					// Octopus works the link out, so a plan never carries one.
					"link_url": types.StringNull(),
				}),
			},
		),
	}

	created := buildInformationRequestFromPlan(plan, "")
	require.Empty(t, created.OverwriteMode)
	require.Equal(t, "Acme.Checkout", created.PackageID)
	require.Equal(t, "1.0.0", created.Version)
	require.Equal(t, "main", created.OctopusBuildInformation.Branch)
	// An attribute the configuration left out is sent empty, which is what
	// clears it on a record that already holds a value.
	require.Empty(t, created.OctopusBuildInformation.BuildNumber)
	require.Len(t, created.OctopusBuildInformation.Commits, 1)
	require.Equal(t, "b7d2f10", created.OctopusBuildInformation.Commits[0].ID)
	require.Equal(t, "Add the promo code field", created.OctopusBuildInformation.Commits[0].Comment)

	updated := buildInformationRequestFromPlan(plan, buildInformationOverwriteExisting)
	require.Equal(t, "OverwriteExisting", updated.OverwriteMode)
}

func TestBuildInformationCommitsFromPlan(t *testing.T) {
	// Leaving commits out, and a plan that has not worked them out yet, both
	// mean no commits at all rather than an empty list being sent.
	require.Nil(t, buildInformationCommitsFromPlan(types.ListNull(types.ObjectType{AttrTypes: schemas.BuildInformationCommitObjectType()})))
	require.Nil(t, buildInformationCommitsFromPlan(types.ListUnknown(types.ObjectType{AttrTypes: schemas.BuildInformationCommitObjectType()})))

	commits := types.ListValueMust(
		types.ObjectType{AttrTypes: schemas.BuildInformationCommitObjectType()},
		[]attr.Value{
			types.ObjectValueMust(schemas.BuildInformationCommitObjectType(), map[string]attr.Value{
				"id":       types.StringValue("b7d2f10"),
				"comment":  types.StringNull(),
				"link_url": types.StringNull(),
			}),
		},
	)

	declared := buildInformationCommitsFromPlan(commits)
	require.Len(t, declared, 1)
	require.Equal(t, "b7d2f10", declared[0].ID)
	require.Empty(t, declared[0].Comment)
}

func TestFlattenBuildInformation(t *testing.T) {
	record := &buildInformation{
		ID:                    "BuildInformation-3",
		PackageID:             "Acme.Checkout",
		Version:               "1.0.0",
		Branch:                "main",
		BuildEnvironment:      "TeamCity",
		BuildNumber:           "",
		BuildURL:              "",
		VcsType:               "Git",
		VcsRoot:               "https://github.com/acme/checkout",
		VcsCommitNumber:       "6c1f9a4",
		VcsCommitURL:          "https://github.com/acme/checkout/commit/6c1f9a4",
		IssueTrackerName:      "Jira",
		IncompleteDataWarning: "",
		Created:               "2026-12-21T01:27:44.355+00:00",
		Commits: []buildInformationCommit{
			{ID: "b7d2f10", LinkURL: "https://github.com/acme/checkout/commit/b7d2f10", Comment: "Add the promo code field"},
		},
		WorkItems: []buildInformationWorkItem{
			{ID: "CLOS-118", LinkURL: "https://example.atlassian.net/browse/CLOS-118", Source: "Jira", Description: "Promo code is accepted twice"},
		},
	}

	configured := types.ListValueMust(
		types.ObjectType{AttrTypes: schemas.BuildInformationCommitObjectType()},
		[]attr.Value{},
	)

	var model schemas.BuildInformationResourceModel
	flattenBuildInformation(record, "Spaces-1", configured, &model)

	require.Equal(t, "BuildInformation-3", model.ID.ValueString())
	require.Equal(t, "Spaces-1", model.SpaceID.ValueString())
	require.Equal(t, "Acme.Checkout", model.PackageID.ValueString())
	require.Equal(t, "TeamCity", model.BuildEnvironment.ValueString())
	// Octopus answers with an empty string for the build server properties it
	// does not hold, which is stored as absent.
	require.True(t, model.BuildNumber.IsNull())
	require.True(t, model.BuildURL.IsNull())
	require.Equal(t, "2026-12-21T01:27:44.355+00:00", model.Created.ValueString())

	require.Len(t, model.Commits.Elements(), 1)
	commit, ok := model.Commits.Elements()[0].(types.Object)
	require.True(t, ok)
	require.Equal(t, types.StringValue("b7d2f10"), commit.Attributes()["id"])
	require.Equal(t, types.StringValue("Add the promo code field"), commit.Attributes()["comment"])
	require.Equal(t, types.StringValue("https://github.com/acme/checkout/commit/b7d2f10"), commit.Attributes()["link_url"])

	require.Len(t, model.WorkItems.Elements(), 1)
	workItem, ok := model.WorkItems.Elements()[0].(types.Object)
	require.True(t, ok)
	require.Equal(t, types.StringValue("CLOS-118"), workItem.Attributes()["id"])
	require.Equal(t, types.StringValue("Jira"), workItem.Attributes()["source"])
	require.Equal(t, types.StringValue("Jira"), model.IssueTrackerName)
}

// A record carries commits only when the configuration named any, because
// Octopus answers with an empty list either way.
func TestFlattenBuildInformationCommitsNullness(t *testing.T) {
	nullCommits := types.ListNull(types.ObjectType{AttrTypes: schemas.BuildInformationCommitObjectType()})

	require.True(t, flattenBuildInformationCommits(nil, nullCommits).IsNull())
	require.False(t, flattenBuildInformationCommits(nil, types.ListValueMust(types.ObjectType{AttrTypes: schemas.BuildInformationCommitObjectType()}, []attr.Value{})).IsNull())
	require.Len(t, flattenBuildInformationCommits([]buildInformationCommit{{ID: "b7d2f10"}}, nullCommits).Elements(), 1)
}

func TestFlattenBuildInformationForDataSource(t *testing.T) {
	value, diags := flattenBuildInformationForDataSource(&buildInformation{
		ID:               "BuildInformation-3",
		PackageID:        "Acme.Checkout",
		Version:          "1.0.0",
		Branch:           "main",
		BuildEnvironment: "TeamCity",
		VcsType:          "Git",
		VcsRoot:          "https://github.com/acme/checkout",
		VcsCommitNumber:  "6c1f9a4",
		VcsCommitURL:     "https://github.com/acme/checkout/commit/6c1f9a4",
		Created:          "2026-12-21T01:27:44.355+00:00",
		Commits:          []buildInformationCommit{{ID: "b7d2f10", Comment: "Add the promo code field"}},
	}, "Spaces-1")
	require.False(t, diags.HasError())

	object, ok := value.(types.Object)
	require.True(t, ok)
	require.Equal(t, types.StringValue("BuildInformation-3"), object.Attributes()["id"])
	require.Equal(t, types.StringValue("Spaces-1"), object.Attributes()["space_id"])
	require.Equal(t, types.StringValue("Acme.Checkout"), object.Attributes()["package_id"])
	require.Equal(t, types.StringValue("1.0.0"), object.Attributes()["version"])
	require.True(t, object.Attributes()["build_url"].(types.String).IsNull())
	require.Len(t, object.Attributes()["commits"].(types.List).Elements(), 1)

	// A record with no commits answers with an empty list here, because the
	// data source has no configuration to compare it against.
	valueWithoutCommits, diags := flattenBuildInformationForDataSource(&buildInformation{
		ID:        "BuildInformation-4",
		PackageID: "Acme.Checkout",
		Version:   "1.1.0",
	}, "Spaces-1")
	require.False(t, diags.HasError())

	objectWithoutCommits, ok := valueWithoutCommits.(types.Object)
	require.True(t, ok)
	require.False(t, objectWithoutCommits.Attributes()["commits"].(types.List).IsNull())
	require.Empty(t, objectWithoutCommits.Attributes()["commits"].(types.List).Elements())
	require.True(t, objectWithoutCommits.Attributes()["branch"].(types.String).IsNull())
}

func testAccCheckBuildInformationExists(name string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[name]
		if !ok {
			return fmt.Errorf("not found: %s", name)
		}

		if rs.Primary.ID == "" {
			return fmt.Errorf("no ID is set")
		}

		if _, err := getBuildInformation(octoClient, octoClient.GetSpaceID(), rs.Primary.ID); err != nil {
			return fmt.Errorf("error retrieving build information: %s", err)
		}

		return nil
	}
}

// testAccCheckBuildInformationAbsent checks that the package no longer has a
// record for a version, which is how a replacement is told apart from a create
// that left the old record behind.
func testAccCheckBuildInformationAbsent(packageID string, version string) resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		records, err := listBuildInformations(octoClient, octoClient.GetSpaceID(), packageID, "")
		if err != nil {
			return fmt.Errorf("error retrieving build information: %s", err)
		}

		for _, record := range records {
			if record.Version == version {
				return fmt.Errorf("the build information %s still describes %s %s", record.ID, packageID, version)
			}
		}

		return nil
	}
}

// testAccCheckBuildInformationCommitsAbsent checks that a record no longer
// carries a commit message, which is what shows the whole record was replaced
// rather than the new commits being added to the old ones.
func testAccCheckBuildInformationCommitsAbsent(name string, absent string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[name]
		if !ok {
			return fmt.Errorf("not found: %s", name)
		}

		record, err := getBuildInformation(octoClient, octoClient.GetSpaceID(), rs.Primary.ID)
		if err != nil {
			return fmt.Errorf("error retrieving build information: %s", err)
		}

		for _, commit := range record.Commits {
			if commit.Comment == absent {
				return fmt.Errorf("the build information still carries the commit %q", absent)
			}
		}

		return nil
	}
}

func testAccBuildInformationCaptureID(name string, destination *string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[name]
		if !ok {
			return fmt.Errorf("not found: %s", name)
		}

		*destination = rs.Primary.ID
		if *destination == "" {
			return fmt.Errorf("no build information identifier stored")
		}

		return nil
	}
}

func testAccBuildInformationCaptureCreated(name string, destination *string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[name]
		if !ok {
			return fmt.Errorf("not found: %s", name)
		}

		*destination = rs.Primary.Attributes["created"]
		if *destination == "" {
			return fmt.Errorf("no creation date stored")
		}

		return nil
	}
}

func testAccBuildInformationIDUnchanged(name string, expected *string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[name]
		if !ok {
			return fmt.Errorf("not found: %s", name)
		}

		if rs.Primary.ID != *expected {
			return fmt.Errorf("the build information was replaced: %s became %s", *expected, rs.Primary.ID)
		}

		return nil
	}
}

func testAccBuildInformationIDReplaced(name string, expected *string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[name]
		if !ok {
			return fmt.Errorf("not found: %s", name)
		}

		if rs.Primary.ID == *expected {
			return fmt.Errorf("the build information %s carried its identity to another version, which Octopus does not do", *expected)
		}

		return nil
	}
}

func testAccBuildInformationCreatedUnchanged(name string, expected *string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[name]
		if !ok {
			return fmt.Errorf("not found: %s", name)
		}

		if rs.Primary.Attributes["created"] != *expected {
			return fmt.Errorf("the creation date moved from %s to %s, so Octopus recreated the record", *expected, rs.Primary.Attributes["created"])
		}

		return nil
	}
}

// testAccBuildInformationResourceID returns a random identifier that is usable
// both as a Terraform resource name and as a package ID.
func testAccBuildInformationResourceID() string {
	return strings.ToLower(acctest.RandStringFromCharSet(20, acctest.CharSetAlpha))
}

// testAccBuildInformationFullConfig describes one version of a package with
// everything Octopus records about a build, including the commits it lists as
// being in the package.
func testAccBuildInformationFullConfig(resourceID string, version string) string {
	return fmt.Sprintf(`
resource "octopusdeploy_build_information" "%[1]s" {
  package_id        = "%[1]s"
  version           = "%[2]s"
  branch            = "main"
  build_environment = "TeamCity"
  build_number      = "142"
  build_url         = "https://ci.example.com/build/142"
  vcs_type          = "Git"
  vcs_root          = "https://github.com/acme/checkout"
  vcs_commit_number = "6c1f9a4"

  commits = [
    {
      id      = "b7d2f10"
      comment = "Add the promo code field"
    },
    {
      id      = "6c1f9a4"
      comment = "Fix promo code validation, CLOS-118"
    },
  ]
}
`, resourceID, version)
}

// testAccBuildInformationEditedConfig changes the branch, the build number and
// the commits of the same package and version, which is an update to the record
// rather than a new one.
func testAccBuildInformationEditedConfig(resourceID string, version string) string {
	return fmt.Sprintf(`
resource "octopusdeploy_build_information" "%[1]s" {
  package_id        = "%[1]s"
  version           = "%[2]s"
  branch            = "release/1.0"
  build_environment = "TeamCity"
  build_number      = "168"
  build_url         = "https://ci.example.com/build/168"
  vcs_type          = "Git"
  vcs_root          = "https://github.com/acme/checkout"
  vcs_commit_number = "9d3b7c2"

  commits = [
    {
      id      = "6c1f9a4"
      comment = "Fix promo code validation, CLOS-118"
    },
    {
      id      = "9d3b7c2"
      comment = "Reject an expired promo code"
    },
    {
      id      = "f4e8a1d"
      comment = "Show the discount on the receipt"
    },
  ]
}
`, resourceID, version)
}

func testAccBuildInformationWithBranchConfig(resourceID string) string {
	return fmt.Sprintf(`
resource "octopusdeploy_build_information" "%[1]s" {
  package_id        = "%[1]s"
  version           = "1.0.0"
  branch            = "main"
  build_environment = "TeamCity"
}
`, resourceID)
}

func testAccBuildInformationWithoutBranchConfig(resourceID string) string {
	return fmt.Sprintf(`
resource "octopusdeploy_build_information" "%[1]s" {
  package_id        = "%[1]s"
  version           = "1.0.0"
  build_environment = "TeamCity"
}
`, resourceID)
}

// The second resource names the package and version the first one registered, so
// Octopus refuses it. depends_on keeps the two creations ordered, which makes the
// failure the server raises rather than a race between them.
func testAccBuildInformationDuplicateConfig(resourceID string) string {
	return fmt.Sprintf(`
resource "octopusdeploy_build_information" "%[1]s_first" {
  package_id                = "%[1]s"
  version                   = "1.0.0"
  branch                    = "main"
  build_environment         = "TeamCity"
}

resource "octopusdeploy_build_information" "%[1]s_second" {
  package_id        = "%[1]s"
  version           = "1.0.0"
  build_environment = "TeamCity"

  depends_on = [octopusdeploy_build_information.%[1]s_first]
}
`, resourceID)
}

func testAccBuildInformationInvalidVersionConfig(resourceID string) string {
	return fmt.Sprintf(`
resource "octopusdeploy_build_information" "%[1]s" {
  package_id = "%[1]s"
  version    = "not a version"
  branch     = "main"
}
`, resourceID)
}

// testAccBuildInformationVersionsConfig gives one package two records, one per
// version, and gives a second package a record of its own, which is what the
// data source filters are checked against.
func testAccBuildInformationVersionsConfig(resourceID string) string {
	return fmt.Sprintf(`
resource "octopusdeploy_build_information" "%[1]s_first" {
  package_id        = "%[1]s"
  version           = "1.0.0"
  branch            = "main"
  build_environment = "TeamCity"
  vcs_type          = "Git"
  vcs_root          = "https://github.com/acme/checkout"
  vcs_commit_number = "6c1f9a4"

  commits = [
    {
      id      = "b7d2f10"
      comment = "Add the promo code field"
    },
  ]
}

resource "octopusdeploy_build_information" "%[1]s_second" {
  package_id        = "%[1]s"
  version           = "1.1.0"
  branch            = "main"
  build_environment = "TeamCity"
}

resource "octopusdeploy_build_information" "%[1]s_other" {
  package_id        = "%[1]sother"
  version           = "1.0.0"
  build_environment = "Jenkins"
}
`, resourceID)
}
