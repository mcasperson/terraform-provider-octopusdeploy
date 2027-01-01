package octopusdeploy_framework

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/deployments"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

const (
	templateChangeStep      = "octopusdeploy_process_templated_step.test"
	templateChangeChildStep = "octopusdeploy_process_templated_child_step.test"
)

var templateChangeSteps = []string{templateChangeStep, templateChangeChildStep}

// Both steps take the template version from the step template resource, so it is unknown while planning a change of the
// template. See https://github.com/OctopusDeploy/terraform-provider-octopusdeploy/issues/343
func TestAccProcessTemplatedStepsFollowTemplateChange(t *testing.T) {
	t.Parallel()
	config := templateChangeConfig{name: "tpl" + acctest.RandStringFromCharSet(8, acctest.CharSetAlpha), body: "echo 'one'", defaultValue: "first", parameters: `{ "P.Two" = "two" }`}

	script := config
	script.body = "echo 'two'"

	defaultValue := script
	defaultValue.defaultValue = "second"

	references := defaultValue
	references.packages = []string{"alpha"}
	references.gitDependencies = []string{"beta"}

	otherReferences := references
	otherReferences.packages = []string{"gamma", "alpha"}
	otherReferences.gitDependencies = []string{"delta"}

	// Everything at once, back to the first shape of the template
	everything := config

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testAccProjectCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{Config: config.build(), Check: config.check("0")},
			{
				Config: script.build(),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(templateChangeStep, plancheck.ResourceActionUpdate),
					plancheck.ExpectResourceAction(templateChangeChildStep, plancheck.ResourceActionUpdate),
					plancheck.ExpectUnknownValue(templateChangeStep, tfjsonpath.New("template_properties")),
					plancheck.ExpectUnknownValue(templateChangeChildStep, tfjsonpath.New("template_properties")),
					plancheck.ExpectUnknownValue(templateChangeStep, tfjsonpath.New("unmanaged_parameters")),
					plancheck.ExpectUnknownValue(templateChangeChildStep, tfjsonpath.New("unmanaged_parameters")),
				}},
				Check: script.check("1"),
			},
			{Config: defaultValue.build(), Check: defaultValue.check("2")},
			{Config: references.build(), Check: references.check("3")},
			{Config: otherReferences.build(), Check: otherReferences.check("4")},
			{Config: everything.build(), Check: everything.check("5")},
		},
	})
}

// A known version is planned with the values of that version, including its packages and git dependencies.
func TestAccProcessTemplatedStepsMoveBetweenPinnedVersions(t *testing.T) {
	t.Parallel()
	first := templateChangeConfig{name: "tpl" + acctest.RandStringFromCharSet(8, acctest.CharSetAlpha), body: "echo 'one'", defaultValue: "first", version: "0"}

	// The steps stay on the first version while the template moves on
	second := first
	second.body = "echo 'two'"
	second.packages = []string{"alpha"}
	second.gitDependencies = []string{"beta"}

	upgraded := second
	upgraded.version = "1"

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testAccProjectCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{Config: first.build(), Check: first.check("0")},
			{
				Config: second.build(),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(templateChangeStep, plancheck.ResourceActionNoop),
					plancheck.ExpectResourceAction(templateChangeChildStep, plancheck.ResourceActionNoop),
				}},
				Check: first.check("0"),
			},
			{Config: upgraded.build(), Check: upgraded.check("1")},
			{Config: second.build(), Check: first.check("0")},
		},
	})
}

// Octopus doesn't store a property without a value, which must not look like a vanished parameter.
func TestAccProcessTemplatedStepsKeepEmptyValues(t *testing.T) {
	t.Parallel()
	config := templateChangeConfig{name: "tpl" + acctest.RandStringFromCharSet(8, acctest.CharSetAlpha), body: "echo 'one'", defaultValue: "first", parameters: `{ "P.One" = "", "P.Two" = "" }`, executionProperty: `""`}

	filled := config
	filled.parameters = `{ "P.One" = "a", "P.Two" = "b" }`
	filled.executionProperty = `"c"`

	null := config
	null.body = "echo 'two'"
	null.parameters = `{ "P.One" = null, "P.Two" = "" }`
	null.executionProperty = "null"

	check := func(attribute string, value string) resource.TestCheckFunc {
		return resource.ComposeAggregateTestCheckFunc(
			resource.TestCheckResourceAttr(templateChangeStep, attribute, value),
			resource.TestCheckResourceAttr(templateChangeChildStep, attribute, value),
		)
	}

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testAccProjectCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: config.build(),
				Check: resource.ComposeAggregateTestCheckFunc(
					check("parameters.P.One", ""), check("parameters.P.Two", ""), check("execution_properties.My.Property", ""),
					check("unmanaged_parameters.%", "0"), testCheckTemplatedActionProperty("P.One", ""),
				),
			},
			{
				Config: filled.build(),
				Check: resource.ComposeAggregateTestCheckFunc(
					check("parameters.P.One", "a"), check("parameters.P.Two", "b"), check("execution_properties.My.Property", "c"),
					testCheckTemplatedActionProperty("P.One", "a"),
				),
			},
			{Config: null.build(), Check: testCheckTemplatedActionProperty("P.One", "")},
			{Config: config.build(), Check: resource.ComposeAggregateTestCheckFunc(check("parameters.P.One", ""), testCheckTemplatedActionProperty("P.One", ""))},
		},
	})
}

