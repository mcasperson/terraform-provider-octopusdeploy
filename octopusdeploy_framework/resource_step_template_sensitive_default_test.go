package octopusdeploy_framework

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/actiontemplates"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

const stepTemplateSensitiveControl = `{ "Octopus.ControlType" = "Sensitive" }`

// TestAccOctopusStepTemplateSensitiveParameterWithVariableBinding covers issue #160: Octopus keeps a variable binding
// on a Sensitive parameter as plain text, so it has to be accepted in default_value.
func TestAccOctopusStepTemplateSensitiveParameterWithVariableBinding(t *testing.T) {
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	prefix := "octopusdeploy_step_template." + name
	var templateID string

	bindingConfig := func(binding string) string {
		return testStepTemplateSensitiveDefaultConfig(name, "", stepTemplateSensitiveControl, fmt.Sprintf(`default_value = "%s"`, binding))
	}

	resource.Test(t, resource.TestCase{
		CheckDestroy:             func(s *terraform.State) error { return testStepTemplateDestroy(s, name) },
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: bindingConfig("#{DefaultPasswordVariable}"),
				Check: resource.ComposeTestCheckFunc(
					testAccCaptureActionTemplateID(prefix, &templateID),
					resource.TestCheckResourceAttr(prefix, "parameters.0.default_value", "#{DefaultPasswordVariable}"),
					resource.TestCheckNoResourceAttr(prefix, "parameters.0.default_sensitive_value"),
					testStepTemplateHasPlainDefault(prefix, "#{DefaultPasswordVariable}"),
				),
			},
			{
				ResourceName:      prefix,
				ImportState:       true,
				ImportStateVerify: true,
				// Octopus doesn't return the step package
				ImportStateVerifyIgnore: []string{"step_package_id"},
			},
			{
				Config: bindingConfig("prefix-#{Other.Variable | ToUpper}"),
				Check:  testStepTemplateHasPlainDefault(prefix, "prefix-#{Other.Variable | ToUpper}"),
			},
			{
				// A secret set in the Octopus UI replaces the binding, and has to show up as a change
				PreConfig: func() { testSetStepTemplateDefault(t, templateID, core.NewPropertyValue("secret", true)) },
				Config:    bindingConfig("prefix-#{Other.Variable | ToUpper}"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(prefix, plancheck.ResourceActionUpdate)},
				},
				Check: testStepTemplateHasPlainDefault(prefix, "prefix-#{Other.Variable | ToUpper}"),
			},
		},
	})
}

// TestAccOctopusStepTemplateSensitiveParameterDefaultTransitions moves one parameter between every kind of default.
// The value the parameter had before must not survive in the plan or in Octopus.
func TestAccOctopusStepTemplateSensitiveParameterDefaultTransitions(t *testing.T) {
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	prefix := "octopusdeploy_step_template." + name
	var templateID string

	step := func(defaults string, checks ...resource.TestCheckFunc) resource.TestStep {
		return resource.TestStep{
			Config: testStepTemplateSensitiveDefaultConfig(name, "", stepTemplateSensitiveControl, defaults),
			Check:  resource.ComposeTestCheckFunc(checks...),
		}
	}
	emptySecret := `default_sensitive_value = ""`
	secret := `default_sensitive_value = "secret"`
	binding := `default_value = "#{Password}"`

	secretSetInOctopus := step(emptySecret, testStepTemplateHasPlainDefault(prefix, ""))
	secretSetInOctopus.PreConfig = func() { testSetStepTemplateDefault(t, templateID, core.NewPropertyValue("secret", true)) }

	resource.Test(t, resource.TestCase{
		CheckDestroy:             func(s *terraform.State) error { return testStepTemplateDestroy(s, name) },
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			step(emptySecret, testAccCaptureActionTemplateID(prefix, &templateID), testStepTemplateHasPlainDefault(prefix, "")),
			step(binding, testStepTemplateHasPlainDefault(prefix, "#{Password}")),
			step(secret, testStepTemplateHasSecretDefault(prefix), resource.TestCheckResourceAttr(prefix, "parameters.0.default_value", "")),
			step(binding, testStepTemplateHasPlainDefault(prefix, "#{Password}"), resource.TestCheckNoResourceAttr(prefix, "parameters.0.default_sensitive_value")),
			step(emptySecret, testStepTemplateHasPlainDefault(prefix, "")),
			step(secret, testStepTemplateHasSecretDefault(prefix)),
			step(emptySecret, testStepTemplateHasPlainDefault(prefix, "")),
			secretSetInOctopus,
			step(binding, testStepTemplateHasPlainDefault(prefix, "#{Password}")),
			step("", testStepTemplateHasPlainDefault(prefix, "")),
		},
	})
}

