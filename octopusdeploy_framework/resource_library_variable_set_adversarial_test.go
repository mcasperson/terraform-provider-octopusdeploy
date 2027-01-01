package octopusdeploy_framework

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/actiontemplates"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/variables"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	fwresource "github.com/hashicorp/terraform-plugin-framework/resource"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	types "github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/require"
)

// The library variable set resource and its template blocks are shared with the script module resource, which stores
// itself in the same collection. These tests cover the defects the adversarial battery found: template blocks matched
// to the stored parameters by position rather than by name (which swapped identities whenever a block was added,
// removed or reordered, and tenant variable values are stored against those IDs), secrets wiped by an update that sent
// a plain empty default, a script module silently adopted into this resource's state, and a padded spelling that ended
// every apply as an inconsistent result.

func lvsTemplateObject(name, defaultValue, controlType, id, label string) types.Object {
	displaySettings := map[string]attr.Value{}
	if controlType != "" {
		displaySettings["Octopus.ControlType"] = types.StringValue(controlType)
	}
	return types.ObjectValueMust(schemas.TemplateObjectType(), map[string]attr.Value{
		"default_value":    types.StringValue(defaultValue),
		"display_settings": types.MapValueMust(types.StringType, displaySettings),
		"help_text":        types.StringValue(""),
		"id":               types.StringValue(id),
		"label":            types.StringValue(label),
		"name":             types.StringValue(name),
	})
}

func lvsTemplateList(objects ...types.Object) types.List {
	elements := make([]attr.Value, 0, len(objects))
	for _, object := range objects {
		elements = append(elements, object)
	}
	return types.ListValueMust(types.ObjectType{AttrTypes: schemas.TemplateObjectType()}, elements)
}

func lvsStoredParameter(id, name string) actiontemplates.ActionTemplateParameter {
	parameter := actiontemplates.NewActionTemplateParameter()
	parameter.ID = id
	parameter.Name = name
	plain := core.NewPropertyValue("", false)
	parameter.DefaultValue = &plain
	return *parameter
}

// An update matches the planned blocks to the stored parameters by name, so every block keeps the identity of the
// parameter it names and a block the set does not hold yet is sent without an ID. Matching by position instead handed
// each block the ID of whatever parameter sat there before, swapping identities whenever a block moved.
func TestLibraryVariableSetExpandMatchesStoredParametersByName(t *testing.T) {
	stored := []actiontemplates.ActionTemplateParameter{
		lvsStoredParameter("id-first", "First"),
		lvsStoredParameter("id-second", "Second"),
	}

	t.Run("keeps the identity of each named parameter", func(t *testing.T) {
		planned := lvsTemplateList(
			lvsTemplateObject("First", "a", "SingleLineText", "id-first", ""),
			lvsTemplateObject("Second", "b", "SingleLineText", "id-second", ""),
		)
		expanded := schemas.ExpandActionTemplateParametersForUpdate(planned, stored)
		require.Len(t, expanded, 2)
		require.Equal(t, "id-first", expanded[0].ID)
		require.Equal(t, "id-second", expanded[1].ID)
	})

	t.Run("follows the name when the blocks are reordered", func(t *testing.T) {
		// The configuration lists Second first; the identity must still follow the name, not the position.
		planned := lvsTemplateList(
			lvsTemplateObject("Second", "b", "SingleLineText", "id-second", ""),
			lvsTemplateObject("First", "a", "SingleLineText", "id-first", ""),
		)
		expanded := schemas.ExpandActionTemplateParametersForUpdate(planned, stored)
		require.Len(t, expanded, 2)
		require.Equal(t, "Second", expanded[0].Name)
		require.Equal(t, "id-second", expanded[0].ID)
		require.Equal(t, "First", expanded[1].Name)
		require.Equal(t, "id-first", expanded[1].ID)
	})

	t.Run("follows the name when the first block is removed", func(t *testing.T) {
		// Removing First leaves Second at position 0. A position match would hand Second First's old ID; a name match
		// keeps Second's own ID, which is the identity any tenant variable value is stored against.
		planned := lvsTemplateList(
			lvsTemplateObject("Second", "b", "SingleLineText", "id-second", ""),
		)
		expanded := schemas.ExpandActionTemplateParametersForUpdate(planned, stored)
		require.Len(t, expanded, 1)
		require.Equal(t, "Second", expanded[0].Name)
		require.Equal(t, "id-second", expanded[0].ID)
	})

	t.Run("sends a new parameter without an ID", func(t *testing.T) {
		planned := lvsTemplateList(
			lvsTemplateObject("First", "a", "SingleLineText", "id-first", ""),
			lvsTemplateObject("Brand-New", "c", "SingleLineText", "", ""),
		)
		expanded := schemas.ExpandActionTemplateParametersForUpdate(planned, stored)
		require.Len(t, expanded, 2)
		require.Equal(t, "id-first", expanded[0].ID)
		require.Equal(t, "", expanded[1].ID, "a parameter the set does not hold yet must be sent without an ID")
	})

	t.Run("ignores the white space around a name when matching", func(t *testing.T) {
		storedWithPadding := []actiontemplates.ActionTemplateParameter{lvsStoredParameter("id-padded", " Padded ")}
		planned := lvsTemplateList(lvsTemplateObject("Padded", "a", "SingleLineText", "", ""))
		expanded := schemas.ExpandActionTemplateParametersForUpdate(planned, storedWithPadding)
		require.Len(t, expanded, 1)
		require.Equal(t, "id-padded", expanded[0].ID)
	})

	t.Run("an empty planned list clears the templates", func(t *testing.T) {
		expanded := schemas.ExpandActionTemplateParametersForUpdate(lvsTemplateList(), stored)
		require.Empty(t, expanded)
	})
}

