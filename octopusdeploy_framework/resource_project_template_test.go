package octopusdeploy_framework

import (
	"context"
	"fmt"
	"maps"
	"regexp"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/actiontemplates"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/projects"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/require"
)

// Octopus answers an omitted optional value of a template and an empty one the same way, so an
// apply must leave each of them as the configuration writes it.
func TestAccProjectTemplateEmptyValues(t *testing.T) {
	t.Parallel()
	name := "tf-" + acctest.RandStringFromCharSet(16, acctest.CharSetAlpha)
	address := "octopusdeploy_project.test"
	control := map[string]string{"Octopus.ControlType": "SingleLineText"}

	step := func(templates string, check ...resource.TestCheckFunc) resource.TestStep {
		return resource.TestStep{
			Config: testAccProjectTemplateConfig(name, templates),
			Check:  resource.ComposeTestCheckFunc(check...),
			ConfigPlanChecks: resource.ConfigPlanChecks{
				PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
			},
		}
	}

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testAccProjectCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccProjectTemplateConfig(name, `template {
					name = "static"
					display_settings = {
						"Octopus.ControlType"   = "Sensitive"
						"Octopus.SelectOptions" = null
					}
				}`),
				ExpectError: regexp.MustCompile("Null Map Value"),
			},
			// The configuration the issue reports.
			step(`template {
				name = "static"
			}`,
				resource.TestCheckNoResourceAttr(address, "template.0.display_settings.%"),
				testAccProjectTemplatesInOctopus(address, map[string]map[string]string{"static": {}}),
			),
			{
				ResourceName:      address,
				ImportState:       true,
				ImportStateVerify: true,
			},
			step(`template {
				name             = "static"
				label            = ""
				help_text        = ""
				default_value    = ""
				display_settings = {}
			}`,
				resource.TestCheckResourceAttr(address, "template.0.display_settings.%", "0"),
				resource.TestCheckResourceAttr(address, "template.0.label", ""),
				resource.TestCheckResourceAttr(address, "template.0.help_text", ""),
				resource.TestCheckResourceAttr(address, "template.0.default_value", ""),
			),
			step(`template {
				name          = "static"
				label         = "Label"
				help_text     = "Help"
				default_value = "Default"
				display_settings = {
					"Octopus.ControlType" = "SingleLineText"
				}
			}`,
				testAccProjectTemplatesInOctopus(address, map[string]map[string]string{"static": control}),
			),
			// Leaving the values out again clears them in Octopus.
			step(`template {
				name = "static"
			}`,
				testAccProjectTemplatesInOctopus(address, map[string]map[string]string{"static": {}}),
			),
			step(`template {
				name = "static"
			}
			dynamic "template" {
				for_each = {
					empty   = {}
					omitted = null
					set     = { "Octopus.ControlType" = "SingleLineText" }
				}
				content {
					name             = template.key
					display_settings = template.value
				}
			}`,
				testAccProjectTemplatesInOctopus(address, map[string]map[string]string{
					"static": {}, "empty": {}, "omitted": {}, "set": control,
				}),
			),
			// A template keeps its own shape when its position changes.
			step(`template {
				name             = "empty"
				display_settings = {}
			}
			template {
				name = "static"
			}`,
				resource.TestCheckResourceAttr(address, "template.0.display_settings.%", "0"),
				resource.TestCheckNoResourceAttr(address, "template.1.display_settings.%"),
				testAccProjectTemplatesInOctopus(address, map[string]map[string]string{"empty": {}, "static": {}}),
			),
		},
	})
}

func testAccProjectTemplateConfig(name string, templates string) string {
	return fmt.Sprintf(`
data "octopusdeploy_lifecycles" "default" {
	partial_name = "Default Lifecycle"
	take         = 1
}

resource "octopusdeploy_project_group" "test" {
	name = "%[1]s"
}

resource "octopusdeploy_project" "test" {
	name             = "%[1]s"
	lifecycle_id     = data.octopusdeploy_lifecycles.default.lifecycles[0].id
	project_group_id = octopusdeploy_project_group.test.id

	%[2]s
}
`, name, templates)
}

