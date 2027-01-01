package octopusdeploy_framework

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/machines"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

const ecsTargetAddress = "octopusdeploy_aws_ecs_cluster_deployment_target.test"

// ecsTargetHCL describes a target next to two environments and two tenants. The attributes are HCL.
func ecsTargetHCL(name string, attributes ...string) string {
	return fmt.Sprintf(`
resource "octopusdeploy_environment" "test" {
  count = 2
  name  = "%[1]s ${count.index}"
}
resource "octopusdeploy_tenant" "test" {
  count = 2
  name  = "%[1]s ${count.index}"
}
resource "octopusdeploy_aws_ecs_cluster_deployment_target" "test" {
  depends_on = [octopusdeploy_environment.test, octopusdeploy_tenant.test]
  %[2]s
}
`, name, strings.Join(attributes, "\n  "))
}

const ecsTargetOneEnvironment = "environments = [octopusdeploy_environment.test[0].id]"

func ecsTargetBase(name string) string {
	return fmt.Sprintf("name = %q\n cluster_name = \"c\"\n region = \"us-east-1\"\n use_instance_role = true", name)
}

func ecsTargetTest(t *testing.T, steps ...resource.TestStep) {
	t.Helper()
	resource.Test(t, resource.TestCase{
		CheckDestroy:             testAccAwsEcsClusterDeploymentTargetCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps:                    steps,
	})
}

func ecsTargetAction(action plancheck.ResourceActionType, checks ...plancheck.PlanCheck) resource.ConfigPlanChecks {
	return resource.ConfigPlanChecks{PreApply: append([]plancheck.PlanCheck{plancheck.ExpectResourceAction(ecsTargetAddress, action)}, checks...)}
}

func saveEcsTargetID(id *string) resource.TestCheckFunc {
	return resource.TestCheckResourceAttrWith(ecsTargetAddress, "id", func(value string) error {
		*id = value
		return nil
	})
}

// A write replaces the whole target. It used the values of the plan for what the configuration does not name, and so
// enabled a target that was disabled after the plan, and opened one that was limited to a tenant.
func TestAccAwsEcsTargetUpdateKeepsWhatItDoesNotName(t *testing.T) {
	t.Parallel()
	name, id := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha), ""
	ecsTargetTest(t,
		resource.TestStep{
			Config: ecsTargetHCL(name, ecsTargetBase(name), ecsTargetOneEnvironment, `roles = ["web"]`),
			Check:  saveEcsTargetID(&id),
		},
		resource.TestStep{
			Config: ecsTargetHCL(name, ecsTargetBase(name), ecsTargetOneEnvironment, `roles = ["web", "api"]`),
			ConfigPlanChecks: ecsTargetAction(plancheck.ResourceActionUpdate, betweenPlanAndApply(func() error {
				tenant := octopusDocument(t, "tenants?partialName="+name, nil)["Items"].([]any)[0].(map[string]any)
				octopusDocument(t, "machines/"+id, func(document map[string]any) {
					document["IsDisabled"] = true
					document["TenantIds"] = []any{tenant["Id"]}
					document["TenantedDeploymentParticipation"] = "Tenanted"
				})
				return nil
			})),
			Check: func(*terraform.State) error {
				held := octopusDocument(t, "machines/"+id, nil)
				if held["IsDisabled"] != true || held["TenantedDeploymentParticipation"] != "Tenanted" || len(held["TenantIds"].([]any)) != 1 || len(held["Roles"].([]any)) != 2 {
					return fmt.Errorf("Octopus holds %v", held)
				}
				return nil
			},
		},
		// Naming the mode removes the tenants, and the plan says so.
		resource.TestStep{
			Config: ecsTargetHCL(name, ecsTargetBase(name), ecsTargetOneEnvironment, `roles = ["web", "api"]`, `tenanted_deployment_participation = "Untenanted"`),
			Check: resource.ComposeTestCheckFunc(
				resource.TestCheckResourceAttr(ecsTargetAddress, "tenants.#", "0"),
				resource.TestCheckResourceAttr(ecsTargetAddress, "tenanted_deployment_participation", "Untenanted")),
		},
	)
}

// Octopus sorts the lists, ignores case, and trims texts. Each of these was planned as a change forever, and a space ID
// in another case replaced the target on every apply. Every step of the test fails when the next plan is not empty.
func TestAccAwsEcsTargetReachesAnEmptyPlan(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	target := ecsTargetHCL(name,
		fmt.Sprintf(`name = "  %s "`, name), `cluster_name = " c "`, `region = "us-east-1 "`, `use_instance_role = true`,
		`environments = [lower(octopusdeploy_environment.test[1].id), octopusdeploy_environment.test[0].id, octopusdeploy_environment.test[0].id]`,
		`tenants = reverse(sort(octopusdeploy_tenant.test[*].id))`,
		`roles = ["zeta", " Beta ", "alpha", "ZETA"]`,
		`space_id = lower(octopusdeploy_environment.test[0].space_id)`)
	ecsTargetTest(t,
		resource.TestStep{Config: target, Check: resource.TestCheckResourceAttr(ecsTargetAddress, "tenanted_deployment_participation", "Tenanted")},
		resource.TestStep{Config: strings.Replace(target, `"zeta", " Beta ", "alpha"`, `"alpha", "beta", "Zeta"`, 1), ConfigPlanChecks: ecsTargetAction(plancheck.ResourceActionNoop)},
		// A member that is really gone is still a change.
		resource.TestStep{Config: strings.Replace(target, `"zeta", " Beta ", "alpha", "ZETA"`, `"zeta", "alpha"`, 1), ConfigPlanChecks: ecsTargetAction(plancheck.ResourceActionUpdate)},
	)
}