// An empty configured default for a Sensitive parameter must keep the value Octopus already holds rather than replace
// a stored secret with plain text. Octopus treats an empty sensitive value ({"HasValue": false}) as "keep".
func TestLibraryVariableSetExpandKeepsSensitiveSecrets(t *testing.T) {
	sensitiveStored := func(id, name string) actiontemplates.ActionTemplateParameter {
		parameter := lvsStoredParameter(id, name)
		stored := core.NewPropertyValue("the-secret", true)
		parameter.DefaultValue = &stored
		return parameter
	}

	t.Run("an empty default keeps a stored secret", func(t *testing.T) {
		stored := []actiontemplates.ActionTemplateParameter{sensitiveStored("id-sec", "Sec")}
		planned := lvsTemplateList(lvsTemplateObject("Sec", "", "Sensitive", "id-sec", ""))
		expanded := schemas.ExpandActionTemplateParametersForUpdate(planned, stored)
		require.Len(t, expanded, 1)
		require.NotNil(t, expanded[0].DefaultValue)
		require.True(t, expanded[0].DefaultValue.IsSensitive, "an empty default must not turn a secret into plain text")
		require.NotNil(t, expanded[0].DefaultValue.SensitiveValue)
		require.False(t, expanded[0].DefaultValue.SensitiveValue.HasValue, `the keep signal is {"HasValue": false}`)
	})

	t.Run("a plain parameter is not made sensitive", func(t *testing.T) {
		stored := []actiontemplates.ActionTemplateParameter{lvsStoredParameter("id-plain", "Plain")}
		planned := lvsTemplateList(lvsTemplateObject("Plain", "", "SingleLineText", "id-plain", ""))
		expanded := schemas.ExpandActionTemplateParametersForUpdate(planned, stored)
		require.Len(t, expanded, 1)
		require.False(t, expanded[0].DefaultValue.IsSensitive)
		require.Equal(t, "", expanded[0].DefaultValue.Value)
	})

	t.Run("a sensitive control type on a plain parameter is not made sensitive", func(t *testing.T) {
		// The stored value is plain, so there is no secret to keep; the block is sent as configured.
		stored := []actiontemplates.ActionTemplateParameter{lvsStoredParameter("id-plain", "Plain")}
		planned := lvsTemplateList(lvsTemplateObject("Plain", "", "Sensitive", "id-plain", ""))
		expanded := schemas.ExpandActionTemplateParametersForUpdate(planned, stored)
		require.Len(t, expanded, 1)
		require.False(t, expanded[0].DefaultValue.IsSensitive)
	})

	t.Run("a configured default overwrites a secret as plain text", func(t *testing.T) {
		// Only an empty default keeps the stored secret; a default written in the configuration is stored as plain
		// text, which the schema description documents.
		stored := []actiontemplates.ActionTemplateParameter{sensitiveStored("id-sec", "Sec")}
		planned := lvsTemplateList(lvsTemplateObject("Sec", "replacement", "Sensitive", "id-sec", ""))
		expanded := schemas.ExpandActionTemplateParametersForUpdate(planned, stored)
		require.Len(t, expanded, 1)
		require.False(t, expanded[0].DefaultValue.IsSensitive)
		require.Equal(t, "replacement", expanded[0].DefaultValue.Value)
	})
}

