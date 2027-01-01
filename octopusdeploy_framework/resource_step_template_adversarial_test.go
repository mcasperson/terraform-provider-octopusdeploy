package octopusdeploy_framework

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

func testStepTemplateAdversarialConfig(localName, actionType, parameters, gitDependencies string) string {
	return fmt.Sprintf(`
		resource "octopusdeploy_step_template" "%s" {
			action_type = "%s"
			name        = "%s"
			description = "adversarial"
			packages    = []
			parameters  = [%s]
			%s
			properties = {
				"Octopus.Action.Script.ScriptBody"   = "echo hi"
				"Octopus.Action.Script.ScriptSource" = "Inline"
				"Octopus.Action.Script.Syntax"       = "Bash"
			}
		}
	`, localName, actionType, "Adv-"+localName, parameters, gitDependencies)
}

func testStepTemplateParameter(id, name string) string {
	return fmt.Sprintf(`{
		id               = "%s"
		name             = "%s"
		label            = "label"
		help_text        = ""
		display_settings = { "Octopus.ControlType" = "SingleLineText" }
		default_value    = "value"
	}`, id, name)
}

// TestAccOctopusStepTemplateAdversarialActionTypeReplace: Octopus silently ignores an
// action_type sent on update, so changing it must replace the template, not update in place.
func TestAccOctopusStepTemplateAdversarialActionTypeReplace(t *testing.T) {
	t.Parallel()
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	prefix := "octopusdeploy_step_template." + localName

	resource.Test(t, resource.TestCase{
		CheckDestroy:             func(s *terraform.State) error { return testStepTemplateDestroy(s, localName) },
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{Config: testStepTemplateAdversarialConfig(localName, "Octopus.Script", "", "")},
			{
				Config: testStepTemplateAdversarialConfig(localName, "Octopus.Script", "", ""),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(prefix, plancheck.ResourceActionNoop)},
				},
			},
			{
				Config: testStepTemplateAdversarialConfig(localName, "Octopus.CustomScript", "", ""),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(prefix, plancheck.ResourceActionReplace)},
				},
				Check: resource.TestCheckResourceAttr(prefix, "action_type", "Octopus.CustomScript"),
			},
		},
	})
}

// TestAccOctopusStepTemplateAdversarialPlanErrors: values Octopus rejects on write are
// refused at plan, before anything is sent.
func TestAccOctopusStepTemplateAdversarialPlanErrors(t *testing.T) {
	t.Parallel()
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)

	dupName := testStepTemplateParameter("11111111-1111-1111-1111-111111111111", "Same") + "," +
		testStepTemplateParameter("22222222-2222-2222-2222-222222222222", "Same")
	dupID := testStepTemplateParameter("11111111-1111-1111-1111-111111111111", "First") + "," +
		testStepTemplateParameter("11111111-1111-1111-1111-111111111111", "Second")
	noControl := `{
		id               = "11111111-1111-1111-1111-111111111111"
		name             = "NoControl"
		label            = "label"
		help_text        = ""
		display_settings = {}
		default_value    = "value"
	}`
	badGit := `git_dependencies = [{
		name                = "g"
		repository_uri      = "https://example.invalid/repo.git"
		default_branch      = "main"
		git_credential_type = "BogusType"
	}]`

	for _, test := range []struct {
		name    string
		config  string
		message *regexp.Regexp
	}{
		{"duplicate parameter name", testStepTemplateAdversarialConfig(localName, "Octopus.Script", dupName, ""), regexp.MustCompile("Parameter name 'Same' is already used")},
		{"duplicate parameter id", testStepTemplateAdversarialConfig(localName, "Octopus.Script", dupID, ""), regexp.MustCompile("repeats parameter ID")},
		{"missing control type", testStepTemplateAdversarialConfig(localName, "Octopus.Script", noControl, ""), regexp.MustCompile("no 'Octopus.ControlType'")},
		{"bad git credential type", testStepTemplateAdversarialConfig(localName, "Octopus.Script", "", badGit), regexp.MustCompile("git_credential_type")},
	} {
		t.Run(test.name, func(t *testing.T) {
			resource.Test(t, resource.TestCase{
				PreCheck:                 func() { TestAccPreCheck(t) },
				ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
				Steps: []resource.TestStep{{
					Config:      test.config,
					ExpectError: test.message,
				}},
			})
		})
	}
}

// TestAccOctopusStepTemplateAdversarialImportWithSpace: importing with a <space-id>:<id>
// identifier records the space, and a subsequent apply is a no-op.
func TestAccOctopusStepTemplateAdversarialImportWithSpace(t *testing.T) {
	t.Parallel()
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	prefix := "octopusdeploy_step_template." + localName
	var templateID string

	resource.Test(t, resource.TestCase{
		CheckDestroy:             func(s *terraform.State) error { return testStepTemplateDestroy(s, localName) },
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testStepTemplateAdversarialConfig(localName, "Octopus.Script", "", ""),
				Check:  testAccCaptureActionTemplateID(prefix, &templateID),
			},
			{
				ResourceName: prefix,
				ImportStateIdFunc: func(s *terraform.State) (string, error) {
					return octoClient.GetSpaceID() + ":" + templateID, nil
				},
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config: testStepTemplateAdversarialConfig(localName, "Octopus.Script", "", ""),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(prefix, plancheck.ResourceActionNoop)},
				},
			},
		},
	})
}
