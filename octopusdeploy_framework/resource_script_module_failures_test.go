package octopusdeploy_framework

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/client"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/libraryvariablesets"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/newclient"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/scriptmodules"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/variables"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/require"
)

const scriptModuleAddress = "octopusdeploy_script_module.test"

func scriptModuleConfig(label, name, body, extra string) string {
	return fmt.Sprintf(`
resource "octopusdeploy_script_module" %q {
  name = %q
  %s
  script {
    body   = %q
    syntax = "PowerShell"
  }
}
`, label, name, extra, body)
}

func scriptModuleTestName() string {
	return "gh341-" + acctest.RandStringFromCharSet(10, acctest.CharSetAlpha)
}

func runScriptModuleTest(t *testing.T, steps ...resource.TestStep) {
	t.Helper()
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy: func(s *terraform.State) error {
			for _, rs := range s.RootModule().Resources {
				if rs.Type != "octopusdeploy_script_module" {
					continue
				}
				if _, err := scriptmodules.GetByID(octoClient, rs.Primary.Attributes["space_id"], rs.Primary.ID); err == nil {
					return fmt.Errorf("script module %s still exists", rs.Primary.ID)
				}
			}
			return nil
		},
		Steps: steps,
	})
}

func expectScriptModuleAction(action plancheck.ResourceActionType, more ...plancheck.PlanCheck) resource.ConfigPlanChecks {
	return resource.ConfigPlanChecks{PreApply: append([]plancheck.PlanCheck{plancheck.ExpectResourceAction(scriptModuleAddress, action)}, more...)}
}

// checkStoredScript compares what Octopus holds, not what the state says.
func checkStoredScript(name, body string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		attributes := s.RootModule().Resources[scriptModuleAddress].Primary
		module, err := scriptmodules.GetByID(octoClient, attributes.Attributes["space_id"], attributes.ID)
		if err != nil {
			return err
		}
		if module.Name != name || module.ScriptBody != body || module.Syntax != "PowerShell" {
			return fmt.Errorf("expected %q with the script %q, got %+v", name, body, module)
		}
		set, err := variables.GetAll(octoClient, module.SpaceID, module.ID)
		if err != nil {
			return err
		}
		body := findScriptVariable(set.Variables, scriptModuleBodyPrefix)
		if body == nil || body.Name != scriptModuleBodyPrefix+name+"]" || body.Value != module.ScriptBody {
			return fmt.Errorf("the script of %q is not stored in the two variables Octopus expects", name)
		}
		return nil
	}
}

// Issue #341: a name that is taken crashed the provider.
func TestAccScriptModuleDuplicateName(t *testing.T) {
	t.Parallel()
	name := scriptModuleTestName()
	const taken = `script\s+module\s+with\s+this\s+name\s+already\s+exists`
	first := scriptModuleConfig("test", name, "Write-Host 'a'", "")
	dependsOn := "depends_on = [octopusdeploy_script_module.test]"
	stillThere := func(s *terraform.State) error {
		if s.RootModule().Resources["octopusdeploy_script_module.second"].Primary.ID == "" {
			return fmt.Errorf("the second module has no ID")
		}
		return checkStoredScript(name, "Write-Host 'a'")(s)
	}

	runScriptModuleTest(t,
		resource.TestStep{
			Config:      first + scriptModuleConfig("second", name, "Write-Host 'b'", dependsOn),
			ExpectError: regexp.MustCompile(taken),
		},
		resource.TestStep{
			Config: first + scriptModuleConfig("second", name+" 2", "Write-Host 'b'", dependsOn),
			Check:  stillThere,
		},
		// Octopus ignores the case and the surrounding white space of a name
		resource.TestStep{
			Config:      first + scriptModuleConfig("second", " GH341"+name[5:]+" ", "Write-Host 'b'", dependsOn),
			ExpectError: regexp.MustCompile(taken),
		},
		resource.TestStep{
			Config: first + scriptModuleConfig("second", name+" 2", "Write-Host 'b'", dependsOn),
			ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
				plancheck.ExpectEmptyPlan(),
			}},
			Check: stillThere,
		},
	)
}