// Octopus trims a template name as it stores it but only checks the names it is sent for duplicates, so a set created
// with "Alpha" and " Alpha" holds two parameters that are both named "Alpha" and every later modify is refused. The
// plan must refuse a blank name and names that collide once the white space is removed.
func TestLibraryVariableSetTemplateNamesValidator(t *testing.T) {
	s := schemas.LibraryVariableSetSchema{}.GetResourceSchema()
	block, ok := s.Blocks["template"].(resourceSchema.ListNestedBlock)
	require.True(t, ok, "the template block is missing from the schema")
	require.NotEmpty(t, block.Validators, "the template block must carry a name validator")
	listValidator := block.Validators[0]

	validate := func(objects ...types.Object) *validator.ListResponse {
		resp := &validator.ListResponse{}
		listValidator.ValidateList(context.Background(), validator.ListRequest{
			Path:        path.Root("template"),
			ConfigValue: lvsTemplateList(objects...),
		}, resp)
		return resp
	}

	for name, test := range map[string]struct {
		objects    []types.Object
		wantErrors int
	}{
		"a single valid name":        {[]types.Object{lvsTemplateObject("Alpha", "", "SingleLineText", "", "")}, 0},
		"distinct names":             {[]types.Object{lvsTemplateObject("Alpha", "", "SingleLineText", "", ""), lvsTemplateObject("Beta", "", "SingleLineText", "", "")}, 0},
		"names that differ in case":  {[]types.Object{lvsTemplateObject("Alpha", "", "SingleLineText", "", ""), lvsTemplateObject("alpha", "", "SingleLineText", "", "")}, 0},
		"a blank name":               {[]types.Object{lvsTemplateObject("   ", "", "SingleLineText", "", "")}, 1},
		"a duplicate after trimming": {[]types.Object{lvsTemplateObject("Alpha", "", "SingleLineText", "", ""), lvsTemplateObject(" Alpha", "", "SingleLineText", "", "")}, 1},
		"the same name twice":        {[]types.Object{lvsTemplateObject("Alpha", "", "SingleLineText", "", ""), lvsTemplateObject("Alpha", "", "SingleLineText", "", "")}, 1},
		"a blank and a real name":    {[]types.Object{lvsTemplateObject(" ", "", "SingleLineText", "", ""), lvsTemplateObject("Beta", "", "SingleLineText", "", "")}, 1},
	} {
		t.Run(name, func(t *testing.T) {
			resp := validate(test.objects...)
			require.Equal(t, test.wantErrors, resp.Diagnostics.ErrorsCount(), resp.Diagnostics)
		})
	}

	t.Run("the duplicate diagnostic names the collision", func(t *testing.T) {
		resp := validate(
			lvsTemplateObject("Alpha", "", "SingleLineText", "", ""),
			lvsTemplateObject(" Alpha", "", "SingleLineText", "", ""),
		)
		require.Equal(t, 1, resp.Diagnostics.ErrorsCount())
		require.Contains(t, resp.Diagnostics[0].Detail(), "Alpha")
	})
}

