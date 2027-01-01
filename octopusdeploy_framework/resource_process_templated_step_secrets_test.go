package octopusdeploy_framework

import (
	"fmt"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/actiontemplates"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/deployments"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
	"github.com/stretchr/testify/assert"
)

const encrypted = "(encrypted)"

func TestReadConfiguredParameter(t *testing.T) {
	secret := actiontemplates.ActionTemplateParameter{DisplaySettings: map[string]string{"Octopus.ControlType": "Sensitive"}}
	secretWithDefault := secret
	secretWithDefault.DefaultValue = &core.PropertyValue{IsSensitive: true, SensitiveValue: &core.SensitiveValue{HasValue: true}}
	text := actiontemplates.ActionTemplateParameter{DisplaySettings: map[string]string{"Octopus.ControlType": "SingleLineText"}}

	plain := core.NewPropertyValue("a", false)
	binding := core.NewPropertyValue("#{B}", false)
	held := core.PropertyValue{IsSensitive: true, SensitiveValue: &core.SensitiveValue{HasValue: true}}
	empty := core.PropertyValue{IsSensitive: true, SensitiveValue: &core.SensitiveValue{}}

	for name, test := range map[string]struct {
		parameter  actiontemplates.ActionTemplateParameter
		stored     core.PropertyValue
		configured types.String
		expected   types.String
		inSync     bool
	}{
		"text":                               {text, plain, types.StringValue("b"), types.StringValue("a"), true},
		"text held as a secret":              {text, held, types.StringValue("b"), types.StringValue(""), true},
		"secret":                             {secret, held, types.StringValue("a"), types.StringValue("a"), true},
		"secret held as plain text":          {secret, plain, types.StringValue("a"), types.StringValue("a"), false},
		"secret replaced by a binding":       {secret, binding, types.StringValue("a"), types.StringValue("#{B}"), true},
		"secret without a value":             {secret, empty, types.StringValue("a"), types.StringValue("a"), false},
		"secret without anything":            {secret, core.PropertyValue{IsSensitive: true}, types.StringValue("a"), types.StringValue("a"), false},
		"empty secret set outside Terraform": {secret, held, types.StringValue(""), types.StringValue(""), false},
		"empty secret with a default":        {secretWithDefault, held, types.StringValue(""), types.StringValue(""), true},
		"null secret with a default":         {secretWithDefault, held, types.StringNull(), types.StringNull(), true},
		"binding":                            {secret, binding, types.StringValue("#{A}"), types.StringValue("#{B}"), true},
		"binding replaced by a secret":       {secret, held, types.StringValue("#{A}"), types.StringValue(""), false},
	} {
		t.Run(name, func(t *testing.T) {
			actual, inSync := readConfiguredParameter(test.parameter, test.stored, test.configured)
			assert.Equal(t, test.expected, actual)
			assert.Equal(t, test.inSync, inSync)
		})
	}
}

func TestUnmanagedParameterValueHidesSecrets(t *testing.T) {
	secret := actiontemplates.ActionTemplateParameter{DisplaySettings: map[string]string{"Octopus.ControlType": "Sensitive"}}

	assert.Equal(t, types.StringValue(""), unmanagedParameterValue(secret, core.NewPropertyValue("a", false)))
	assert.Equal(t, types.StringValue("#{A}"), unmanagedParameterValue(secret, core.NewPropertyValue("#{A}", false)))
	assert.Equal(t, types.StringValue("a"), unmanagedParameterValue(actiontemplates.ActionTemplateParameter{}, core.NewPropertyValue("a", false)))
}

