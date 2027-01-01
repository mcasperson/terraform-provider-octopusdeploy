package octopusdeploy_framework

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

// awsOIDCAccountHCL describes an account next to an environment and a tenant. The attributes are HCL.
func awsOIDCAccountHCL(name string, attributes ...string) string {
	return fmt.Sprintf(`
resource "octopusdeploy_environment" "test" {
  name = %[1]q
}
resource "octopusdeploy_tenant" "test" {
  name = %[1]q
}
resource "octopusdeploy_aws_openid_connect_account" "test" {
  depends_on = [octopusdeploy_environment.test, octopusdeploy_tenant.test]
  name       = %[1]q
  role_arn   = "arn:aws:iam::123456789012:role/test"
  %[2]s
}
`, name, strings.Join(attributes, "\n  "))
}

func awsOIDCAccountTest(t *testing.T, steps ...resource.TestStep) {
	t.Helper()
	resource.Test(t, resource.TestCase{
		CheckDestroy:             testAccAWSOpenIDConnectAccountCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps:                    steps,
	})
}

func awsOIDCAccountAction(action plancheck.ResourceActionType, checks ...plancheck.PlanCheck) resource.ConfigPlanChecks {
	return resource.ConfigPlanChecks{PreApply: append([]plancheck.PlanCheck{plancheck.ExpectResourceAction(awsOIDCAccountResourceName, action)}, checks...)}
}

func saveAwsOIDCAccountID(id *string) resource.TestCheckFunc {
	return resource.TestCheckResourceAttrWith(awsOIDCAccountResourceName, "id", func(value string) error {
		*id = value
		return nil
	})
}

// limitAwsOIDCAccount limits an account to the environment and the tenant of the configuration, in Octopus only.
func limitAwsOIDCAccount(t *testing.T, name string, id string) {
	t.Helper()
	member := func(collection string) []any {
		return []any{octopusDocument(t, collection+"?partialName="+name, nil)["Items"].([]any)[0].(map[string]any)["Id"]}
	}
	environments, tenants := member("environments"), member("tenants")
	octopusDocument(t, "accounts/"+id, func(document map[string]any) {
		document["EnvironmentIds"] = environments
		document["TenantIds"] = tenants
		document["TenantedDeploymentParticipation"] = "Tenanted"
	})
}

// An update wrote the limits of the plan, and so opened an account that was limited after it.
func TestAccAWSOIDCAccountUpdateKeepsTheLimitsItDoesNotName(t *testing.T) {
	t.Parallel()
	name, id := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha), ""
	holds := func(mode string, environments int, tenants int) resource.TestCheckFunc {
		return func(*terraform.State) error {
			held := octopusDocument(t, "accounts/"+id, nil)
			if held["TenantedDeploymentParticipation"] != mode || len(held["EnvironmentIds"].([]any)) != environments || len(held["TenantIds"].([]any)) != tenants {
				return fmt.Errorf("Octopus holds %v, %v and %v", held["TenantedDeploymentParticipation"], held["EnvironmentIds"], held["TenantIds"])
			}
			return nil
		}
	}
	awsOIDCAccountTest(t,
		resource.TestStep{Config: awsOIDCAccountHCL(name), Check: saveAwsOIDCAccountID(&id)},
		resource.TestStep{
			Config: awsOIDCAccountHCL(name, `description = "one"`),
			ConfigPlanChecks: awsOIDCAccountAction(plancheck.ResourceActionUpdate, betweenPlanAndApply(func() error {
				limitAwsOIDCAccount(t, name, id)
				return nil
			})),
			Check: holds("Tenanted", 1, 1),
		},
		// Octopus refuses Tenanted without tenants, so the mode has to follow the list.
		resource.TestStep{Config: awsOIDCAccountHCL(name, `tenants = []`), Check: holds("Untenanted", 1, 0)},
		// The mode could not be reached while Octopus held tenants.
		resource.TestStep{
			PreConfig: func() { limitAwsOIDCAccount(t, name, id) },
			Config:    awsOIDCAccountHCL(name, `tenanted_deployment_participation = "Untenanted"`),
			Check:     holds("Untenanted", 1, 0),
		},
		resource.TestStep{Config: awsOIDCAccountHCL(name, `environments = []`), Check: holds("Untenanted", 0, 0)},
	)
}