// A library variable set lives in one space and its ID is only unique there, so moving it means writing it to another
// space's URI, which Octopus answers with a 404. The space ID must therefore replace the resource, not update it.
func TestLibraryVariableSetSpaceIdRequiresReplace(t *testing.T) {
	s := schemas.LibraryVariableSetSchema{}.GetResourceSchema()
	a, ok := s.Attributes["space_id"]
	require.True(t, ok, "space_id is missing from the schema")
	sa, ok := a.(resourceSchema.StringAttribute)
	require.True(t, ok, "space_id must be a StringAttribute")
	require.GreaterOrEqual(t, len(sa.PlanModifiers), 2, "space_id must carry UseStateForUnknown and RequiresReplace")
	require.Contains(t, sa.Description, "new library variable set", "the space_id description must document the replacement")
}

// The library variable set collection also holds script modules. Reading or importing one here must refuse it rather
// than adopt it, or every later apply would rename the module and merge the configured templates into it.
func TestNotALibraryVariableSet(t *testing.T) {
	for contentType, want := range map[string]bool{
		"":          false,
		"Variables": false,
	} {
		_, _, wrongType := notALibraryVariableSet("LibraryVariableSets-1", contentType)
		require.Equal(t, want, wrongType, "content type %q", contentType)
	}

	summary, detail, wrongType := notALibraryVariableSet("LibraryVariableSets-9", "ScriptModule")
	require.True(t, wrongType)
	require.Equal(t, "not a library variable set", summary)
	require.Contains(t, detail, "LibraryVariableSets-9")
	require.Contains(t, detail, "ScriptModule")
	require.Contains(t, detail, "octopusdeploy_script_module")
}

// Octopus trims the name, the description, and each template's name and label as it stores them, so the value it
// answers is not always the one the configuration wrote. The mapping keeps the configured spelling whenever the two
// differ only in the surrounding white space, or every padded value ends the apply as an inconsistent result.
func TestLibraryVariableSetMapKeepsConfiguredSpelling(t *testing.T) {
	data := &schemas.LibraryVariableSetResourceModel{
		Name:        types.StringValue("  padded-name  "),
		Description: types.StringValue("  padded description  "),
		Template: lvsTemplateList(
			lvsTemplateObject("  Alpha  ", "value", "SingleLineText", "", "  Alpha Label  "),
		),
	}

	// What Octopus answers after trimming.
	answer := variables.NewLibraryVariableSet("padded-name")
	answer.SetID("LibraryVariableSets-501")
	answer.Description = "padded description"
	alpha := lvsStoredParameter("param-alpha", "Alpha")
	alpha.Label = "Alpha Label"
	answer.Templates = []actiontemplates.ActionTemplateParameter{alpha}

	schemas.MapFromLibraryVariableSet(data, "Spaces-1", answer)

	require.Equal(t, "  padded-name  ", data.Name.ValueString())
	require.Equal(t, "  padded description  ", data.Description.ValueString())
	require.Equal(t, types.StringValue("LibraryVariableSets-501"), data.ID)

	elements := data.Template.Elements()
	require.Len(t, elements, 1)
	object, ok := elements[0].(types.Object)
	require.True(t, ok)
	require.Equal(t, "  Alpha  ", object.Attributes()["name"].(types.String).ValueString())
	require.Equal(t, "  Alpha Label  ", object.Attributes()["label"].(types.String).ValueString())
}

// A spelling Octopus does not trim away must be answered as it is, not mistaken for a padded configured value.
func TestLibraryVariableSetMapDoesNotInventSpelling(t *testing.T) {
	data := &schemas.LibraryVariableSetResourceModel{
		Name: types.StringValue("alpha"),
		Template: lvsTemplateList(
			lvsTemplateObject("Alpha", "value", "SingleLineText", "", ""),
		),
	}
	answer := variables.NewLibraryVariableSet("alpha")
	answer.Templates = []actiontemplates.ActionTemplateParameter{lvsStoredParameter("param-alpha", "Alpha")}

	schemas.MapFromLibraryVariableSet(data, "Spaces-1", answer)

	require.Equal(t, "alpha", data.Name.ValueString())
	object := data.Template.Elements()[0].(types.Object)
	require.Equal(t, "Alpha", object.Attributes()["name"].(types.String).ValueString())
}

