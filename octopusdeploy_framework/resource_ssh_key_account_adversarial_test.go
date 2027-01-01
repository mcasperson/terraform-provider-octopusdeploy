package octopusdeploy_framework

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

func sshKeyAccountAdversarialHCL(name string, extra ...string) string {
	attrs := []string{
		fmt.Sprintf(`name = %q`, name),
		`private_key_file = "-----BEGIN RSA PRIVATE KEY-----\nMIIEpAIBAAKCAQEAfake\n-----END RSA PRIVATE KEY-----"`,
		`username = "sshuser"`,
	}
	if !strings.Contains(strings.Join(extra, "\n"), "tenanted_deployment_participation") {
		attrs = append(attrs, `tenanted_deployment_participation = "TenantedOrUntenanted"`)
	}
	return fmt.Sprintf("resource \"octopusdeploy_ssh_key_account\" \"test\" {\n\t%s\n}\n", strings.Join(append(attrs, extra...), "\n\t"))
}

func TestAccSSHKeyAccountAdversarialPlanRefusals(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(12, acctest.CharSetAlpha)
	refusals := []struct{ extra, message string }{
		{`tenanted_deployment_participation = "Tenanted"`, `Tenanted, which Octopus refuses without tenants`},
		{`tenanted_deployment_participation = "Untenanted"`, `Untenanted, which Octopus changes to a tenanted mode`},
		{`environments = [""]`, `must not be blank`},
		{`environments = ["Environments-9", "environments-9"]`, `repeats`},
		{`tenants = ["Tenants-1", "Tenants-1"]`, `repeats`},
	}
	var steps []resource.TestStep
	for _, refused := range refusals {
		extra := refused.extra
		if strings.Contains(extra, "Untenanted") {
			extra += "\n\ttenants = [\"Tenants-1\"]"
		}
		steps = append(steps, resource.TestStep{Config: sshKeyAccountAdversarialHCL(name, extra), PlanOnly: true, ExpectError: regexp.MustCompile(refused.message)})
	}
	// name and username refusals need their own configurations
	steps = append(steps,
		resource.TestStep{Config: sshKeyAccountAdversarialHCL("all"), PlanOnly: true, ExpectError: regexp.MustCompile(`(?i)all`)},
		resource.TestStep{Config: sshKeyAccountAdversarialHCL(strings.Repeat("x", 201)), PlanOnly: true, ExpectError: regexp.MustCompile(`range \(1 - 200\)`)},
	)
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps:                    steps,
	})
}

func TestAccSSHKeyAccountAdversarialKeepsUnnamedEnvironments(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(12, acctest.CharSetAlpha)
	env := acctest.RandStringFromCharSet(12, acctest.CharSetAlpha)
	withEnv := fmt.Sprintf(`
resource "octopusdeploy_environment" "%s" { name = "%s" }
%s`, env, env, strings.Replace(sshKeyAccountAdversarialHCL(name, `environments = [octopusdeploy_environment.`+env+`.id]`), "sshuser", "firstuser", 1))
	withoutEnv := fmt.Sprintf(`
resource "octopusdeploy_environment" "%s" { name = "%s" }
%s`, env, env, strings.Replace(sshKeyAccountAdversarialHCL(name), "sshuser", "seconduser", 1))
	// keep the destroy order: the account still limits the environment
	withoutEnv = strings.Replace(withoutEnv, `resource "octopusdeploy_ssh_key_account" "test" {`,
		`resource "octopusdeploy_ssh_key_account" "test" {
	depends_on = [octopusdeploy_environment.`+env+`]`, 1)
	resource.Test(t, resource.TestCase{
		CheckDestroy:             testAccSSHKeyAccountCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{Config: withEnv, Check: resource.TestCheckResourceAttr("octopusdeploy_ssh_key_account.test", "environments.#", "1")},
			{Config: withoutEnv, Check: resource.TestCheckResourceAttr("octopusdeploy_ssh_key_account.test", "environments.#", "1")},
		},
	})
}

func TestAccSSHKeyAccountAdversarialCompositeImport(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(12, acctest.CharSetAlpha)
	resource.Test(t, resource.TestCase{
		CheckDestroy:             testAccSSHKeyAccountCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{Config: sshKeyAccountAdversarialHCL(name)},
			{
				ResourceName:            "octopusdeploy_ssh_key_account.test",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"private_key_file", "private_key_passphrase"},
				ImportStateIdFunc: func(s *terraform.State) (string, error) {
					return octoClient.GetSpaceID() + ":" + s.RootModule().Resources["octopusdeploy_ssh_key_account.test"].Primary.ID, nil
				},
			},
		},
	})
}
