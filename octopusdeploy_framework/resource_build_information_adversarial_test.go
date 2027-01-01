package octopusdeploy_framework

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/require"
)

const buildInformationAddress = "octopusdeploy_build_information.test"

// buildInformationHCL describes a record. The attributes are HCL.
func buildInformationHCL(packageID string, version string, attributes ...string) string {
	return fmt.Sprintf(`
resource "octopusdeploy_build_information" "test" {
  package_id = %q
  version    = %q
  %s
}
`, packageID, version, strings.Join(attributes, "\n  "))
}

func buildInformationTest(t *testing.T, packageID string, steps ...resource.TestStep) {
	t.Helper()
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy: func(*terraform.State) error {
			records, err := listBuildInformations(octoClient, octoClient.GetSpaceID(), packageID, "")
			if err == nil && len(records) > 0 {
				err = fmt.Errorf("%d records of %s are left", len(records), packageID)
			}
			return err
		},
		Steps: steps,
	})
}

func buildInformationAction(action plancheck.ResourceActionType, checks ...plancheck.PlanCheck) resource.ConfigPlanChecks {
	return resource.ConfigPlanChecks{PreApply: append([]plancheck.PlanCheck{plancheck.ExpectResourceAction(buildInformationAddress, action)}, checks...)}
}

// checkBuildInformation checks the only record that Octopus holds for a package.
func checkBuildInformation(packageID string, check func(*buildInformation) error) resource.TestCheckFunc {
	return func(*terraform.State) error {
		records, err := listBuildInformations(octoClient, octoClient.GetSpaceID(), packageID, "")
		if err != nil {
			return err
		}
		if len(records) != 1 {
			return fmt.Errorf("expected one record of %s, got %d", packageID, len(records))
		}
		return check(records[0])
	}
}

// overwriteBuildInformation does what a build server does.
func overwriteBuildInformation(packageID string, version string, branch string) error {
	_, err := createBuildInformation(octoClient, octoClient.GetSpaceID(), &buildInformationRequest{
		PackageID: packageID, Version: version, OverwriteMode: buildInformationOverwriteExisting,
		OctopusBuildInformation: buildInformationDetails{Branch: branch, Commits: []buildInformationCommit{}},
	})
	return err
}

// Octopus removes every .git from a root that ends with it, which sent the links to wwwhub.com.
func TestAccBuildInformationKeepsTheHostOfARepository(t *testing.T) {
	t.Parallel()
	name := testAccBuildInformationResourceID()
	config := buildInformationHCL(name, "1.0.0", `vcs_type = "Git"`, `vcs_commit_number = "abc"`, `vcs_root = "https://www.github.com/acme/checkout.git"`)
	buildInformationTest(t, name,
		resource.TestStep{
			Config: config,
			Check: resource.ComposeTestCheckFunc(
				resource.TestCheckResourceAttr(buildInformationAddress, "vcs_root", "https://www.github.com/acme/checkout.git"),
				resource.TestCheckResourceAttr(buildInformationAddress, "vcs_commit_url", "https://www.github.com/acme/checkout/commit/abc"),
			),
		},
		resource.TestStep{Config: config, ConfigPlanChecks: buildInformationAction(plancheck.ResourceActionNoop)},
	)
}

// An overwrite of a record that is gone creates another one.
func TestAccBuildInformationDeletedBeforeAnUpdateIsNotCreatedAgain(t *testing.T) {
	t.Parallel()
	name := testAccBuildInformationResourceID()
	var id string
	buildInformationTest(t, name,
		resource.TestStep{Config: buildInformationHCL(name, "1.0.0", `branch = "a"`), Check: testAccBuildInformationCaptureID(buildInformationAddress, &id)},
		resource.TestStep{
			Config: buildInformationHCL(name, "1.0.0", `branch = "b"`),
			ConfigPlanChecks: buildInformationAction(plancheck.ResourceActionUpdate, betweenPlanAndApply(func() error {
				return deleteBuildInformation(octoClient, octoClient.GetSpaceID(), id)
			})),
			ExpectError: regexp.MustCompile(`was\s+deleted\s+from\s+Octopus\s+after\s+the\s+plan`),
		},
		resource.TestStep{
			Config:           buildInformationHCL(name, "1.0.0", `branch = "b"`),
			ConfigPlanChecks: buildInformationAction(plancheck.ResourceActionCreate),
		},
	)
}

// A build server can overwrite the record with the same package in another case.
func TestAccBuildInformationIgnoresTheCaseOfItsIdentity(t *testing.T) {
	t.Parallel()
	name := testAccBuildInformationResourceID()
	upper := strings.ToUpper(name)
	var id string
	buildInformationTest(t, name,
		resource.TestStep{Config: buildInformationHCL(name, "1.0.0-beta", `branch = "a"`), Check: testAccBuildInformationCaptureID(buildInformationAddress, &id)},
		resource.TestStep{
			PreConfig: func() {
				require.NoError(t, overwriteBuildInformation(upper, "1.0.0-BETA", "a"))
			},
			Config:           buildInformationHCL(name, "1.0.0-beta", `branch = "a"`),
			ConfigPlanChecks: buildInformationAction(plancheck.ResourceActionNoop),
		},
		resource.TestStep{
			Config:           buildInformationHCL(upper, "1.0.0-Beta", `branch = "a"`),
			ConfigPlanChecks: buildInformationAction(plancheck.ResourceActionUpdate),
			Check: resource.ComposeTestCheckFunc(
				testAccBuildInformationIDUnchanged(buildInformationAddress, &id),
				checkBuildInformation(name, func(record *buildInformation) error {
					if record.PackageID != upper || record.Version != "1.0.0-Beta" {
						return fmt.Errorf("Octopus holds %s %s", record.PackageID, record.Version)
					}
					return nil
				}),
			),
		},
	)
}

