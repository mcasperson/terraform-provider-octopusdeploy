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

const kubernetesAgentTargetAddress = "octopusdeploy_kubernetes_agent_deployment_target.test"

type kubernetesAgentFixture struct {
	name string
	id   string
}

func newKubernetesAgentFixture() *kubernetesAgentFixture {
	return &kubernetesAgentFixture{name: acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)}
}

// config describes a target next to two environments. The attributes are HCL.
func (f *kubernetesAgentFixture) config(attributes ...string) string {
	text := strings.Join(attributes, "\n  ")
	for name, value := range map[string]string{
		"name":         fmt.Sprintf("%q", f.name),
		"uri":          `"poll://abcdef0123456789/"`,
		"thumbprint":   `"1234567890ABCDEF1234567890ABCDEF12345678"`,
		"roles":        `["k8s-agent"]`,
		"environments": "[octopusdeploy_environment.test.id]",
	} {
		if !regexp.MustCompile(`(?m)^\s*` + name + ` = `).MatchString(text) {
			text += fmt.Sprintf("\n  %s = %s", name, value)
		}
	}
	return fmt.Sprintf(`
resource "octopusdeploy_environment" "test" {
  name = "%[1]s"
}
resource "octopusdeploy_environment" "second" {
  name = "%[1]s-second"
}
resource "octopusdeploy_kubernetes_agent_deployment_target" "test" {
  %[2]s
}
`, f.name, text)
}

func (f *kubernetesAgentFixture) test(t *testing.T, steps ...resource.TestStep) {
	t.Helper()
	resource.Test(t, resource.TestCase{
		CheckDestroy:             testAccKubernetesAgentDeploymentTargetCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps:                    steps,
	})
}

func (f *kubernetesAgentFixture) saveID() resource.TestCheckFunc {
	return resource.TestCheckResourceAttrWith(kubernetesAgentTargetAddress, "id", func(value string) error {
		f.id = value
		return nil
	})
}

func kubernetesAgentAction(action plancheck.ResourceActionType, checks ...plancheck.PlanCheck) resource.ConfigPlanChecks {
	return resource.ConfigPlanChecks{PreApply: append([]plancheck.PlanCheck{plancheck.ExpectResourceAction(kubernetesAgentTargetAddress, action)}, checks...)}
}

// Octopus trims the name, answers the lists in an order and a spelling of its own, and
// stores the URI with a lower-case host, a trailing slash and no white space. Every
// step fails when the next plan is not empty.
func TestAccKubernetesAgentTargetReachesAnEmptyPlan(t *testing.T) {
	t.Parallel()
	f := newKubernetesAgentFixture()
	base := acctest.RandStringFromCharSet(12, acctest.CharSetAlpha)
	f.test(t,
		resource.TestStep{
			Config: f.config(
				fmt.Sprintf(`name = "  %s "`, f.name),
				`uri = "poll://ABCDEF0123456789"`,
				`thumbprint = "abcdef0123456789"`,
				fmt.Sprintf(`roles = ["%s", "%s"]`, strings.ToLower(base), strings.ToUpper(base)),
			),
			Check: f.saveID(),
		},
		// The environment ids come back by number, whatever order they were written in.
		resource.TestStep{
			Config: f.config(
				fmt.Sprintf(`name = "  %s "`, f.name),
				`uri = "poll://ABCDEF0123456789"`,
				`thumbprint = "abcdef0123456789"`,
				fmt.Sprintf(`roles = ["%s", "%s"]`, strings.ToLower(base), strings.ToUpper(base)),
				`environments = [octopusdeploy_environment.second.id, octopusdeploy_environment.test.id]`,
			),
		},
	)
}

// Octopus refuses these during the apply with a message that only makes sense at the
// terminal, and the expand function cannot send a padded URI at all, so the plan
// refuses them first.
func TestAccKubernetesAgentTargetRefusesWhilePlanning(t *testing.T) {
	t.Parallel()
	f := newKubernetesAgentFixture()
	refused := func(message string, attributes ...string) resource.TestStep {
		return resource.TestStep{Config: f.config(attributes...), PlanOnly: true, ExpectError: regexp.MustCompile(message)}
	}
	f.test(t,
		refused(`is\s+Untenanted`, `tenanted_deployment_participation = "Untenanted"`, `tenants = ["Tenants-1"]`),
		refused(`is\s+Tenanted`, `tenanted_deployment_participation = "Tenanted"`),
		refused("Thumbprints must only contain", `thumbprint = "zzz"`),
		refused("Please provide a thumbprint", `thumbprint = " "`),
		refused(`has to be a polling URI`, `uri = "https://example.com"`),
		refused("must not be blank", `roles = ["web", ""]`),
		resource.TestStep{Config: f.config()},
	)
}