// TestAccOctopusStepTemplateSensitiveParameterUnknownValues covers values which aren't known until the apply, so
// validation can't check them while planning.
func TestAccOctopusStepTemplateSensitiveParameterUnknownValues(t *testing.T) {
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	prefix := "octopusdeploy_step_template." + name

	// A new terraform_data in each step, so that its output is unknown every time
	config := func(step int, displaySettings string, defaults string) string {
		values := fmt.Sprintf(`
			resource "terraform_data" "step_%d" {
				input = { binding = "#{Password}", secret = "secret", settings = %s }
			}`, step, stepTemplateSensitiveControl)
		reference := fmt.Sprintf("terraform_data.step_%d.output", step)
		expand := func(value string) string { return regexp.MustCompile(`OUTPUT`).ReplaceAllString(value, reference) }
		return testStepTemplateSensitiveDefaultConfig(name, values, expand(displaySettings), expand(defaults))
	}

	resource.Test(t, resource.TestCase{
		CheckDestroy:             func(s *terraform.State) error { return testStepTemplateDestroy(s, name) },
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: config(1, "OUTPUT.settings", `default_sensitive_value = "secret"`),
				Check:  testStepTemplateHasSecretDefault(prefix),
			},
			{
				Config: config(2, "OUTPUT.settings", `default_value = OUTPUT.binding`),
				Check:  testStepTemplateHasPlainDefault(prefix, "#{Password}"),
			},
			{
				Config:      config(3, stepTemplateSensitiveControl, `default_value = OUTPUT.secret`),
				ExpectError: regexp.MustCompile(`uses\s+'default_value'\s+instead\s+of\s+'default_sensitive_value'`),
			},
			{
				Config:      config(4, stepTemplateSensitiveControl, "default_value = OUTPUT.binding\ndefault_sensitive_value = OUTPUT.secret"),
				ExpectError: regexp.MustCompile(`sets\s+both\s+'default_value'\s+and\s+'default_sensitive_value'`),
			},
			{
				// The refused applies left the default alone
				Config: config(5, stepTemplateSensitiveControl, `default_value = "#{Password}"`),
				Check:  testStepTemplateHasPlainDefault(prefix, "#{Password}"),
			},
		},
	})
}

// TestAccOctopusStepTemplateKeepsValuesOctopusRewrites covers the values Octopus trims, and the empty properties it
// doesn't store.
func TestAccOctopusStepTemplateKeepsValuesOctopusRewrites(t *testing.T) {
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	prefix := "octopusdeploy_step_template." + name
	config := fmt.Sprintf(`
		resource "octopusdeploy_step_template" "%[1]s" {
			action_type     = "Octopus.Script"
			name            = " %[1]s "
			description     = <<-EOT
				A description
			EOT
			step_package_id = "Octopus.Script"
			packages        = []
			parameters = [{
				id               = "81c99ff9-36dc-4fc3-9f1c-879fe0ad7271"
				name             = " Password "
				label            = " A label "
				display_settings = %[2]s
				default_value    = " #{Password} "
			}]
			properties = {
				"Octopus.Action.EnabledFeatures"     = ""
				"Octopus.Action.Script.ScriptBody"   = "echo 'Hello World'"
				"Octopus.Action.Script.ScriptSource" = "Inline"
				"Octopus.Action.Script.Syntax"       = "Bash"
			}
		}`, name, stepTemplateSensitiveControl)

	resource.Test(t, resource.TestCase{
		CheckDestroy:             func(s *terraform.State) error { return testStepTemplateDestroy(s, name) },
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: config,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(prefix, "description", "A description\n"),
					resource.TestCheckResourceAttr(prefix, "parameters.0.name", " Password "),
					resource.TestCheckResourceAttr(prefix, "parameters.0.label", " A label "),
					resource.TestCheckResourceAttr(prefix, "properties.Octopus.Action.EnabledFeatures", ""),
					testStepTemplateHasPlainDefault(prefix, " #{Password} "),
				),
			},
		},
	})
}