// A longer session, or a text that is not a number, was not shown when the configuration left the duration out.
func TestAccAWSOIDCAccountShowsAChangedSessionDuration(t *testing.T) {
	t.Parallel()
	name, id := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha), ""
	steps := []resource.TestStep{{
		Config: awsOIDCAccountHCL(name),
		Check:  resource.ComposeTestCheckFunc(saveAwsOIDCAccountID(&id), resource.TestCheckResourceAttr(awsOIDCAccountResourceName, "session_duration", "3600")),
	}}
	for _, stored := range []string{"43200", "1h", ""} {
		steps = append(steps, resource.TestStep{
			PreConfig: func() {
				octopusDocument(t, "accounts/"+id, func(document map[string]any) { document["SessionDuration"] = stored })
			},
			Config:           awsOIDCAccountHCL(name),
			ConfigPlanChecks: awsOIDCAccountAction(plancheck.ResourceActionUpdate),
			Check: func(*terraform.State) error {
				if held := octopusDocument(t, "accounts/"+id, nil)["SessionDuration"]; held != "3600" {
					return fmt.Errorf("Octopus holds the session duration %v", held)
				}
				return nil
			},
		})
	}
	// Octopus takes 0 for its default.
	awsOIDCAccountTest(t, append(steps, resource.TestStep{Config: awsOIDCAccountHCL(name, `session_duration = 0`), ConfigPlanChecks: awsOIDCAccountAction(plancheck.ResourceActionNoop)})...)
}

// A blank environment was dropped, which left an account for every environment.
func TestAccAWSOIDCAccountRefusesWhilePlanning(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	var steps []resource.TestStep
	for _, refused := range [][2]string{
		{"must not be blank", `environments = [""]`},
		{"must not be blank", `execution_subject_keys = [""]`},
		{`is\s+Untenanted`, "tenanted_deployment_participation = \"Untenanted\"\n tenants = [octopusdeploy_tenant.test.id]"},
		{`is\s+Tenanted`, `tenanted_deployment_participation = "Tenanted"`},
		{"cannot be used", `custom_claims = { sub = "a" }`},
		{"cannot be used", `custom_claims = { "$type" = "a" }`},
		{"cannot be used", `custom_claims = { date = "2024-01-01T00:00:00Z" }`},
		{"looks like a date", `description = "2024-01-01T00:00:00Z"`},
		{"above", `session_duration = 99999999999`},
	} {
		steps = append(steps, resource.TestStep{Config: awsOIDCAccountHCL(name, refused[1]), PlanOnly: true, ExpectError: regexp.MustCompile(refused[0])})
	}
	awsOIDCAccountTest(t, append(steps, resource.TestStep{Config: awsOIDCAccountHCL(name)})...)
}

// A value that is only known during the apply is checked again.
func TestAccAWSOIDCAccountRefusesABlankEnvironmentDuringTheApply(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	awsOIDCAccountTest(t,
		resource.TestStep{
			Config:      awsOIDCAccountHCL(name, `environments = [terraform_data.test.output]`) + "resource \"terraform_data\" \"test\" {\n  input = \"\"\n}\n",
			ExpectError: regexp.MustCompile("must not be blank"),
		},
		resource.TestStep{Config: awsOIDCAccountHCL(name)},
	)
}

// The replacement in another space was created without the limits that only Octopus held.
func TestAccAWSOIDCAccountKeepsItsLimitsInAnotherSpace(t *testing.T) {
	t.Parallel()
	space := NewTestSpace(t)
	name, id := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha), ""
	moved := fmt.Sprintf("space_id = %q", space.ID)
	awsOIDCAccountTest(t,
		resource.TestStep{Config: awsOIDCAccountHCL(name), Check: saveAwsOIDCAccountID(&id)},
		resource.TestStep{
			PreConfig:   func() { limitAwsOIDCAccount(t, name, id) },
			Config:      awsOIDCAccountHCL(name, moved),
			ExpectError: regexp.MustCompile("would\\s+lose"),
		},
		resource.TestStep{
			Config:           awsOIDCAccountHCL(name, moved, `environments = []`, `tenants = []`, `tenant_tags = []`),
			ConfigPlanChecks: awsOIDCAccountAction(plancheck.ResourceActionReplace),
			Check:            resource.TestCheckResourceAttr(awsOIDCAccountResourceName, "space_id", space.ID),
		},
	)
}