// A write replaces the whole target. It used the plan for what the configuration does
// not name, so a target that was disabled, locked and namespace-bound between the plan
// and the apply was opened again by an unrelated change.
func TestAccKubernetesAgentTargetUpdateKeepsWhatItDoesNotName(t *testing.T) {
	t.Parallel()
	f := newKubernetesAgentFixture()
	f.test(t,
		resource.TestStep{
			Config: f.config(),
			Check:  f.saveID(),
		},
		resource.TestStep{
			Config: f.config(`roles = ["api", "k8s-agent"]`),
			ConfigPlanChecks: kubernetesAgentAction(plancheck.ResourceActionUpdate, betweenPlanAndApply(func() error {
				octopusDocument(t, "machines/"+f.id, func(document map[string]any) {
					document["IsDisabled"] = true
					endpoint := document["Endpoint"].(map[string]any)
					endpoint["UpgradeLocked"] = true
					endpoint["DefaultNamespace"] = "locked-namespace"
				})
				return nil
			})),
			Check: func(*terraform.State) error {
				document := octopusDocument(t, "machines/"+f.id, nil)
				if document["IsDisabled"] != true {
					return fmt.Errorf("the target was enabled again: %v", document["IsDisabled"])
				}
				endpoint := document["Endpoint"].(map[string]any)
				if endpoint["UpgradeLocked"] != true || endpoint["DefaultNamespace"] != "locked-namespace" {
					return fmt.Errorf("the endpoint lost its lock or namespace: %v %v", endpoint["UpgradeLocked"], endpoint["DefaultNamespace"])
				}
				return nil
			},
		},
		resource.TestStep{
			Config:           f.config(`roles = ["api", "k8s-agent"]`),
			ConfigPlanChecks: kubernetesAgentAction(plancheck.ResourceActionNoop),
		},
	)
}

// A target that is gone from Octopus is deleted, not a failure of the destroy.
func TestAccKubernetesAgentTargetAlreadyDeleted(t *testing.T) {
	t.Parallel()
	f := newKubernetesAgentFixture()
	f.test(t,
		resource.TestStep{Config: f.config(), Check: f.saveID()},
		resource.TestStep{
			Config:  f.config(),
			Destroy: true,
			ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{betweenPlanAndApply(func() error {
				return machines.DeleteByID(octoClient, octoClient.GetSpaceID(), f.id)
			})}},
		},
	)
}

// A new space_id replaces the target, and the new one would be enabled when only
// Octopus holds that it is disabled.
func TestAccKubernetesAgentTargetInAnotherSpace(t *testing.T) {
	t.Parallel()
	space := NewTestSpace(t)
	f := newKubernetesAgentFixture()
	config := func(spaceID string, attributes ...string) string {
		text := strings.Join(attributes, "\n  ")
		for name, value := range map[string]string{
			"roles":        `["k8s-agent"]`,
			"space_id":     fmt.Sprintf("%q", spaceID),
			"thumbprint":   `"1234567890ABCDEF1234567890ABCDEF12345678"`,
			"uri":          `"poll://abcdef0123456789/"`,
			"environments": "[octopusdeploy_environment.test.id]",
		} {
			if !regexp.MustCompile(`(?m)^\s*` + name + ` = `).MatchString(text) {
				text += fmt.Sprintf("\n  %s = %s", name, value)
			}
		}
		return fmt.Sprintf(`
resource "octopusdeploy_environment" "test" {
  name     = "%[1]s"
  space_id = "%[2]s"
}
resource "octopusdeploy_kubernetes_agent_deployment_target" "test" {
  name         = "%[1]s"
  %[3]s
}`, f.name, space.ID, text)
	}
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{Config: config(space.ID, "is_disabled = true"), Check: f.saveID()},
			{
				ResourceName:      kubernetesAgentTargetAddress,
				ImportState:       true,
				ImportStateVerify: true,
				ImportStateVerifyIgnore: []string{
					"agent_version",
					"agent_tentacle_version",
					"agent_upgrade_status",
					"agent_helm_release_name",
					"agent_kubernetes_namespace",
					"default_namespace",
					"machine_policy_id",
					"space_id",
				},
				ImportStateIdFunc: func(s *terraform.State) (string, error) {
					return space.ID + ":" + s.RootModule().Resources[kubernetesAgentTargetAddress].Primary.ID, nil
				},
			},
			{Config: config(octoClient.GetSpaceID()), PlanOnly: true, ExpectError: regexp.MustCompile(`would\s+lose`)},
			{Config: config(space.ID, "is_disabled = true")},
		},
	})
}
