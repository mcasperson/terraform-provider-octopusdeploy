package octopusdeploy_framework

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/machines"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

func TestAccOctopusDeployOfflinePackageDropDeploymentTargetBasic(t *testing.T) {
	t.Parallel()
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	prefix := "octopusdeploy_offline_package_drop_deployment_target." + localName

	name := acctest.RandStringFromCharSet(16, acctest.CharSetAlpha)
	environmentLocalName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	environmentName := acctest.RandStringFromCharSet(16, acctest.CharSetAlpha)
	applicationsDirectory := "/tmp/applications"
	workingDirectory := "/tmp/working"
	dropFolderPath := "/tmp/packages"

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testAccOfflinePackageDropDeploymentTargetCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Check: resource.ComposeTestCheckFunc(
					testAccOfflinePackageDropDeploymentTargetExists(prefix),
					resource.TestCheckResourceAttr(prefix, "name", name),
					resource.TestCheckResourceAttr(prefix, "applications_directory", applicationsDirectory),
					resource.TestCheckResourceAttr(prefix, "working_directory", workingDirectory),
					resource.TestCheckResourceAttr(prefix, "destination.#", "1"),
					resource.TestCheckResourceAttr(prefix, "destination.0.destination_type", "FileSystem"),
					resource.TestCheckResourceAttr(prefix, "destination.0.drop_folder_path", dropFolderPath),
					resource.TestCheckResourceAttr(prefix, "roles.#", "1"),
					resource.TestCheckResourceAttr(prefix, "roles.0", "offline"),
					resource.TestCheckResourceAttr(prefix, "sensitive_variables_encryption_password", "Password01!"),
					resource.TestCheckResourceAttrSet(prefix, "id"),
				),
				Config: testAccOfflinePackageDropDeploymentTargetBasic(localName, environmentLocalName, name, environmentName, applicationsDirectory, workingDirectory, dropFolderPath),
			},
		},
	})
}

func TestAccOctopusDeployOfflinePackageDropDeploymentTargetUpdate(t *testing.T) {
	t.Parallel()
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	prefix := "octopusdeploy_offline_package_drop_deployment_target." + localName

	name := acctest.RandStringFromCharSet(16, acctest.CharSetAlpha)
	newName := acctest.RandStringFromCharSet(16, acctest.CharSetAlpha)
	environmentLocalName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	environmentName := acctest.RandStringFromCharSet(16, acctest.CharSetAlpha)
	applicationsDirectory := "/tmp/applications"
	workingDirectory := "/tmp/working"
	dropFolderPath := "/tmp/packages"
	newDropFolderPath := "/tmp/packages-updated"

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testAccOfflinePackageDropDeploymentTargetCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Check: resource.ComposeTestCheckFunc(
					testAccOfflinePackageDropDeploymentTargetExists(prefix),
					resource.TestCheckResourceAttr(prefix, "name", name),
					resource.TestCheckResourceAttr(prefix, "destination.0.drop_folder_path", dropFolderPath),
				),
				Config: testAccOfflinePackageDropDeploymentTargetBasic(localName, environmentLocalName, name, environmentName, applicationsDirectory, workingDirectory, dropFolderPath),
			},
			{
				Check: resource.ComposeTestCheckFunc(
					testAccOfflinePackageDropDeploymentTargetExists(prefix),
					resource.TestCheckResourceAttr(prefix, "name", newName),
					resource.TestCheckResourceAttr(prefix, "destination.0.drop_folder_path", newDropFolderPath),
				),
				Config: testAccOfflinePackageDropDeploymentTargetBasic(localName, environmentLocalName, newName, environmentName, applicationsDirectory, workingDirectory, newDropFolderPath),
			},
		},
	})
}