func lvsTemplateBlock(name, defaultValue, controlType string) string {
	return fmt.Sprintf(`  template {
    name             = "%s"
    default_value    = "%s"
    display_settings = { "Octopus.ControlType" = "%s" }
  }`, name, defaultValue, controlType)
}

func lvsConfig(name, blocks string) string {
	return fmt.Sprintf(`resource "octopusdeploy_library_variable_set" "test" {
  name = "%s"
%s
}`, name, blocks)
}

// The plan must refuse a template name that is blank or that collides with another once the white space is removed,
// before Octopus stores a set that can never be modified again.
func TestAccLibraryVariableSetRefusesBadTemplateNames(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	for _, test := range []struct {
		name    string
		blocks  string
		message string
	}{
		{
			"a duplicate after trimming",
			lvsTemplateBlock("Alpha", "", "SingleLineText") + "\n" + lvsTemplateBlock(" Alpha", "", "SingleLineText"),
			"duplicate",
		},
		{
			"a blank name",
			lvsTemplateBlock("   ", "", "SingleLineText"),
			"blank",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			resource.Test(t, resource.TestCase{
				PreCheck:                 func() { TestAccPreCheck(t) },
				ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
				Steps: []resource.TestStep{
					{
						Config:      lvsConfig(name, test.blocks),
						PlanOnly:    true,
						ExpectError: regexp.MustCompile("(?i)" + test.message),
					},
				},
			})
		})
	}
}

// lvsHeldTemplateID reads the library variable set from Octopus and returns the ID of the template with the given
// name, which is the identity any tenant variable value is stored against.
func lvsHeldTemplateID(t *testing.T, lvsID, templateName string) string {
	t.Helper()
	set, err := octoClient.LibraryVariableSets.GetByID(lvsID)
	require.NoError(t, err)
	for _, template := range set.Templates {
		if template.Name == templateName {
			return template.GetID()
		}
	}
	return ""
}

// Removing the first of two template blocks must not hand the remaining block the removed one's identity. The
// remaining parameter keeps its own ID, so the tenant variable values stored against it stay attached to it.
func TestAccLibraryVariableSetTemplateIdentityFollowsName(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	address := "octopusdeploy_library_variable_set.test"
	lvsID := ""
	secondID := ""

	both := lvsConfig(name, lvsTemplateBlock("First", "a", "SingleLineText")+"\n"+lvsTemplateBlock("Second", "b", "SingleLineText"))
	onlySecond := lvsConfig(name, lvsTemplateBlock("Second", "b", "SingleLineText"))

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testLibraryVariableSetDestroy,
		Steps: []resource.TestStep{
			{
				Config: both,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrWith(address, "id", func(value string) error { lvsID = value; return nil }),
					func(*terraform.State) error {
						secondID = lvsHeldTemplateID(t, lvsID, "Second")
						require.NotEmpty(t, secondID, "Octopus must hold the Second parameter")
						require.NotEmpty(t, lvsHeldTemplateID(t, lvsID, "First"), "Octopus must hold the First parameter")
						return nil
					},
				),
			},
			{
				Config: onlySecond,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(address, plancheck.ResourceActionUpdate)},
				},
				Check: func(*terraform.State) error {
					require.Empty(t, lvsHeldTemplateID(t, lvsID, "First"), "the removed parameter must be gone")
					require.Equal(t, secondID, lvsHeldTemplateID(t, lvsID, "Second"), "the remaining parameter must keep its own identity")
					return nil
				},
			},
		},
	})
}

// A padded template label is stored trimmed by Octopus but must be kept as configured in the state, or every later
// plan shows a difference that can never converge. A padded name, description or template name is refused at plan
// instead, which TestAccLibraryVariableSetAdversarialRefusals covers.
func TestAccLibraryVariableSetKeepsConfiguredSpelling(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	address := "octopusdeploy_library_variable_set.test"
	config := fmt.Sprintf(`resource "octopusdeploy_library_variable_set" "test" {
  name        = "%s"
  description = "a description"

  template {
    name             = "Alpha"
    label            = "  Alpha Label  "
    default_value    = "value"
    display_settings = { "Octopus.ControlType" = "SingleLineText" }
  }
}`, name)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testLibraryVariableSetDestroy,
		Steps: []resource.TestStep{
			{
				Config: config,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(address, "name", name),
					resource.TestCheckResourceAttr(address, "description", "a description"),
					resource.TestCheckResourceAttr(address, "template.0.name", "Alpha"),
					resource.TestCheckResourceAttr(address, "template.0.label", "  Alpha Label  "),
				),
			},
			{
				Config:             config,
				ConfigPlanChecks:   resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(address, plancheck.ResourceActionNoop)}},
				ExpectNonEmptyPlan: false,
			},
		},
	})
}

