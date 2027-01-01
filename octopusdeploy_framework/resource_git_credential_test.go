package octopusdeploy_framework

import (
	"fmt"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/credentials"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

// TestGitCredentialBasic creates a credential, changes it in place, imports it and destroys it.
func TestGitCredentialBasic(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	description := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	address := gitCredentialAddress("basic")
	config := func(descriptionValue string) string {
		return gitCredentialConfig("basic",
			fmt.Sprintf("name = %q", name),
			fmt.Sprintf("description = %q", descriptionValue),
			`username = "git_user"`,
			`password = "secret_password"`,
			`repository_restrictions = { enabled = false, allowed_repositories = [] }`,
		)
	}
	gitCredentialTest(t,
		resource.TestStep{
			Config: config(description),
			Check: resource.ComposeTestCheckFunc(
				testAccCheckGitCredentialExists(address),
				resource.TestCheckResourceAttr(address, "name", name),
				resource.TestCheckResourceAttr(address, "description", description),
				resource.TestCheckResourceAttrSet(address, "space_id"),
				resource.TestCheckResourceAttr(address, "repository_restrictions.enabled", "false"),
				resource.TestCheckResourceAttr(address, "repository_restrictions.allowed_repositories.#", "0"),
			),
		},
		resource.TestStep{
			Config:           config(description + "-updated"),
			ConfigPlanChecks: gitCredentialAction("basic", plancheck.ResourceActionUpdate),
			Check:            resource.TestCheckResourceAttr(address, "description", description+"-updated"),
		},
		resource.TestStep{Config: config(description + "-updated"), ConfigPlanChecks: gitCredentialAction("basic", plancheck.ResourceActionNoop)},
		// The password is never answered by Octopus, so an import reads the credential without it.
		resource.TestStep{
			ResourceName:            address,
			ImportState:             true,
			ImportStateVerify:       true,
			ImportStateVerifyIgnore: []string{"password"},
		},
	)
}

func testAccCheckGitCredentialExists(address string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[address]
		if !ok {
			return fmt.Errorf("resource not found: %s", address)
		}
		credential, err := credentials.GetByID(octoClient, rs.Primary.Attributes["space_id"], rs.Primary.ID)
		if err != nil {
			return fmt.Errorf("could not read Git credential %s from Octopus: %w", rs.Primary.ID, err)
		}
		if credential == nil {
			return fmt.Errorf("Git credential %s no longer exists in Octopus", rs.Primary.ID)
		}
		return nil
	}
}