func TestAccOctopusDeployOfflinePackageDropDeploymentTargetMinimal(t *testing.T) {
	t.Parallel()
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	prefix := "octopusdeploy_offline_package_drop_deployment_target." + localName

	name := acctest.RandStringFromCharSet(16, acctest.CharSetAlpha)
	environmentLocalName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	environmentName := acctest.RandStringFromCharSet(16, acctest.CharSetAlpha)

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testAccOfflinePackageDropDeploymentTargetCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Check: resource.ComposeTestCheckFunc(
					testAccOfflinePackageDropDeploymentTargetExists(prefix),
					resource.TestCheckResourceAttr(prefix, "name", name),
					resource.TestCheckResourceAttrSet(prefix, "id"),
				),
				Config: testAccOfflinePackageDropDeploymentTargetMinimal(localName, environmentLocalName, name, environmentName),
			},
		},
	})
}

func TestAccOctopusDeployOfflinePackageDropDeploymentTargetImport(t *testing.T) {
	t.Parallel()
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	resourceName := "octopusdeploy_offline_package_drop_deployment_target." + localName

	name := acctest.RandStringFromCharSet(16, acctest.CharSetAlpha)
	environmentLocalName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	environmentName := acctest.RandStringFromCharSet(16, acctest.CharSetAlpha)
	applicationsDirectory := "/tmp/applications"
	workingDirectory := "/tmp/working"
	dropFolderPath := "/tmp/packages"

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testAccOfflinePackageDropDeploymentTargetCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccOfflinePackageDropDeploymentTargetBasic(localName, environmentLocalName, name, environmentName, applicationsDirectory, workingDirectory, dropFolderPath),
			},
			{
				ResourceName:            resourceName,
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"has_latest_calamari", "health_status", "status_summary", "sensitive_variables_encryption_password"},
				ImportStateIdFunc:       testAccOfflinePackageDropDeploymentTargetImportStateIdFunc(resourceName),
			},
		},
	})
}

// Import also takes <space-id>:<machine-id> for a target outside the space of the
// provider.
func TestAccOctopusDeployOfflinePackageDropDeploymentTargetImportWithSpace(t *testing.T) {
	t.Parallel()
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	resourceName := "octopusdeploy_offline_package_drop_deployment_target." + localName

	name := acctest.RandStringFromCharSet(16, acctest.CharSetAlpha)
	environmentLocalName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	environmentName := acctest.RandStringFromCharSet(16, acctest.CharSetAlpha)
	applicationsDirectory := "/tmp/applications"
	workingDirectory := "/tmp/working"
	dropFolderPath := "/tmp/packages"

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testAccOfflinePackageDropDeploymentTargetCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccOfflinePackageDropDeploymentTargetBasic(localName, environmentLocalName, name, environmentName, applicationsDirectory, workingDirectory, dropFolderPath),
			},
			{
				ResourceName:            resourceName,
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"has_latest_calamari", "health_status", "status_summary", "sensitive_variables_encryption_password"},
				ImportStateIdFunc: func(s *terraform.State) (string, error) {
					rs, ok := s.RootModule().Resources[resourceName]
					if !ok {
						return "", fmt.Errorf("Not found: %s", resourceName)
					}
					return rs.Primary.Attributes["space_id"] + ":" + rs.Primary.ID, nil
				},
			},
		},
	})
}

