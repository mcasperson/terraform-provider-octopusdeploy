package octopusdeploy

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/acctest"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/resource"
)

func TestTokenAccountBasic(t *testing.T) {
	t.Parallel()
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	resourceName := "octopusdeploy_token_account." + localName

	description := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	tenantedDeploymentParticipation := core.TenantedDeploymentModeTenantedOrUntenanted
	token := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testAccountCheckDestroy,
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testTokenAccountBasic(localName, description, name, tenantedDeploymentParticipation, token),
				Check: resource.ComposeTestCheckFunc(
					testAccountExists(resourceName),
					resource.TestCheckResourceAttr(resourceName, "description", description),
					resource.TestCheckResourceAttrSet(resourceName, "id"),
					resource.TestCheckResourceAttr(resourceName, "name", name),
					resource.TestCheckResourceAttrSet(resourceName, "space_id"),
					resource.TestCheckResourceAttr(resourceName, "tenanted_deployment_participation", string(tenantedDeploymentParticipation)),
					resource.TestCheckResourceAttr(resourceName, "token", token),
				),
			},
		},
	})
}

// An update that leaves environments out must keep the environments Octopus
// holds, not clear them and open the account to every environment.
func TestTokenAccountUpdateKeepsUnnamedEnvironments(t *testing.T) {
	t.Parallel()
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	resourceName := "octopusdeploy_token_account." + localName
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	description := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	newDescription := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	token := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)

	config := func(desc string, withEnvironments bool) string {
		envs := ""
		if withEnvironments {
			envs = fmt.Sprintf("\n\tenvironments = [octopusdeploy_environment.%s.id]", localName)
		}
		return fmt.Sprintf(`
resource "octopusdeploy_environment" "%s" {
	name = "%s"
}
resource "octopusdeploy_token_account" "%s" {
	description = "%s"
	name        = "%s"
	token       = "%s"%s
	depends_on  = [octopusdeploy_environment.%s]
}`, localName, "env-"+localName, localName, desc, name, token, envs, localName)
	}

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testAccountCheckDestroy,
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: config(description, true),
				Check: resource.ComposeTestCheckFunc(
					testAccountExists(resourceName),
					resource.TestCheckResourceAttr(resourceName, "environments.#", "1"),
				),
			},
			{
				Config: config(newDescription, false),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "description", newDescription),
					resource.TestCheckResourceAttr(resourceName, "environments.#", "1"),
				),
			},
		},
	})
}

func TestTokenAccountRejectsBlankToken(t *testing.T) {
	t.Parallel()
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{{
			Config: `resource "octopusdeploy_token_account" "blank" {
	name  = "blank-token-account"
	token = "   "
}`,
			ExpectError: regexp.MustCompile(`must not be blank`),
		}},
	})
}

func TestTokenAccountRejectsTenantedWithoutTenants(t *testing.T) {
	t.Parallel()
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{{
			Config: `resource "octopusdeploy_token_account" "tenanted" {
	name                              = "tenanted-no-tenants"
	token                             = "some-token"
	tenanted_deployment_participation = "Tenanted"
	tenants                           = []
	tenant_tags                       = []
}`,
			ExpectError: regexp.MustCompile(`Tenanted.*without tenants`),
		}},
	})
}

func testTokenAccountBasic(localName string, description string, name string, tenantedDeploymentParticipation core.TenantedDeploymentMode, token string) string {
	return fmt.Sprintf(`resource "octopusdeploy_token_account" "%s" {
		description                       = "%s"
		name                              = "%s"
		tenanted_deployment_participation = "%s"
		tenants                           = []
		token                             = "%s"
	}`, localName, description, name, tenantedDeploymentParticipation, token)
}