// See https://github.com/OctopusDeploy/terraform-provider-octopusdeploy/issues/273
func TestAccProcessTemplatedStepsEncryptSecrets(t *testing.T) {
	t.Parallel()
	config := templatedSecretsConfig{name: "sec" + acctest.RandStringFromCharSet(8, acctest.CharSetAlpha), controlType: "Sensitive"}
	with := func(parameters string) templatedSecretsConfig {
		changed := config
		changed.parameters = parameters
		return changed
	}

	both := with(`{ "Token" = "one", "WithDefault" = "two", "Plain" = "three" }`)
	bothStored := map[string]string{"Token": encrypted, "WithDefault": encrypted, "Plain": "three"}

	unknown := both
	unknown.computed = true

	masked := []plancheck.PlanCheck{
		plancheck.ExpectSensitiveValue(templateChangeStep, tfjsonpath.New("parameters")),
		plancheck.ExpectSensitiveValue(templateChangeChildStep, tfjsonpath.New("parameters")),
	}
	updated := []plancheck.PlanCheck{
		plancheck.ExpectResourceAction(templateChangeStep, plancheck.ResourceActionUpdate),
		plancheck.ExpectResourceAction(templateChangeChildStep, plancheck.ResourceActionUpdate),
	}

	var processID string

	// Every step ends with an empty plan
	resource.Test(t, resource.TestCase{
		CheckDestroy:             testAccProjectCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config:           both.build(),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: masked},
				Check: resource.ComposeAggregateTestCheckFunc(
					testCheckTemplatedSecrets(bothStored),
					resource.TestCheckResourceAttr(templateChangeStep, "parameters.Token", "one"),
					resource.TestCheckResourceAttr(templateChangeChildStep, "parameters.Token", "one"),
					func(s *terraform.State) error {
						processID = s.RootModule().Resources["octopusdeploy_process.test"].Primary.ID
						return nil
					},
				),
			},
			{
				// What earlier versions of the provider left behind
				PreConfig: func() {
					changeTemplatedSecret(t, processID, "Token", core.NewPropertyValue("one", false))
				},
				Config:           both.build(),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: updated},
				Check:            testCheckTemplatedSecrets(bothStored),
			},
			{
				// Removed outside Terraform
				PreConfig: func() {
					changeTemplatedSecret(t, processID, "Token", core.NewPropertyValue("", true))
				},
				Config:           both.build(),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: updated},
				Check:            testCheckTemplatedSecrets(bothStored),
			},
			{
				Config: with(`{ "Token" = "", "WithDefault" = "" }`).build(),
				Check:  testCheckTemplatedSecrets(map[string]string{"Token": "", "WithDefault": encrypted, "Plain": ""}),
			},
			{
				// Set outside Terraform
				PreConfig: func() {
					changeTemplatedSecret(t, processID, "Token", core.NewPropertyValue("other", true))
				},
				Config:           with(`{ "Token" = "", "WithDefault" = "" }`).build(),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: updated},
				Check:            testCheckTemplatedSecrets(map[string]string{"Token": "", "WithDefault": encrypted}),
			},
			{
				Config: with(`{ "Token" = "#{A}", "WithDefault" = "a-#{B}" }`).build(),
				Check:  testCheckTemplatedSecrets(map[string]string{"Token": "#{A}", "WithDefault": "a-#{B}"}),
			},
			{Config: unknown.build(), Check: testCheckTemplatedSecrets(bothStored)},
			{
				Config: with(`{ "Token" = null }`).build(),
				Check: resource.ComposeAggregateTestCheckFunc(
					testCheckTemplatedSecrets(map[string]string{"Token": "", "WithDefault": encrypted}),
					resource.TestCheckResourceAttr(templateChangeStep, "unmanaged_parameters.WithDefault", ""),
					resource.TestCheckResourceAttr(templateChangeChildStep, "unmanaged_parameters.WithDefault", ""),
				),
			},
			{
				ResourceName:            templateChangeStep,
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"parameters.%", "parameters.Token", "unmanaged_parameters"},
				ImportStateIdFunc: func(s *terraform.State) (string, error) {
					return processID + ":" + s.RootModule().Resources[templateChangeStep].Primary.ID, nil
				},
			},
		},
	})
}

// A parameter that becomes sensitive in a new version of the template is encrypted by the update to that version.
func TestAccProcessTemplatedStepsFollowControlType(t *testing.T) {
	t.Parallel()
	text := templatedSecretsConfig{name: "sec" + acctest.RandStringFromCharSet(8, acctest.CharSetAlpha), controlType: "SingleLineText", parameters: `{ "Token" = "one" }`}
	secret := text
	secret.controlType = "Sensitive"

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testAccProjectCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{Config: text.build(), Check: testCheckTemplatedSecrets(map[string]string{"Token": "one"})},
			{Config: secret.build(), Check: testCheckTemplatedSecrets(map[string]string{"Token": encrypted})},
			{Config: text.build(), Check: testCheckTemplatedSecrets(map[string]string{"Token": "one"})},
		},
	})
}

type templatedSecretsConfig struct {
	name        string
	controlType string
	parameters  string
	computed    bool
}