// Octopus refuses an update that names no encryption password; an update that leaves
// the password out keeps the one Octopus holds.
func TestAccOctopusDeployOfflinePackageDropDeploymentTargetPasswordKeptOnUpdate(t *testing.T) {
	t.Parallel()
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	prefix := "octopusdeploy_offline_package_drop_deployment_target." + localName

	name := acctest.RandStringFromCharSet(16, acctest.CharSetAlpha)
	newName := acctest.RandStringFromCharSet(16, acctest.CharSetAlpha)
	environmentLocalName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	environmentName := acctest.RandStringFromCharSet(16, acctest.CharSetAlpha)
	applicationsDirectory := "/tmp/applications"
	workingDirectory := "/tmp/working"

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testAccOfflinePackageDropDeploymentTargetCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Check: resource.ComposeTestCheckFunc(
					testAccOfflinePackageDropDeploymentTargetExists(prefix),
					testAccOfflinePackageDropDeploymentTargetHasEncryptionPassword(prefix),
				),
				Config: testAccOfflinePackageDropDeploymentTargetConfig(localName, environmentLocalName, name, environmentName, applicationsDirectory, workingDirectory, "Password01!", "/tmp/packages"),
			},
			{
				// The configuration leaves the password out, so the update keeps the one
				// Octopus holds instead of being refused.
				Check: resource.ComposeTestCheckFunc(
					testAccOfflinePackageDropDeploymentTargetExists(prefix),
					testAccOfflinePackageDropDeploymentTargetHasEncryptionPassword(prefix),
					resource.TestCheckResourceAttr(prefix, "name", newName),
				),
				Config: testAccOfflinePackageDropDeploymentTargetConfig(localName, environmentLocalName, newName, environmentName, applicationsDirectory, workingDirectory, "", "/tmp/packages"),
			},
		},
	})
}

// A write replaces the destination with the Artifact default when it names none, so a
// target that leaves the block out keeps the destination Octopus holds.
func TestAccOctopusDeployOfflinePackageDropDeploymentTargetDestinationKeptOnUpdate(t *testing.T) {
	t.Parallel()
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	prefix := "octopusdeploy_offline_package_drop_deployment_target." + localName

	name := acctest.RandStringFromCharSet(16, acctest.CharSetAlpha)
	newName := acctest.RandStringFromCharSet(16, acctest.CharSetAlpha)
	environmentLocalName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	environmentName := acctest.RandStringFromCharSet(16, acctest.CharSetAlpha)
	applicationsDirectory := "/tmp/applications"
	workingDirectory := "/tmp/working"
	dropFolderPath := "/tmp/packages"

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testAccOfflinePackageDropDeploymentTargetCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Check: resource.ComposeTestCheckFunc(
					testAccOfflinePackageDropDeploymentTargetExists(prefix),
					resource.TestCheckResourceAttr(prefix, "destination.0.destination_type", "FileSystem"),
					resource.TestCheckResourceAttr(prefix, "destination.0.drop_folder_path", dropFolderPath),
				),
				Config: testAccOfflinePackageDropDeploymentTargetBasic(localName, environmentLocalName, name, environmentName, applicationsDirectory, workingDirectory, dropFolderPath),
			},
			{
				// The configuration leaves the destination block out, so the update keeps
				// the destination Octopus holds instead of resetting it to Artifact.
				Check: resource.ComposeTestCheckFunc(
					testAccOfflinePackageDropDeploymentTargetExists(prefix),
					resource.TestCheckResourceAttr(prefix, "name", newName),
					resource.TestCheckResourceAttr(prefix, "destination.0.destination_type", "FileSystem"),
					resource.TestCheckResourceAttr(prefix, "destination.0.drop_folder_path", dropFolderPath),
					testAccOfflinePackageDropDeploymentTargetDestination(prefix, "FileSystem", dropFolderPath),
				),
				Config: testAccOfflinePackageDropDeploymentTargetConfig(localName, environmentLocalName, newName, environmentName, applicationsDirectory, workingDirectory, "Password01!", ""),
			},
		},
	})
}