func TestAccScriptModuleKeepsWhatIsConfigured(t *testing.T) {
	t.Parallel()
	name := scriptModuleTestName()
	bracketed := name + "].Language[x"
	setID := func(id string) string { return fmt.Sprintf("variable_set_id = %q", id) }
	invalid := regexp.MustCompile(`Invalid\s+variable_set_id`)

	runScriptModuleTest(t,
		// Octopus assigns the variable set. Nothing may be created before this is refused.
		resource.TestStep{Config: scriptModuleConfig("test", name, "a", setID("variableset-other")), ExpectError: invalid},
		resource.TestStep{
			Config: "resource \"terraform_data\" \"late\" {\n  input = \"variableset-other\"\n}\n" +
				scriptModuleConfig("test", name, "a", "variable_set_id = terraform_data.late.output"),
			ExpectError: invalid,
		},
		resource.TestStep{
			Config: scriptModuleConfig("test", "  "+name+" ", "a", `description = "  padded\n"`),
			Check:  checkStoredScript(name, "a"),
		},
		// The name of a module is part of the names of its variables
		resource.TestStep{
			Config:           scriptModuleConfig("test", bracketed, "a", ""),
			ConfigPlanChecks: expectScriptModuleAction(plancheck.ResourceActionUpdate),
			Check:            checkStoredScript(bracketed, "a"),
		},
		resource.TestStep{
			Config: scriptModuleConfig("test", bracketed, "changed", ""),
			Check:  checkStoredScript(bracketed, "changed"),
		},
		resource.TestStep{
			Config: scriptModuleConfig("test", bracketed, "", ""),
			Check:  checkStoredScript(bracketed, ""),
		},
		resource.TestStep{Config: scriptModuleConfig("test", bracketed, "", setID("variableset-other")), ExpectError: invalid},
		resource.TestStep{Config: scriptModuleConfig("test", bracketed, "", ""), PlanOnly: true},
	)
}

// The provider stays on the default space while the module names another one.
func TestAccScriptModuleInAnotherSpace(t *testing.T) {
	t.Parallel()
	space := NewTestSpace(t)
	name := scriptModuleTestName()
	inSpace := func(body string) string {
		return scriptModuleConfig("test", name, body, fmt.Sprintf("space_id = %q", space.ID))
	}
	remove := func(octopus *client.Client, spaceID string) func() error {
		return func() error {
			modules, err := scriptmodules.Get(octopus, spaceID, variables.LibraryVariablesQuery{ContentType: scriptModuleContentType, PartialName: name})
			if err != nil {
				return err
			}
			if len(modules.Items) != 1 {
				return fmt.Errorf("expected one script module, got %d", len(modules.Items))
			}
			return scriptmodules.DeleteByID(octopus, spaceID, modules.Items[0].ID)
		}
	}

	runScriptModuleTest(t,
		resource.TestStep{Config: inSpace("a"), Check: resource.ComposeTestCheckFunc(
			resource.TestCheckResourceAttr(scriptModuleAddress, "space_id", space.ID), checkStoredScript(name, "a"))},
		resource.TestStep{
			Config:           inSpace("b"),
			ConfigPlanChecks: expectScriptModuleAction(plancheck.ResourceActionUpdate),
			Check:            checkStoredScript(name, "b"),
		},
		resource.TestStep{
			ResourceName: scriptModuleAddress, ImportState: true, ImportStateVerify: true,
			ImportStateIdFunc: func(s *terraform.State) (string, error) {
				return space.ID + ":" + s.RootModule().Resources[scriptModuleAddress].Primary.ID, nil
			},
		},
		// Deleted outside Terraform
		resource.TestStep{
			PreConfig:        func() { require.NoError(t, remove(space.Client, space.ID)()) },
			Config:           inSpace("b"),
			ConfigPlanChecks: expectScriptModuleAction(plancheck.ResourceActionCreate),
			Check:            checkStoredScript(name, "b"),
		},
		// Octopus cannot move a module, so it is replaced. It is also deleted after Terraform has read it.
		resource.TestStep{
			Config:           scriptModuleConfig("test", name, "b", fmt.Sprintf("space_id = %q", octoClient.GetSpaceID())),
			ConfigPlanChecks: expectScriptModuleAction(plancheck.ResourceActionReplace, betweenPlanAndApply(remove(space.Client, space.ID))),
			Check: resource.ComposeTestCheckFunc(
				resource.TestCheckResourceAttr(scriptModuleAddress, "space_id", octoClient.GetSpaceID()), checkStoredScript(name, "b")),
		},
	)
}