func TestAccAwsEcsTargetRefusesWhilePlanning(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	refused := func(message string, attributes ...string) resource.TestStep {
		return resource.TestStep{Config: ecsTargetHCL(name, append([]string{ecsTargetOneEnvironment}, attributes...)...), PlanOnly: true, ExpectError: regexp.MustCompile(message)}
	}
	roles := `roles = ["web"]`
	account := fmt.Sprintf("name = %q\n cluster_name = \"c\"\n region = \"us-east-1\"", name)
	ecsTargetTest(t,
		refused("account_id is required", account, roles),
		refused("assumed_role_arn is required", ecsTargetBase(name), roles, `assume_role = true`),
		refused("is\\s+Untenanted", ecsTargetBase(name), roles, `tenanted_deployment_participation = "Untenanted"`, `tenants = [octopusdeploy_tenant.test[0].id]`),
		refused("is\\s+Tenanted", ecsTargetBase(name), roles, `tenanted_deployment_participation = "Tenanted"`),
		refused("must not be blank", ecsTargetBase(name), `roles = ["web", ""]`),
		refused("pipe", ecsTargetBase(name), `roles = ["a|b"]`),
		resource.TestStep{Config: ecsTargetHCL(name, ecsTargetBase(name), ecsTargetOneEnvironment, roles)},
	)
}

// Tenants that are only known during the apply decide the mode, so the plan must not promise one.
func TestAccAwsEcsTargetWithTenantsKnownDuringTheApply(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	extra := func(tenant int) string {
		return fmt.Sprintf("\nresource \"terraform_data\" \"tenants\" {\n  input = [octopusdeploy_tenant.test[%d].id]\n}\n", tenant)
	}
	base := []string{ecsTargetBase(name), ecsTargetOneEnvironment, `roles = ["web"]`}
	ecsTargetTest(t,
		resource.TestStep{Config: ecsTargetHCL(name, base...) + extra(0)},
		resource.TestStep{
			Config: ecsTargetHCL(name, append(base, `tenants = terraform_data.tenants.output`)...) + extra(1),
			Check: resource.ComposeTestCheckFunc(
				resource.TestCheckResourceAttr(ecsTargetAddress, "tenants.#", "1"),
				resource.TestCheckResourceAttr(ecsTargetAddress, "tenanted_deployment_participation", "Tenanted")),
		},
	)
}

func TestAccAwsEcsTargetAlreadyDeleted(t *testing.T) {
	t.Parallel()
	name, id := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha), ""
	config := ecsTargetHCL(name, ecsTargetBase(name), ecsTargetOneEnvironment, `roles = ["web"]`)
	ecsTargetTest(t,
		resource.TestStep{Config: config, Check: saveEcsTargetID(&id)},
		resource.TestStep{
			Config:  config,
			Destroy: true,
			ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{betweenPlanAndApply(func() error {
				return machines.DeleteByID(octoClient, octoClient.GetSpaceID(), id)
			})}},
		},
	)
}

// The space of the provider was the only one that an import could read, and a new space_id lost a limit without a word.
func TestAccAwsEcsTargetInAnotherSpace(t *testing.T) {
	t.Parallel()
	space := NewTestSpace(t)
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	config := func(spaceID string, attributes string) string {
		return fmt.Sprintf(`
resource "octopusdeploy_environment" "test" {
  name     = "%[1]s"
  space_id = "%[2]s"
}
resource "octopusdeploy_aws_ecs_cluster_deployment_target" "test" {
  space_id     = "%[3]s"
  environments = [octopusdeploy_environment.test.id]
  roles        = ["web"]
  %[4]s
  %[5]s
}`, name, space.ID, spaceID, ecsTargetBase(name), attributes)
	}
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{Config: config(space.ID, `is_disabled = true`)},
			{
				ResourceName:      ecsTargetAddress,
				ImportState:       true,
				ImportStateVerify: true,
				ImportStateIdFunc: func(s *terraform.State) (string, error) {
					return space.ID + ":" + s.RootModule().Resources[ecsTargetAddress].Primary.ID, nil
				},
			},
			// The same space in another case is not a replacement, so nothing is lost.
			{Config: config(strings.ToLower(space.ID), ""), PlanOnly: true},
			{Config: config(octoClient.GetSpaceID(), ""), PlanOnly: true, ExpectError: regexp.MustCompile("would lose")},
			{Config: config(space.ID, `is_disabled = true`)},
		},
	})
}