// The whole map is unknown while planning when it is the output of a resource that changes in the same apply.
func TestAccProcessTemplatedStepsWithUnknownMaps(t *testing.T) {
	t.Parallel()
	config := templateChangeConfig{name: "tpl" + acctest.RandStringFromCharSet(8, acctest.CharSetAlpha), body: "echo 'one'", defaultValue: "first", parameters: `{ "P.Two" = "two" }`, executionProperty: `"a"`, computedMaps: true}

	changed := config
	changed.parameters = `{ "P.One" = "one" }`
	changed.executionProperty = `"b"`

	withTemplate := config
	withTemplate.body = "echo 'two'"

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testAccProjectCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{Config: config.build(), Check: config.check("0")},
			{Config: changed.build(), Check: testCheckTemplatedActionProperty("P.One", "one")},
			{Config: withTemplate.build(), Check: withTemplate.check("1")},
		},
	})
}

// A parameter the template doesn't have is refused before anything is written to the process.
func TestAccProcessTemplatedStepsRejectUnknownParameter(t *testing.T) {
	t.Parallel()
	config := templateChangeConfig{name: "tpl" + acctest.RandStringFromCharSet(8, acctest.CharSetAlpha), body: "echo 'one'", defaultValue: "first"}

	invalid := config
	invalid.parameters = `{ "p.one" = "wrong case" }`

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testAccProjectCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{Config: invalid.build(), ExpectError: regexp.MustCompile("Unknown step template parameter")},
			{Config: config.build(), Check: config.check("0")},
			{Config: invalid.build(), PlanOnly: true, ExpectError: regexp.MustCompile("Unknown step template parameter")},
			{Config: config.build(), Check: config.check("0")},
		},
	})
}

type templateChangeConfig struct {
	name              string
	body              string
	defaultValue      string
	packages          []string
	gitDependencies   []string
	version           string // Follows the template when empty
	parameters        string
	executionProperty string
	computedMaps      bool
}

func (c templateChangeConfig) build() string {
	version := c.version
	if version == "" {
		version = "octopusdeploy_step_template.test.version"
	}

	parameters := c.parameters
	if parameters == "" {
		parameters = "{}"
	}

	executionProperties := `{ "Octopus.Action.RunOnServer" = "True" }`
	if c.executionProperty != "" {
		executionProperties = fmt.Sprintf(`{ "Octopus.Action.RunOnServer" = "True", "My.Property" = %s }`, c.executionProperty)
	}

	computed := ""
	if c.computedMaps {
		computed = fmt.Sprintf(`
			resource "terraform_data" "parameters" {
			  input = %s
			}

			resource "terraform_data" "properties" {
			  input = %s
			}`, parameters, executionProperties)
		parameters = "terraform_data.parameters.output"
		executionProperties = "terraform_data.properties.output"
	}

	var templatePackages []string
	for _, name := range c.packages {
		templatePackages = append(templatePackages, fmt.Sprintf(`{
			name                 = "%[1]s"
			package_id           = "%[1]s"
			feed_id              = data.octopusdeploy_feeds.built_in.feeds[0].id
			acquisition_location = "Server"
			properties           = { extract = "True", purpose = "", selection_mode = "immediate" }
		}`, name))
	}

	var templateDependencies []string
	for _, name := range c.gitDependencies {
		templateDependencies = append(templateDependencies, fmt.Sprintf(`{
			name                = "%[1]s"
			repository_uri      = "https://example.com/%[1]s.git"
			default_branch      = "main"
			git_credential_type = "Anonymous"
		}`, name))
	}

	return fmt.Sprintf(`
		data "octopusdeploy_lifecycles" "default" {
		  partial_name = "Default Lifecycle"
		  take         = 1
		}

		data "octopusdeploy_feeds" "built_in" {
		  feed_type = "BuiltIn"
		  take      = 1
		}

		resource "octopusdeploy_step_template" "test" {
		  name             = "%[1]s"
		  action_type      = "Octopus.Script"
		  step_package_id  = "Octopus.Script"
		  packages         = [%[4]s]
		  git_dependencies = [%[5]s]
		  parameters = [
			{
			  id               = "10001000-0000-0000-0000-100010003431"
			  name             = "P.One"
			  default_value    = "%[3]s"
			  display_settings = { "Octopus.ControlType" = "SingleLineText" }
			},
			{
			  id               = "10001000-0000-0000-0000-100010003432"
			  name             = "P.Two"
			  display_settings = { "Octopus.ControlType" = "SingleLineText" }
			},
		  ]
		  properties = {
			"Octopus.Action.Script.ScriptBody"   = "%[2]s"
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

		%[9]s

		resource "octopusdeploy_process_templated_step" "test" {
		  process_id           = octopusdeploy_process.test.id
		  name                 = "templated"
		  template_id          = octopusdeploy_step_template.test.id
		  template_version     = %[6]s
		  properties           = { "Octopus.Action.TargetRoles" = "role-one" }
		  parameters           = %[7]s
		  execution_properties = %[8]s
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
		  template_version     = %[6]s
		  parameters           = %[7]s
		  execution_properties = %[8]s
		}
		`,
		c.name,
		c.body,
		c.defaultValue,
		strings.Join(templatePackages, ","),
		strings.Join(templateDependencies, ","),
		version,
		parameters,
		executionProperties,
		computed,
	)
}