// The old record is deleted before Octopus refuses the new version.
func TestAccBuildInformationRefusedVersionKeepsTheRecord(t *testing.T) {
	t.Parallel()
	name := testAccBuildInformationResourceID()
	buildInformationTest(t, name,
		resource.TestStep{Config: buildInformationHCL(name, "1.0.0")},
		resource.TestStep{Config: buildInformationHCL(name, "latest"), ExpectError: regexp.MustCompile(`not\s+a\s+version`)},
		resource.TestStep{Config: buildInformationHCL(name, "1.0.0"), ConfigPlanChecks: buildInformationAction(plancheck.ResourceActionNoop)},
	)
}

func TestAccBuildInformationRefusesUnsafeValues(t *testing.T) {
	t.Parallel()
	name := testAccBuildInformationResourceID()
	steps := []resource.TestStep{}
	for config, message := range map[string]string{
		buildInformationHCL(name, "1.0.0\n"):                                                                  `White\s+space\s+is\s+not\s+allowed`,
		buildInformationHCL(name+"\n", "1.0.0"):                                                               `must\s+consist\s+of\s+letters`,
		buildInformationHCL(name, "1.0.0", `build_url = "javascript:alert(1)"`):                               `runs\s+a\s+script`,
		buildInformationHCL(name, "1.0.0", `vcs_root = "https://user:secret@example.com/a"`):                  `contains\s+a\s+password`,
		buildInformationHCL(name, "1.0.0", `vcs_type = "Git"`, `vcs_root = "git@example.com:/scm/a/b"`):       `Bitbucket\s+Server`,
		buildInformationHCL(name, "1.0.0", `space_id = ""`):                                                   `ID\s+of\s+a\s+space`,
		buildInformationHCL(name, "1.0.0", `space_id = "Default"`):                                            `ID\s+of\s+a\s+space`,
		buildInformationHCL("________________________________________________________________________ ", "1"): `must\s+consist\s+of\s+letters`,
	} {
		steps = append(steps, resource.TestStep{Config: config, PlanOnly: true, ExpectError: regexp.MustCompile(message)})
	}
	// The last configuration is used to destroy.
	buildInformationTest(t, name, append(steps, resource.TestStep{Config: buildInformationHCL(name, "1.0.0")})...)
}

func TestAccBuildInformationNamesTheRecordThatIsInTheWay(t *testing.T) {
	t.Parallel()
	name := testAccBuildInformationResourceID()
	var id string
	buildInformationTest(t, name,
		resource.TestStep{
			PreConfig: func() {
				require.NoError(t, overwriteBuildInformation(name, "1.0.0", "ci"))
				record, err := findBuildInformation(octoClient, octoClient.GetSpaceID(), strings.ToUpper(name), "1.0.0")
				require.NoError(t, err)
				require.NotNil(t, record)
				id = record.ID
			},
			Config:      buildInformationHCL(name, "1.0.0", `branch = "a"`),
			ExpectError: regexp.MustCompile(`already\s+holds\s+the\s+record\s+BuildInformation-\d+`),
		},
		resource.TestStep{
			Config:             buildInformationHCL(name, "1.0.0", `branch = "a"`),
			ResourceName:       buildInformationAddress,
			ImportState:        true,
			ImportStatePersist: true,
			ImportStateIdFunc:  func(*terraform.State) (string, error) { return id, nil },
		},
		resource.TestStep{
			Config:           buildInformationHCL(name, "1.0.0", `branch = "a"`),
			ConfigPlanChecks: buildInformationAction(plancheck.ResourceActionUpdate),
			Check:            testAccBuildInformationIDUnchanged(buildInformationAddress, &id),
		},
	)
}

func TestAccBuildInformationImportFromASpace(t *testing.T) {
	t.Parallel()
	name := testAccBuildInformationResourceID()
	space := NewTestSpace(t)
	config := buildInformationHCL(name, "1.0.0", fmt.Sprintf("space_id = %q", space.ID))
	importID := func(format string) resource.ImportStateIdFunc {
		return func(s *terraform.State) (string, error) {
			return fmt.Sprintf(format, s.RootModule().Resources[buildInformationAddress].Primary.ID), nil
		}
	}
	buildInformationTest(t, name,
		resource.TestStep{Config: config},
		resource.TestStep{ResourceName: buildInformationAddress, ImportState: true, ImportStateVerify: true, ImportStateIdFunc: importID(space.ID + ":%s")},
		resource.TestStep{ResourceName: buildInformationAddress, ImportState: true, ImportStateIdFunc: importID("%s/../../lifecycles"), ExpectError: regexp.MustCompile(`Incorrect Import Identifier`)},
		resource.TestStep{ResourceName: buildInformationAddress, ImportState: true, ImportStateId: "?take=1", ExpectError: regexp.MustCompile(`Incorrect Import Identifier`)},
	)
}