// testAccProjectTemplatesInOctopus checks the display settings Octopus holds for each template.
func testAccProjectTemplatesInOctopus(address string, want map[string]map[string]string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[address]
		if !ok {
			return fmt.Errorf("not found: %s", address)
		}
		project, err := projects.GetByID(octoClient, rs.Primary.Attributes["space_id"], rs.Primary.ID)
		if err != nil {
			return err
		}
		got := make(map[string]map[string]string, len(project.Templates))
		for _, template := range project.Templates {
			got[template.Name] = template.DisplaySettings
		}
		if !maps.EqualFunc(got, want, maps.Equal[map[string]string, map[string]string]) {
			return fmt.Errorf("Octopus holds the templates %v, expected %v", got, want)
		}
		return nil
	}
}

func TestMatchTemplatesToConfiguration(t *testing.T) {
	null := types.StringNull()
	empty := types.StringValue("")
	nullMap := types.MapNull(types.StringType)
	emptyMap := types.MapValueMust(types.StringType, map[string]attr.Value{})
	setMap := types.MapValueMust(types.StringType, map[string]attr.Value{"k": types.StringValue("v")})

	model := func(name string, text types.String, settings types.Map) templateModel {
		return templateModel{ID: types.StringValue(name + "-id"), Name: types.StringValue(name),
			Label: text, HelpText: text, DefaultValue: text, DisplaySettings: settings}
	}
	list := func(models ...templateModel) types.List {
		result, diags := types.ListValueFrom(context.Background(), types.ObjectType{AttrTypes: getTemplateAttrTypes()}, models)
		require.False(t, diags.HasError(), "%v", diags)
		return result
	}
	nullList := types.ListNull(types.ObjectType{AttrTypes: getTemplateAttrTypes()})
	remote := func(name, text string, settings map[string]string) actiontemplates.ActionTemplateParameter {
		value := core.NewPropertyValue(text, false)
		parameter := actiontemplates.ActionTemplateParameter{Name: name, Label: text, HelpText: text, DefaultValue: &value, DisplaySettings: settings}
		parameter.Resource.ID = name + "-id"
		return parameter
	}
	remotes := func(parameters ...actiontemplates.ActionTemplateParameter) []actiontemplates.ActionTemplateParameter {
		return parameters
	}

	for name, test := range map[string]struct {
		remote []actiontemplates.ActionTemplateParameter
		prior  types.List
		want   types.List
	}{
		"omitted stays null":              {remotes(remote("a", "", map[string]string{})), list(model("a", null, nullMap)), list(model("a", null, nullMap))},
		"empty stays empty":               {remotes(remote("a", "", nil)), list(model("a", empty, emptyMap)), list(model("a", empty, emptyMap))},
		"import has no prior":             {remotes(remote("a", "", map[string]string{})), nullList, list(model("a", null, nullMap))},
		"added outside Terraform is seen": {remotes(remote("a", "x", map[string]string{"k": "v"})), list(model("a", null, nullMap)), list(model("a", types.StringValue("x"), setMap))},
		"cleared outside Terraform":       {remotes(remote("a", "", map[string]string{})), list(model("a", types.StringValue("x"), setMap)), list(model("a", null, emptyMap))},
		"matched by name, not position": {
			remotes(remote("a", "", nil), remote("b", "", nil), remote("c", "", nil)),
			list(model("b", empty, emptyMap), model("a", null, nullMap)),
			list(model("a", null, nullMap), model("b", empty, emptyMap), model("c", null, nullMap)),
		},
		"no templates": {nil, list(model("a", null, nullMap)), nullList},
	} {
		t.Run(name, func(t *testing.T) {
			got, diags := matchTemplatesToConfiguration(context.Background(), flattenTemplates(test.remote), test.prior)
			require.False(t, diags.HasError(), "%v", diags)
			require.True(t, test.want.Equal(got), "want %s\ngot  %s", test.want, got)
		})
	}
}