func (c templatedSecretsConfig) build() string {
	computed, parameters := "", c.parameters
	if c.computed {
		computed = fmt.Sprintf(`resource "terraform_data" "parameters" { input = %s }`, parameters)
		parameters = "terraform_data.parameters.output"
	}

	return fmt.Sprintf(`
		data "octopusdeploy_lifecycles" "default" {
		  partial_name = "Default Lifecycle"
		  take         = 1
		}

		resource "octopusdeploy_step_template" "test" {
		  name            = "%[1]s"
		  action_type     = "Octopus.Script"
		  step_package_id = "Octopus.Script"
		  packages        = []
		  parameters = [
			{
			  id               = "10001000-0000-0000-0000-100010003431"
			  name             = "Token"
			  display_settings = { "Octopus.ControlType" = "%[2]s" }
			},
			{
			  id                      = "10001000-0000-0000-0000-100010003432"
			  name                    = "WithDefault"
			  default_sensitive_value = "default"
			  display_settings        = { "Octopus.ControlType" = "Sensitive" }
			},
			{
			  id               = "10001000-0000-0000-0000-100010003433"
			  name             = "Plain"
			  display_settings = { "Octopus.ControlType" = "SingleLineText" }
			},
		  ]
		  properties = {
			"Octopus.Action.Script.ScriptBody"   = "echo 'test'"
			"Octopus.Action.Script.ScriptSource" = "Inline"
			"Octopus.Action.Script.Syntax"       = "Bash"
		  }
		}

		resource "octopusdeploy_project_group" "test" {
		  name = "%[1]s"
		}

		resource "octopusdeploy_project" "test" {
		  name             = "%[1]s"
		  project_group_id = octopusdeploy_project_group.test.id
		  lifecycle_id     = data.octopusdeploy_lifecycles.default.lifecycles[0].id
		}

		resource "octopusdeploy_process" "test" {
		  project_id = octopusdeploy_project.test.id
		}

		%[3]s

		resource "octopusdeploy_process_templated_step" "test" {
		  process_id           = octopusdeploy_process.test.id
		  name                 = "templated"
		  template_id          = octopusdeploy_step_template.test.id
		  template_version     = octopusdeploy_step_template.test.version
		  properties           = { "Octopus.Action.TargetRoles" = "role-one" }
		  parameters           = %[4]s
		  execution_properties = { "Octopus.Action.RunOnServer" = "True" }
		}

		resource "octopusdeploy_process_step" "parent" {
		  process_id = octopusdeploy_process.test.id
		  name       = "parent"
		  type       = "Octopus.Script"
		  properties = { "Octopus.Action.TargetRoles" = "role-one" }
		  execution_properties = {
			"Octopus.Action.Script.ScriptBody"   = "echo 'parent'"
			"Octopus.Action.Script.ScriptSource" = "Inline"
			"Octopus.Action.Script.Syntax"       = "Bash"
		  }
		}

		resource "octopusdeploy_process_templated_child_step" "test" {
		  process_id           = octopusdeploy_process.test.id
		  parent_id            = octopusdeploy_process_step.parent.id
		  name                 = "templated child"
		  template_id          = octopusdeploy_step_template.test.id
		  template_version     = octopusdeploy_step_template.test.version
		  parameters           = %[4]s
		  execution_properties = { "Octopus.Action.RunOnServer" = "True" }
		}
		`, c.name, c.controlType, computed, parameters)
}

func testCheckTemplatedSecrets(expected map[string]string) resource.TestCheckFunc {
	return testCheckTemplatedActions(func(action *deployments.DeploymentAction) error {
		for name, value := range expected {
			property := action.Properties[name]
			actual := property.Value
			if property.IsSensitive && property.SensitiveValue.HasValue {
				actual = encrypted
			}
			if actual != value {
				return fmt.Errorf("expected parameter %q to be %q, got %q", name, value, actual)
			}
		}
		return nil
	})
}

// changeTemplatedSecret changes a parameter of both templated steps without Terraform.
func changeTemplatedSecret(t *testing.T, processID string, name string, value core.PropertyValue) {
	t.Helper()

	process, diags := loadProcessWrapperByProcessId(octoClient, "", processID)
	if diags.HasError() {
		t.Fatalf("unable to load process: %v", diags)
	}
	for _, step := range process.GetSteps() {
		for _, action := range step.Actions {
			if _, templated := action.Properties["Octopus.Action.Template.Id"]; templated {
				action.Properties[name] = value
			}
		}
	}
	if _, err := process.Update(octoClient); err != nil {
		t.Fatalf("unable to update process: %v", err)
	}
}