func TestAccScriptModuleImport(t *testing.T) {
	t.Parallel()
	TestAccPreCheck(t)
	name := scriptModuleTestName()
	spaceID := octoClient.GetSpaceID()

	plain, err := libraryvariablesets.Add(octoClient, &variables.LibraryVariableSet{Name: name + " plain", ContentType: "Variables", SpaceID: spaceID})
	require.NoError(t, err)
	t.Cleanup(func() { _ = libraryvariablesets.DeleteByID(octoClient, spaceID, plain.ID) })

	// A module without variables is what a create leaves behind that stopped halfway
	uri, err := scriptModulePath(octoClient, spaceID, "")
	require.NoError(t, err)
	empty, err := newclient.Post[variables.ScriptModule](octoClient.HttpSession(), uri, variables.NewScriptModule(name))
	require.NoError(t, err)
	t.Cleanup(func() { _ = scriptmodules.DeleteByID(octoClient, spaceID, empty.ID) })

	config := scriptModuleConfig("test", name, "a", "")
	runScriptModuleTest(t,
		// Destroying it as a script module would delete the variables of somebody else
		resource.TestStep{
			Config: config, ResourceName: scriptModuleAddress, ImportState: true, ImportStateId: plain.ID,
			ExpectError: regexp.MustCompile(`is\s+a\s+library\s+variable\s+set`),
		},
		resource.TestStep{
			Config: config, ResourceName: scriptModuleAddress, ImportState: true, ImportStateId: empty.ID, ImportStatePersist: true,
		},
		resource.TestStep{
			Config:           config,
			ConfigPlanChecks: expectScriptModuleAction(plancheck.ResourceActionUpdate),
			Check:            checkStoredScript(name, "a"),
		},
	)
}

func TestScriptChange(t *testing.T) {
	change := scriptChange("new", "body", "Bash")
	body := &variables.Variable{Name: "Octopus.Script.Module[old].Language[x]", Value: "old"}
	body.ID = "body-id"
	set := &variables.VariableSet{Variables: []*variables.Variable{body}}
	require.False(t, change.holds(set))

	changed, err := change.edit(set)
	require.NoError(t, err)
	require.True(t, changed)
	require.True(t, change.holds(set))
	require.Len(t, set.Variables, 2)
	require.Equal(t, "body-id", set.Variables[0].ID)
	require.Equal(t, "Octopus.Script.Module[new]", set.Variables[0].Name)
	require.Equal(t, "Octopus.Script.Module.Language[new]", set.Variables[1].Name)

	changed, err = change.edit(set)
	require.NoError(t, err)
	require.False(t, changed, "a set that holds the script must not be written again")
}

func TestAccScriptModuleAdversarialNames(t *testing.T) {
	t.Parallel()
	long := strings.Repeat("x", 201)
	for _, name := range []string{"all", "ALL", "   ", long} {
		runScriptModuleTest(t, resource.TestStep{
			Config:      scriptModuleConfig("test", name, "a", ""),
			ExpectError: regexp.MustCompile(`Invalid\s+name`),
		})
	}
}

// A variable that only shares the script prefix must not be renamed into the script.
func TestScriptChangeLeavesDecoyAlone(t *testing.T) {
	decoy := &variables.Variable{Name: "Octopus.Script.Module[decoy", Value: "keep me"}
	decoy.ID = "decoy-id"
	old := &variables.Variable{Name: "Octopus.Script.Module[old]", Value: "old"}
	old.ID = "old-id"
	set := &variables.VariableSet{Variables: []*variables.Variable{decoy, old}}
	change := scriptChange("new", "body", "Bash")

	require.False(t, change.holds(set))
	changed, err := change.edit(set)
	require.NoError(t, err)
	require.True(t, changed)
	require.Equal(t, "Octopus.Script.Module[decoy", decoy.Name)
	require.Equal(t, "keep me", decoy.Value)
	require.Equal(t, "Octopus.Script.Module[new]", old.Name)
	require.Equal(t, "body", old.Value)
	require.True(t, change.holds(set))
}

// Duplicate variables named for the module must all be updated, not just the first.
func TestScriptChangeUpdatesDuplicates(t *testing.T) {
	first := &variables.Variable{Name: "Octopus.Script.Module[new]", Value: "stale"}
	second := &variables.Variable{Name: "Octopus.Script.Module[new]", Value: "stale"}
	set := &variables.VariableSet{Variables: []*variables.Variable{first, second}}
	change := scriptChange("new", "body", "Bash")
	require.False(t, change.holds(set))
	_, err := change.edit(set)
	require.NoError(t, err)
	require.Equal(t, "body", first.Value)
	require.Equal(t, "body", second.Value)
	require.True(t, change.holds(set))
}

func TestCheckScriptModuleVariableSetID(t *testing.T) {
	assigned := types.StringValue("variableset-LibraryVariableSets-1")
	for _, allowed := range []types.String{types.StringNull(), types.StringUnknown(), assigned, types.StringValue("VARIABLESET-libraryvariablesets-1")} {
		require.NoError(t, checkScriptModuleVariableSetID(allowed, assigned))
	}
	require.ErrorContains(t, checkScriptModuleVariableSetID(types.StringValue("other"), assigned), "cannot be changed")
	require.ErrorContains(t, checkScriptModuleVariableSetID(types.StringValue("other"), types.StringNull()), "Octopus assigns")
}