// The member lists are sets: Octopus answers them in an order of its own, so the order
// they are written in makes no difference, and a written order survives a refresh.
func TestAccOctopusDeployOfflinePackageDropDeploymentTargetOrderIsNotSignificant(t *testing.T) {
	t.Parallel()
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	prefix := "octopusdeploy_offline_package_drop_deployment_target." + localName

	name := acctest.RandStringFromCharSet(16, acctest.CharSetAlpha)
	environmentLocalName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	firstEnvironmentName := acctest.RandStringFromCharSet(16, acctest.CharSetAlpha)
	secondEnvironmentName := acctest.RandStringFromCharSet(16, acctest.CharSetAlpha)
	// Roles that sort the other way round than they are written, with a prefix that no
	// other target of the space uses, because Octopus matches roles ignoring case.
	firstRole := "aa-" + acctest.RandStringFromCharSet(8, acctest.CharSetAlpha)
	secondRole := "zz-" + acctest.RandStringFromCharSet(8, acctest.CharSetAlpha)

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testAccOfflinePackageDropDeploymentTargetCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Check: resource.ComposeTestCheckFunc(
					testAccOfflinePackageDropDeploymentTargetExists(prefix),
					// The written order stays in the state, so a refresh does not report
					// another order as a change.
					resource.TestCheckResourceAttrPair(prefix, "environments.0", "octopusdeploy_environment."+environmentLocalName+"_first", "id"),
					resource.TestCheckResourceAttrPair(prefix, "environments.1", "octopusdeploy_environment."+environmentLocalName+"_second", "id"),
					resource.TestCheckResourceAttr(prefix, "roles.0", secondRole),
					resource.TestCheckResourceAttr(prefix, "roles.1", firstRole),
				),
				Config: testAccOfflinePackageDropDeploymentTargetTwoEnvironments(localName, environmentLocalName, name, firstEnvironmentName, secondEnvironmentName, secondRole, firstRole),
			},
			{
				// The same members in the other order make no difference.
				Config: testAccOfflinePackageDropDeploymentTargetTwoEnvironments(localName, environmentLocalName, name, firstEnvironmentName, secondEnvironmentName, firstRole, secondRole),
			},
		},
	})
}

// Octopus trims the directories as it stores them, so a padded value must not show a
// difference on every plan.
func TestAccOctopusDeployOfflinePackageDropDeploymentTargetPaddedDirectoriesConverge(t *testing.T) {
	t.Parallel()
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	prefix := "octopusdeploy_offline_package_drop_deployment_target." + localName

	name := acctest.RandStringFromCharSet(16, acctest.CharSetAlpha)
	environmentLocalName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	environmentName := acctest.RandStringFromCharSet(16, acctest.CharSetAlpha)

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testAccOfflinePackageDropDeploymentTargetCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Check: resource.ComposeTestCheckFunc(
					testAccOfflinePackageDropDeploymentTargetExists(prefix),
					// The state holds the trimmed value Octopus stores.
					resource.TestCheckResourceAttr(prefix, "applications_directory", "/tmp/applications"),
					resource.TestCheckResourceAttr(prefix, "working_directory", "/tmp/working"),
					resource.TestCheckResourceAttr(prefix, "destination.0.drop_folder_path", "/tmp/packages"),
				),
				Config: testAccOfflinePackageDropDeploymentTargetConfig(localName, environmentLocalName, name, environmentName, "/tmp/applications   ", "  /tmp/working", "Password01!", "  /tmp/packages"),
			},
		},
	})
}

// The refusals that Octopus makes the plan carry, so a configuration that can never
// converge, or that only fails during the apply, is refused before anything is written.
func TestAccOctopusDeployOfflinePackageDropDeploymentTargetRefusals(t *testing.T) {
	t.Parallel()
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	environmentLocalName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	environmentName := acctest.RandStringFromCharSet(16, acctest.CharSetAlpha)
	name := acctest.RandStringFromCharSet(16, acctest.CharSetAlpha)

	basic := testAccOfflinePackageDropDeploymentTargetBasic(localName, environmentLocalName, name, environmentName, "/tmp/applications", "/tmp/working", "Password01!")

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config:      strings.Replace(basic, `sensitive_variables_encryption_password = "Password01!"`, `sensitive_variables_encryption_password = ""`, 1),
				ExpectError: regexp.MustCompile("will not create an offline package drop target without an encryption password"),
			},
			{
				Config:      strings.Replace(basic, `"FileSystem"`, `"filesystem"`, 1),
				ExpectError: regexp.MustCompile(`must be one of "Artifact", "FileSystem"`),
			},
			{
				Config:      strings.Replace(basic, `destination_type  = "FileSystem"`, ``, 1),
				ExpectError: regexp.MustCompile("the destination block must name a destination_type"),
			},
			{
				Config:      strings.Replace(basic, `applications_directory = "/tmp/applications"`, `applications_directory = "   "`, 1),
				ExpectError: regexp.MustCompile("The value must not be blank"),
			},
		},
	})
}

