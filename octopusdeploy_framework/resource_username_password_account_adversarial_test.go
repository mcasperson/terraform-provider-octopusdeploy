package octopusdeploy_framework

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

const usernamePasswordAccountAddress = "octopusdeploy_username_password_account.test"

func usernamePasswordAccountHCL(name string, attributes ...string) string {
	hcl := fmt.Sprintf(`
resource "octopusdeploy_environment" "test" {
  name = "%[1]s-env"
}
resource "octopusdeploy_username_password_account" "test" {
  depends_on = [octopusdeploy_environment.test]
  name     = "%[1]s"
  username = "user1"
  password = "Secret1!"
`, name)
	for _, a := range attributes {
		hcl += "  " + a + "\n"
	}
	return hcl + "}\n"
}

func TestAccUsernamePasswordAccountRefusesUntenantedWithTenantTags(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(16, acctest.CharSetAlpha)
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{{
			Config:      usernamePasswordAccountHCL(name, `tenanted_deployment_participation = "Untenanted"`, `tenant_tags = ["SomeTagSet/SomeTag"]`),
			ExpectError: regexp.MustCompile("An untenanted .* cannot have tenants"),
		}},
	})
}

func TestAccUsernamePasswordAccountRefusesTenantedWithoutTenants(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(16, acctest.CharSetAlpha)
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{{
			Config:      usernamePasswordAccountHCL(name, `tenanted_deployment_participation = "Tenanted"`),
			ExpectError: regexp.MustCompile("A tenanted .* needs tenants"),
		}},
	})
}

func TestAccUsernamePasswordAccountRefusesInvalidValues(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, attr, want string }{
		{"mode", `tenanted_deployment_participation = "Bogus"`, "must be one of"},
		{"blank-env", `environments = [""]`, "must not be blank"},
		{"blank-username", `username = " "`, "must not be blank"},
		{"blank-password", `password = ""`, "must not be blank"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			name := acctest.RandStringFromCharSet(16, acctest.CharSetAlpha)
			// The helper already sets username/password; overriding them duplicates
			// the attribute, so build the config by hand for those cases.
			config := usernamePasswordAccountHCL(name, tc.attr)
			if tc.name == "blank-username" || tc.name == "blank-password" {
				attr := "user1"
				pw := "Secret1!"
				if tc.name == "blank-username" {
					attr = " "
				} else {
					pw = ""
				}
				config = fmt.Sprintf("resource \"octopusdeploy_username_password_account\" \"test\" {\n  name = %q\n  username = %q\n  password = %q\n}\n", name, attr, pw)
			}
			resource.Test(t, resource.TestCase{
				PreCheck:                 func() { TestAccPreCheck(t) },
				ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
				Steps: []resource.TestStep{{
					Config:      config,
					ExpectError: regexp.MustCompile(tc.want),
				}},
			})
		})
	}
}

func TestAccUsernamePasswordAccountUpdateKeepsUnnamedEnvironments(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(16, acctest.CharSetAlpha)
	var id string
	holdsEnv := func() resource.TestCheckFunc {
		return func(*terraform.State) error {
			doc := octopusDocument(t, "accounts/"+id, nil)
			envs, _ := doc["EnvironmentIds"].([]any)
			if len(envs) != 1 {
				return fmt.Errorf("Octopus holds EnvironmentIds %v, want one", doc["EnvironmentIds"])
			}
			return nil
		}
	}
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: usernamePasswordAccountHCL(name, `environments = [octopusdeploy_environment.test.id]`),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrWith(usernamePasswordAccountAddress, "id", func(v string) error { id = v; return nil }),
					holdsEnv(),
				),
			},
			{
				// Only the description changes; environments are left out and must stay.
				Config: usernamePasswordAccountHCL(name, `description = "changed"`),
				Check:  holdsEnv(),
			},
			{
				// Naming [] removes them.
				Config: usernamePasswordAccountHCL(name, `environments = []`),
				Check: func(*terraform.State) error {
					doc := octopusDocument(t, "accounts/"+id, nil)
					if envs, _ := doc["EnvironmentIds"].([]any); len(envs) != 0 {
						return fmt.Errorf("Octopus holds EnvironmentIds %v, want none", doc["EnvironmentIds"])
					}
					return nil
				},
			},
		},
	})
}

func TestAccUsernamePasswordAccountLowercaseEnvironmentIDConverges(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(16, acctest.CharSetAlpha)
	config := usernamePasswordAccountHCL(name, `environments = [lower(octopusdeploy_environment.test.id)]`)
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{Config: config},
			{Config: config}, // second plan must be empty
		},
	})
}

func TestAccUsernamePasswordAccountImport(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(16, acctest.CharSetAlpha)
	config := usernamePasswordAccountHCL(name, `environments = [octopusdeploy_environment.test.id]`)
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{Config: config},
			{
				ResourceName:            usernamePasswordAccountAddress,
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"password"},
				ImportStateIdFunc:       testAccUsernamePasswordAccountImportStateIdFunc(usernamePasswordAccountAddress),
			},
			{Config: config},
		},
	})
}