// check verifies that the state of both steps, and what Octopus holds, came from this shape of the template
func (c templateChangeConfig) check(version string) resource.TestCheckFunc {
	checks := []resource.TestCheckFunc{
		testCheckTemplatedActions(func(action *deployments.DeploymentAction) error {
			if len(action.Packages) != len(c.packages) || len(action.GitDependencies) != len(c.gitDependencies) {
				return fmt.Errorf("expected %d packages and %d git dependencies, got %d and %d", len(c.packages), len(c.gitDependencies), len(action.Packages), len(action.GitDependencies))
			}
			return expectActionProperties(action, map[string]string{
				"Octopus.Action.Template.Version":  version,
				"Octopus.Action.Script.ScriptBody": c.body,
				"P.One":                            c.defaultValue,
			})
		}),
	}

	for _, step := range templateChangeSteps {
		checks = append(checks,
			resource.TestCheckResourceAttr(step, "type", "Octopus.Script"),
			resource.TestCheckResourceAttr(step, "template_version", version),
			resource.TestCheckResourceAttr(step, "template_properties.Octopus.Action.Script.ScriptBody", c.body),
			resource.TestCheckResourceAttr(step, "unmanaged_parameters.P.One", c.defaultValue),
			resource.TestCheckResourceAttr(step, "packages.%", fmt.Sprint(len(c.packages))),
			resource.TestCheckResourceAttr(step, "git_dependencies.%", fmt.Sprint(len(c.gitDependencies))),
		)
		for _, name := range c.packages {
			checks = append(checks, resource.TestCheckResourceAttr(step, fmt.Sprintf("packages.%s.package_id", name), name))
		}
		for _, name := range c.gitDependencies {
			checks = append(checks, resource.TestCheckResourceAttr(step, fmt.Sprintf("git_dependencies.%s.repository_uri", name), fmt.Sprintf("https://example.com/%s.git", name)))
		}
	}

	return resource.ComposeAggregateTestCheckFunc(checks...)
}

func testCheckTemplatedActionProperty(name string, expected string) resource.TestCheckFunc {
	return testCheckTemplatedActions(func(action *deployments.DeploymentAction) error {
		return expectActionProperties(action, map[string]string{name: expected})
	})
}

func expectActionProperties(action *deployments.DeploymentAction, expected map[string]string) error {
	for name, value := range expected {
		if actual := action.Properties[name].Value; actual != value {
			return fmt.Errorf("expected property %q to be %q, got %q", name, value, actual)
		}
	}
	return nil
}

// testCheckTemplatedActions runs the check on the actions of both steps as Octopus holds them. Use it once per test step:
// every call loads the process again, and the test client doesn't wait when Octopus limits the request rate.
func testCheckTemplatedActions(check func(action *deployments.DeploymentAction) error) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		process, diags := loadProcessWrapperByProcessId(octoClient, "", s.RootModule().Resources["octopusdeploy_process.test"].Primary.ID)
		if diags.HasError() {
			return fmt.Errorf("unable to load process: %v", diags)
		}

		step, exists := process.FindStepByID(s.RootModule().Resources[templateChangeStep].Primary.ID)
		if !exists {
			return fmt.Errorf("templated step isn't in the process")
		}
		if err := check(step.Actions[0]); err != nil {
			return fmt.Errorf("templated step: %w", err)
		}

		child := s.RootModule().Resources[templateChangeChildStep].Primary
		parent, exists := process.FindStepByID(child.Attributes["parent_id"])
		if !exists {
			return fmt.Errorf("parent step isn't in the process")
		}
		action, exists := findActionFromProcessStepByID(parent, child.ID)
		if !exists {
			return fmt.Errorf("templated child step isn't in the process")
		}
		if err := check(action); err != nil {
			return fmt.Errorf("templated child step: %w", err)
		}

		return nil
	}
}