func testAccOfflinePackageDropDeploymentTargetHasEncryptionPassword(prefix string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[prefix]
		if !ok {
			return fmt.Errorf("Not found: %s", prefix)
		}

		deploymentTarget, err := machines.GetByID(octoClient, octoClient.GetSpaceID(), rs.Primary.ID)
		if err != nil {
			return err
		}

		endpoint, ok := deploymentTarget.Endpoint.(*machines.OfflinePackageDropEndpoint)
		if !ok {
			return fmt.Errorf("expected an offline package drop endpoint, got %T", deploymentTarget.Endpoint)
		}
		if endpoint.SensitiveVariablesEncryptionPassword == nil || !endpoint.SensitiveVariablesEncryptionPassword.HasValue {
			return fmt.Errorf("the encryption password of %s was not kept", rs.Primary.ID)
		}

		return nil
	}
}

func testAccOfflinePackageDropDeploymentTargetDestination(prefix, destinationType, dropFolderPath string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[prefix]
		if !ok {
			return fmt.Errorf("Not found: %s", prefix)
		}

		deploymentTarget, err := machines.GetByID(octoClient, octoClient.GetSpaceID(), rs.Primary.ID)
		if err != nil {
			return err
		}

		endpoint, ok := deploymentTarget.Endpoint.(*machines.OfflinePackageDropEndpoint)
		if !ok {
			return fmt.Errorf("expected an offline package drop endpoint, got %T", deploymentTarget.Endpoint)
		}
		if endpoint.Destination == nil || endpoint.Destination.DestinationType != destinationType || endpoint.Destination.DropFolderPath != dropFolderPath {
			return fmt.Errorf("the destination of %s is %+v, want %s with %s", rs.Primary.ID, endpoint.Destination, destinationType, dropFolderPath)
		}

		return nil
	}
}

func testAccOfflinePackageDropDeploymentTargetBasic(localName, environmentLocalName, name, environmentName, applicationsDirectory, workingDirectory, dropFolderPath string) string {
	return fmt.Sprintf(`
		resource "octopusdeploy_environment" "%s" {
			name        = "%s"
			description = "Test environment for offline package drop deployment target"
		}

		resource "octopusdeploy_offline_package_drop_deployment_target" "%s" {
			name                   = "%s"
			environments           = [octopusdeploy_environment.%s.id]
			roles                  = ["offline"]
			applications_directory = "%s"
			working_directory      = "%s"

			sensitive_variables_encryption_password = "Password01!"

			destination {
				destination_type  = "FileSystem"
				drop_folder_path  = "%s"
			}
		}`, environmentLocalName, environmentName, localName, name, environmentLocalName, applicationsDirectory, workingDirectory, dropFolderPath)
}

func testAccOfflinePackageDropDeploymentTargetMinimal(localName, environmentLocalName, name, environmentName string) string {
	return fmt.Sprintf(`
		resource "octopusdeploy_environment" "%s" {
			name        = "%s"
			description = "Test environment for offline package drop deployment target"
		}

		resource "octopusdeploy_offline_package_drop_deployment_target" "%s" {
			name                   = "%s"
			environments           = [octopusdeploy_environment.%s.id]
			roles                  = ["offline"]
			applications_directory = "/tmp/apps"
			working_directory      = "/tmp/work"

			sensitive_variables_encryption_password = "Password01!"
		}`, environmentLocalName, environmentName, localName, name, environmentLocalName)
}