// Importing a script module by its ID must refuse it: the two share one collection, and adopting a module here would
// let every later apply rename it and merge the configured templates into it.
func TestAccLibraryVariableSetRefusesToImportAScriptModule(t *testing.T) {
	t.Parallel()
	moduleName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	body := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	moduleID := ""

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testScriptModuleCheckDestroy,
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`resource "octopusdeploy_script_module" "test" {
  name        = "%s"
  description = "a module"

  script {
    body   = "%s"
    syntax = "Bash"
  }
}`, moduleName, body),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrWith("octopusdeploy_script_module.test", "id", func(value string) error { moduleID = value; return nil }),
				),
			},
			{
				Config:       fmt.Sprintf("resource \"octopusdeploy_script_module\" \"test\" {\n  name        = \"%s\"\n  description = \"a module\"\n\n  script {\n    body   = \"%s\"\n    syntax = \"Bash\"\n  }\n}\n\nresource \"octopusdeploy_library_variable_set\" \"test\" {\n  name = \"placeholder\"\n}", moduleName, body),
				ImportState:  true,
				ResourceName: "octopusdeploy_library_variable_set.test",
				ImportStateIdFunc: func(*terraform.State) (string, error) {
					return moduleID, nil
				},
				ExpectError: regexp.MustCompile("is a ScriptModule"),
			},
		},
	})
}

// A secret stored in Octopus for a Sensitive parameter must survive an update that changes something else. The update
// sends the keep signal ({"HasValue": false}) rather than a plain empty default, which would wipe the secret.
func TestAccLibraryVariableSetSensitiveSecretSurvivesUpdate(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	address := "octopusdeploy_library_variable_set.test"
	lvsID := ""

	created := fmt.Sprintf(`resource "octopusdeploy_library_variable_set" "test" {
  name = "%s"

  template {
    name             = "Sec"
    default_value    = ""
    display_settings = { "Octopus.ControlType" = "Sensitive" }
  }
}`, name)
	updated := fmt.Sprintf(`resource "octopusdeploy_library_variable_set" "test" {
  name        = "%s"
  description = "changed after the secret was stored"

  template {
    name             = "Sec"
    default_value    = ""
    display_settings = { "Octopus.ControlType" = "Sensitive" }
  }
}`, name)

	// Store a secret for the Sec parameter the way the portal does: a sensitive default value with a new value.
	storeSecret := func() {
		document := octopusDocument(t, "libraryvariablesets/"+lvsID, func(doc map[string]any) {
			for _, item := range doc["Templates"].([]any) {
				template := item.(map[string]any)
				if template["Name"] == "Sec" {
					template["DefaultValue"] = map[string]any{"HasValue": true, "NewValue": "topsecret"}
				}
			}
		})
		require.NotNil(t, document)
	}

	// Octopus never returns the secret, but it answers whether one is held. A wiped parameter reads back as a plain
	// empty value rather than a sensitive value that still has one.
	assertSecretHeld := func(*terraform.State) error {
		document := octopusDocument(t, "libraryvariablesets/"+lvsID, nil)
		for _, item := range document["Templates"].([]any) {
			template := item.(map[string]any)
			if template["Name"] != "Sec" {
				continue
			}
			defaultValue, ok := template["DefaultValue"].(map[string]any)
			if !ok {
				return fmt.Errorf("the Sec default is not a sensitive value: %v", template["DefaultValue"])
			}
			if held, _ := defaultValue["HasValue"].(bool); !held {
				return fmt.Errorf("the Sec secret was wiped: %v", defaultValue)
			}
			return nil
		}
		return fmt.Errorf("the Sec parameter is gone")
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testLibraryVariableSetDestroy,
		Steps: []resource.TestStep{
			{
				Config: created,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrWith(address, "id", func(value string) error { lvsID = value; return nil }),
				),
			},
			{
				PreConfig: func() {
					require.NotEmpty(t, lvsID)
					storeSecret()
					assertSecretHeld(nil)
				},
				Config: updated,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(address, plancheck.ResourceActionUpdate)},
				},
				Check: assertSecretHeld,
			},
		},
	})
}