// TestAccOctopusStepTemplateSensitiveBindingInTemplatedStep uses a step template with a bound Sensitive parameter in a
// deployment process, both with the default and with a value of the step's own.
func TestAccOctopusStepTemplateSensitiveBindingInTemplatedStep(t *testing.T) {
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	step := "octopusdeploy_process_templated_step." + name

	config := func(binding string, parameters string) string {
		return testStepTemplateSensitiveDefaultConfig(name, "", stepTemplateSensitiveControl, fmt.Sprintf(`default_value = "%s"`, binding)) + fmt.Sprintf(`
			data "octopusdeploy_lifecycles" "default" {
				partial_name = "Default Lifecycle"
				take         = 1
			}
			resource "octopusdeploy_project_group" "%[1]s" {
				name = "%[1]s"
			}
			resource "octopusdeploy_project" "%[1]s" {
				name             = "%[1]s"
				lifecycle_id     = data.octopusdeploy_lifecycles.default.lifecycles[0].id
				project_group_id = octopusdeploy_project_group.%[1]s.id
			}
			resource "octopusdeploy_process" "%[1]s" {
				project_id = octopusdeploy_project.%[1]s.id
			}
			resource "octopusdeploy_process_templated_step" "%[1]s" {
				process_id           = octopusdeploy_process.%[1]s.id
				name                 = "%[1]s"
				template_id          = octopusdeploy_step_template.%[1]s.id
				template_version     = octopusdeploy_step_template.%[1]s.version
				parameters           = { %[2]s }
				execution_properties = { "Octopus.Action.RunOnServer" = "True" }
			}`, name, parameters)
	}

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testAccProjectCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: config("#{Password}", ""),
				Check:  resource.TestCheckResourceAttr(step, "unmanaged_parameters.Password", "#{Password}"),
			},
			{
				Config: config("#{Changed}", ""),
				Check:  resource.TestCheckResourceAttr(step, "unmanaged_parameters.Password", "#{Changed}"),
			},
			{
				Config: config("#{Changed}", `Password = "#{Mine}"`),
				Check:  resource.TestCheckResourceAttr(step, "parameters.Password", "#{Mine}"),
			},
		},
	})
}

func testStepTemplateSensitiveDefaultConfig(name string, extra string, displaySettings string, defaults string) string {
	return fmt.Sprintf(`
		%[2]s
		resource "octopusdeploy_step_template" "%[1]s" {
			action_type     = "Octopus.Script"
			name            = "%[1]s"
			description     = ""
			step_package_id = "Octopus.Script"
			packages        = []
			parameters = [{
				id               = "81c99ff9-36dc-4fc3-9f1c-879fe0ad7271"
				name             = "Password"
				display_settings = %[3]s
				%[4]s
			}]
			properties = {
				"Octopus.Action.Script.ScriptBody"   = "echo 'Hello World'"
				"Octopus.Action.Script.ScriptSource" = "Inline"
				"Octopus.Action.Script.Syntax"       = "Bash"
			}
		}
	`, name, extra, displaySettings, defaults)
}

func testStepTemplateHasPlainDefault(resourceName string, expected string) resource.TestCheckFunc {
	return testStepTemplateDefault(resourceName, func(value *core.PropertyValue) error {
		if value == nil || value.IsSensitive || value.Value != expected {
			return fmt.Errorf("expected Octopus to hold the plain default %q, got %+v", expected, value)
		}
		return nil
	})
}

func testStepTemplateHasSecretDefault(resourceName string) resource.TestCheckFunc {
	return testStepTemplateDefault(resourceName, func(value *core.PropertyValue) error {
		if value == nil || !value.IsSensitive || !value.SensitiveValue.HasValue {
			return fmt.Errorf("expected Octopus to hold a secret default, got %+v", value)
		}
		return nil
	})
}

func testStepTemplateDefault(resourceName string, check func(value *core.PropertyValue) error) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		var id string
		if err := testAccCaptureActionTemplateID(resourceName, &id)(s); err != nil {
			return err
		}
		template, err := actiontemplates.GetByID(octoClient, octoClient.GetSpaceID(), id)
		if err != nil {
			return err
		}
		return check(template.Parameters[0].DefaultValue)
	}
}

func testSetStepTemplateDefault(t *testing.T, templateID string, value core.PropertyValue) {
	template, err := actiontemplates.GetByID(octoClient, octoClient.GetSpaceID(), templateID)
	if err != nil {
		t.Fatalf("read step template: %s", err)
	}
	template.Parameters[0].DefaultValue = &value
	if _, err := actiontemplates.Update(octoClient, template); err != nil {
		t.Fatalf("change step template outside Terraform: %s", err)
	}
}