// testAccOfflinePackageDropDeploymentTargetConfig is the basic configuration with the
// optional parts: an empty password leaves the password out, and an empty drop folder
// path leaves the destination block out.
func testAccOfflinePackageDropDeploymentTargetConfig(localName, environmentLocalName, name, environmentName, applicationsDirectory, workingDirectory, password, dropFolderPath string) string {
	config := fmt.Sprintf(`
		resource "octopusdeploy_environment" "%s" {
			name        = "%s"
			description = "Test environment for offline package drop deployment target"
		}

		resource "octopusdeploy_offline_package_drop_deployment_target" "%s" {
			name                   = "%s"
			environments           = [octopusdeploy_environment.%s.id]
			roles                  = ["offline"]
			applications_directory = "%s"
			working_directory      = "%s"
`, environmentLocalName, environmentName, localName, name, environmentLocalName, applicationsDirectory, workingDirectory)

	if password != "" {
		config += fmt.Sprintf("\n\t\t\tsensitive_variables_encryption_password = %q\n", password)
	}

	if dropFolderPath != "" {
		config += fmt.Sprintf("\n\t\t\tdestination {\n\t\t\t\tdestination_type = \"FileSystem\"\n\t\t\t\tdrop_folder_path = %q\n\t\t\t}\n", dropFolderPath)
	}

	return config + "\t\t}"
}

func testAccOfflinePackageDropDeploymentTargetTwoEnvironments(localName, environmentLocalName, name, firstEnvironmentName, secondEnvironmentName, firstRole, secondRole string) string {
	return fmt.Sprintf(`
		resource "octopusdeploy_environment" "%s_first" {
			name        = "%s"
			description = "Test environment for offline package drop deployment target"
		}

		resource "octopusdeploy_environment" "%s_second" {
			name        = "%s"
			description = "Test environment for offline package drop deployment target"
		}

		resource "octopusdeploy_offline_package_drop_deployment_target" "%s" {
			name                   = "%s"
			environments           = [octopusdeploy_environment.%s_first.id, octopusdeploy_environment.%s_second.id]
			roles                  = ["%s", "%s"]
			applications_directory = "/tmp/applications"
			working_directory      = "/tmp/working"

			sensitive_variables_encryption_password = "Password01!"
		}`, environmentLocalName, firstEnvironmentName, environmentLocalName, secondEnvironmentName, localName, name, environmentLocalName, environmentLocalName, firstRole, secondRole)
}

func testAccOfflinePackageDropDeploymentTargetExists(prefix string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		deploymentTargetID := s.RootModule().Resources[prefix].Primary.ID
		if _, err := machines.GetByID(octoClient, octoClient.GetSpaceID(), deploymentTargetID); err != nil {
			return err
		}

		return nil
	}
}

func testAccOfflinePackageDropDeploymentTargetCheckDestroy(s *terraform.State) error {
	for _, rs := range s.RootModule().Resources {
		if rs.Type != "octopusdeploy_offline_package_drop_deployment_target" {
			continue
		}

		if deploymentTarget, err := machines.GetByID(octoClient, octoClient.GetSpaceID(), rs.Primary.ID); err == nil {
			return fmt.Errorf("offline package drop deployment target (%s) still exists", deploymentTarget.GetID())
		}
	}

	return nil
}

func testAccOfflinePackageDropDeploymentTargetImportStateIdFunc(resourceName string) resource.ImportStateIdFunc {
	return func(s *terraform.State) (string, error) {
		rs, ok := s.RootModule().Resources[resourceName]
		if !ok {
			return "", fmt.Errorf("Not found: %s", resourceName)
		}

		return rs.Primary.ID, nil
	}
}