// lvsConfiguredResource builds the resource and configures it against the given config, returning the resource and its
// schema so a test can drive Read or Delete directly.
func lvsConfiguredResource(t *testing.T, config *Config) (fwresource.Resource, resourceSchema.Schema) {
	t.Helper()
	r := NewLibraryVariableSetFeedResource()
	ctx := context.Background()
	var schemaResp fwresource.SchemaResponse
	r.Schema(ctx, fwresource.SchemaRequest{}, &schemaResp)
	configurable, ok := r.(fwresource.ResourceWithConfigure)
	require.True(t, ok)
	var configured fwresource.ConfigureResponse
	configurable.Configure(ctx, fwresource.ConfigureRequest{ProviderData: config}, &configured)
	require.Empty(t, configured.Diagnostics.Errors())
	return r, schemaResp.Schema
}

// lvsState builds a state for the resource schema with only the id and space ID set, the rest null, which is all a
// read or delete needs to send its request.
func lvsState(t *testing.T, schema resourceSchema.Schema, id, spaceID string) tfsdk.State {
	t.Helper()
	ctx := context.Background()
	objectType := schema.Type().TerraformType(ctx).(tftypes.Object)
	values := map[string]tftypes.Value{}
	for name, attributeType := range objectType.AttributeTypes {
		var value any
		switch name {
		case "id":
			value = id
		case "space_id":
			value = spaceID
		}
		values[name] = tftypes.NewValue(attributeType, value)
	}
	return tfsdk.State{Schema: schema, Raw: tftypes.NewValue(objectType, values)}
}

// lvsTestServer answers the requests a configured client makes at startup, and lets a test decide how the library
// variable set routes answer.
func lvsTestServer(libraryVariableSetResponse func(w http.ResponseWriter)) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/feature-toggles") {
			// Without the list the provider takes every toggle as enabled
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{}`))
			return
		}
		if strings.Contains(r.URL.Path, "/libraryvariablesets/") && libraryVariableSetResponse != nil {
			libraryVariableSetResponse(w)
			return
		}
		_, _ = w.Write([]byte(`{"Version":"2099.1.1","Id":"Spaces-1","Name":"Default","Items":[{"Id":"Spaces-1","Name":"Default","IsDefault":true}],
			"Links":{"Self":"/api","Teams":"/api/teams{/id}","ScopedUserRoles":"/api/scopeduserroles{/id}","Spaces":"/api/spaces{/id}"}}`))
	}))
}

// A destroy must tolerate an entity that is already gone: a refresh that saw the deletion, or an out-of-band delete,
// leaves a 404 that must not fail the destroy and strand the resource in the state.
func TestLibraryVariableSetDeleteToleratesAMissingEntity(t *testing.T) {
	// The set is gone, so the DELETE answers 404.
	server := lvsTestServer(func(w http.ResponseWriter) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"ErrorMessage":"Resource is not found or it doesn't exist in the current space context."}`))
	})
	defer server.Close()

	config := &Config{Address: server.URL, ApiKey: "API-AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA", SpaceID: "Spaces-1"}
	require.Empty(t, config.SetOctopus(context.Background()).Errors())

	r, schema := lvsConfiguredResource(t, config)
	state := lvsState(t, schema, "LibraryVariableSets-999999", "Spaces-1")
	resp := &fwresource.DeleteResponse{State: tfsdk.State{Schema: schema, Raw: state.Raw.Copy()}}

	r.Delete(context.Background(), fwresource.DeleteRequest{State: state}, resp)
	require.False(t, resp.Diagnostics.HasError(), resp.Diagnostics.Errors())
}

// The library variable set collection also holds script modules. A read of one - which is what an import triggers -
// must refuse it rather than adopt it into this resource's state.
func TestLibraryVariableSetReadRefusesAScriptModule(t *testing.T) {
	server := lvsTestServer(func(w http.ResponseWriter) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"Id":"LibraryVariableSets-9","Name":"a-module","ContentType":"ScriptModule","SpaceId":"Spaces-1","VariableSetId":"LibraryVariableSets-9"}`))
	})
	defer server.Close()

	config := &Config{Address: server.URL, ApiKey: "API-AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA", SpaceID: "Spaces-1"}
	require.Empty(t, config.SetOctopus(context.Background()).Errors())

	r, schema := lvsConfiguredResource(t, config)
	state := lvsState(t, schema, "LibraryVariableSets-9", "Spaces-1")
	resp := &fwresource.ReadResponse{State: tfsdk.State{Schema: schema, Raw: state.Raw.Copy()}}

	r.Read(context.Background(), fwresource.ReadRequest{State: state}, resp)
	require.True(t, resp.Diagnostics.HasError())
	require.Contains(t, resp.Diagnostics.Errors()[0].Detail(), "is a ScriptModule")
	// The state is left alone, so the entity is not adopted.
	require.False(t, resp.State.Raw.IsNull())
}

// Octopus trims the name and the description as it stores them and validates the name after trimming, so a padded
// value would never converge, and it refuses duplicate template names only at apply time. The plan refuses all of
// them, before Octopus can store a set that cannot be modified or never matches its configuration.
func TestAccLibraryVariableSetAdversarialRefusals(t *testing.T) {
	t.Parallel()
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	good := fmt.Sprintf(`resource "octopusdeploy_library_variable_set" "%s" {
		name = "%s"
	}`, localName, name)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{Config: good},
			// Octopus trims the name on write, so a padded name never converges.
			{Config: fmt.Sprintf(`resource "octopusdeploy_library_variable_set" "%s" {
				name = "  %s  "
			}`, localName, name), ExpectError: regexp.MustCompile("Invalid Library Variable Set Name")},
			{Config: fmt.Sprintf(`resource "octopusdeploy_library_variable_set" "%s" {
				name = "%s"
				description = " padded "
			}`, localName, name), ExpectError: regexp.MustCompile("Invalid Library Variable Set Description")},
			{Config: fmt.Sprintf(`resource "octopusdeploy_library_variable_set" "%s" {
				name = "%s"
				space_id = ""
			}`, localName, name), ExpectError: regexp.MustCompile("Invalid Space ID")},
			// Duplicate template names are refused by Octopus only at apply time.
			{Config: fmt.Sprintf(`resource "octopusdeploy_library_variable_set" "%s" {
				name = "%s"
				template { name = "T1" }
				template { name = "T1" }
			}`, localName, name), ExpectError: regexp.MustCompile("Duplicate Template Name|Repeated template name")},
			{Config: fmt.Sprintf(`resource "octopusdeploy_library_variable_set" "%s" {
				name = "%s"
				template { name = "  " }
			}`, localName, name), ExpectError: regexp.MustCompile("(?i)Invalid Template Name")},
			{Config: fmt.Sprintf(`resource "octopusdeploy_library_variable_set" "%s" {
				name = "%s"
				template { name = " T1 " }
			}`, localName, name), ExpectError: regexp.MustCompile("(?i)Invalid Template Name")},
			{Config: good},
		},
	})
}

// A set in another space is read through the space recorded in the import ID, not through the provider's default
// space, whose URI for the set's ID answers a 404.
func TestAccLibraryVariableSetAdversarialImport(t *testing.T) {
	t.Parallel()
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	prefix := "octopusdeploy_library_variable_set." + localName

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{Config: testLibraryVariableSetBasic(localName, name)},
			{
				ResourceName: prefix,
				ImportState:  true,
				ImportStateIdFunc: func(s *terraform.State) (string, error) {
					// The composite form records the space, so Read finds the set
					// even when the provider default space differs.
					return "Spaces-1:" + s.RootModule().Resources[prefix].Primary.ID, nil
				},
				ImportStateVerify: true,
			},
		},
	})
}
