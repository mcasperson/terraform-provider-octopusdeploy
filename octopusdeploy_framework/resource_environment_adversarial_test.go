package octopusdeploy_framework

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/environments"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal/errors"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/require"
)

const environmentAddress = "octopusdeploy_environment.test"

func environmentTest(t *testing.T, steps ...resource.TestStep) {
	t.Helper()
	resource.Test(t, resource.TestCase{
		CheckDestroy:             testAccEnvironmentCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps:                    steps,
	})
}

func environmentResourceConfig(name string, attributes ...string) string {
	all := append([]string{fmt.Sprintf("name = %q", name)}, attributes...)
	return fmt.Sprintf("resource \"octopusdeploy_environment\" \"test\" {\n  %s\n}", strings.Join(all, "\n  "))
}

func environmentPlan(action plancheck.ResourceActionType, checks ...plancheck.PlanCheck) resource.ConfigPlanChecks {
	return resource.ConfigPlanChecks{PreApply: append([]plancheck.PlanCheck{plancheck.ExpectResourceAction(environmentAddress, action)}, checks...)}
}

func saveEnvironmentID(id *string) resource.TestCheckFunc {
	return resource.TestCheckResourceAttrWith(environmentAddress, "id", func(value string) error {
		*id = value
		return nil
	})
}

func holdsEnvironment(t *testing.T, id *string, check func(document map[string]any) error) resource.TestCheckFunc {
	return func(*terraform.State) error { return check(octopusDocument(t, "environments/"+*id, nil)) }
}

// Octopus trims the name and the description as it stores it and answers the trimmed value, replaces a
// sort order of 0 on create with the number of environments, and answers a blank tag with a server
// error that has no message. None of those configurations could ever reach an empty plan.
func TestAccEnvironmentRefusesValuesWhilePlanning(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	refused := func(expected, config string) resource.TestStep {
		return resource.TestStep{
			Config:   config,
			PlanOnly: true,
			// (?s): Terraform wraps the diagnostic across lines, and "." does not cross them.
			ExpectError: regexp.MustCompile("(?s)" + expected),
		}
	}
	environmentTest(t,
		refused(`Invalid\s+Environment\s+Name.*starts\s+or\s+ends\s+with\s+white\s+space`, environmentResourceConfig(" one ")),
		refused(`more\s+than\s+50`, environmentResourceConfig(strings.Repeat("a", 51))),
		refused(`more\s+than\s+50`, environmentResourceConfig(strings.Repeat("🌏", 26))),
		refused(`Invalid\s+Environment\s+Description.*starts\s+or\s+ends\s+with\s+white\s+space`, environmentResourceConfig(name, `description = " text "`)),
		refused(`more\s+than\s+10240`, environmentResourceConfig(name, fmt.Sprintf("description = %q", strings.Repeat("a", 10241)))),
		refused(`sort_order\s+is\s+0`, environmentResourceConfig(name, `sort_order = 0`)),
		refused(`at\s+least\s+0`, environmentResourceConfig(name, `sort_order = -1`)),
		refused(`at\s+most\s+2147483647`, environmentResourceConfig(name, `sort_order = 2147483648`)),
		refused(`space_id\s+is\s+empty`, environmentResourceConfig(name, `space_id = ""`)),
		refused(`blank\s+tag`, environmentResourceConfig(name, `environment_tags = [""]`)),
		refused(`blank\s+tag`, environmentResourceConfig(name, `environment_tags = ["   "]`)),
		refused(`addresses\s+a\s+tag\s+by\s+its\s+IDs`, environmentResourceConfig(name, `environment_tags = ["TagSets-1/Tags-1"]`)),
		refused(`addresses\s+a\s+tag\s+by\s+its\s+IDs`, environmentResourceConfig(name, `environment_tags = ["tagsets-1/tags-1"]`)),
		refused(`Null\s+Set\s+Element`, environmentResourceConfig(name, `environment_tags = [null]`)),
	)
}

// Octopus counts characters in UTF-16 code units, so a name of 50 emoji code units is refused by the
// provider even though it holds only 25 characters, and 51 plain characters are refused even though
// the bound is the same 50.
func TestEnvironmentNameAndDescriptionValidatorsCountUTF16Units(t *testing.T) {
	name := environmentStringValidator(t, "name")
	require.True(t, name(strings.Repeat("🌏", 25)), "50 UTF-16 code units fit")
	require.False(t, name(strings.Repeat("🌏", 26)), "52 UTF-16 code units do not")
	require.True(t, name(strings.Repeat("a", 50)))
	require.False(t, name(strings.Repeat("a", 51)))
	require.True(t, name("Production"))
	require.False(t, name(" Production "))
	require.False(t, name("Production "))

	description := environmentStringValidator(t, "description")
	require.True(t, description(strings.Repeat("a", 10240)))
	require.False(t, description(strings.Repeat("a", 10241)))
	require.False(t, description(" text "))
	require.True(t, description(""))
}

// Octopus answers a tag by its IDs as its canonical name, and answers a tag name in the tag set's own
// case. A configuration holding either of those forms never matched the state.
func TestEnvironmentTags(t *testing.T) {
	t.Parallel()
	name, id := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha), ""
	config := func(tags string) string {
		return fmt.Sprintf(`
resource "octopusdeploy_tag_set" "tags" {
  name   = %q
  scopes = ["Environment"]
  type   = "MultiSelect"
}
resource "octopusdeploy_tag" "one" {
  name       = "One"
  color      = "#333333"
  tag_set_id = octopusdeploy_tag_set.tags.id
}
resource "octopusdeploy_tag" "two" {
  name       = "Two"
  color      = "#444444"
  tag_set_id = octopusdeploy_tag_set.tags.id
}
resource "octopusdeploy_environment" "test" {
  depends_on       = [octopusdeploy_tag.one, octopusdeploy_tag.two]
  name             = %q
  environment_tags = [%s]
}
`, name, name, tags)
	}
	// Octopus keeps the tags in a set, so the answer holds them in an order of its own.
	holdsTags := func(expected ...string) resource.TestCheckFunc {
		return holdsEnvironment(t, &id, func(document map[string]any) error {
			actual, ok := document["EnvironmentTags"].([]any)
			if !ok {
				return fmt.Errorf("Octopus holds no tags: %v", document["EnvironmentTags"])
			}
			missing := map[string]bool{}
			for _, tag := range expected {
				missing[tag] = true
			}
			if len(actual) != len(expected) {
				return fmt.Errorf("Octopus holds %v, expected %v", actual, expected)
			}
			for _, tag := range actual {
				name, ok := tag.(string)
				if !ok || !missing[name] {
					return fmt.Errorf("Octopus holds %v, expected %v", actual, expected)
				}
				delete(missing, name)
			}
			if len(missing) != 0 {
				return fmt.Errorf("Octopus holds %v, expected %v", actual, expected)
			}
			return nil
		})
	}
	environmentTest(t,
		resource.TestStep{
			Config: config(fmt.Sprintf("%q", name+"/One")),
			Check: resource.ComposeTestCheckFunc(
				saveEnvironmentID(&id),
				resource.TestCheckResourceAttr(environmentAddress, "environment_tags.#", "1"),
				holdsTags(name+"/One"),
			),
		},
		resource.TestStep{
			Config: config(fmt.Sprintf("%q, %q", name+"/One", name+"/Two")),
			Check: resource.ComposeTestCheckFunc(
				resource.TestCheckResourceAttr(environmentAddress, "environment_tags.#", "2"),
				holdsTags(name+"/One", name+"/Two"),
			),
		},
		// The plan is empty after this apply, which is only true while the state keeps the
		// configured spelling. Octopus answers the tag set's own.
		resource.TestStep{
			Config: config(fmt.Sprintf("%q", strings.ToUpper(name)+"/ONE")),
			Check:  holdsTags(name + "/One"),
		},
		// An empty set removes the tags.
		resource.TestStep{
			Config: config(""),
			Check: resource.ComposeTestCheckFunc(
				resource.TestCheckResourceAttr(environmentAddress, "environment_tags.#", "0"),
				holdsTags(),
			),
		},
	)
}

// Octopus answers a space ID in its own case, and a configuration that spells it differently ended in
// an inconsistent result. The provider keeps the configured case, and only a move beyond the case
// replaces the environment.
func TestAccEnvironmentKeepsTheConfiguredSpaceIDCase(t *testing.T) {
	t.Parallel()
	name, id := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha), ""
	lowerSpace := strings.ToLower(octoClient.GetSpaceID())
	require.NotEqual(t, octoClient.GetSpaceID(), lowerSpace, "the space ID has upper-case letters to keep")
	environmentTest(t,
		resource.TestStep{
			Config: environmentResourceConfig(name, fmt.Sprintf("space_id = %q", lowerSpace)),
			Check: resource.ComposeTestCheckFunc(
				saveEnvironmentID(&id),
				resource.TestCheckResourceAttr(environmentAddress, "space_id", lowerSpace),
				holdsEnvironment(t, &id, func(document map[string]any) error {
					if document["SpaceId"] != octoClient.GetSpaceID() {
						return fmt.Errorf("Octopus holds SpaceId %v", document["SpaceId"])
					}
					return nil
				}),
			),
		},
		// This update stays in the space, and the state keeps the configured case.
		resource.TestStep{
			Config:           environmentResourceConfig(name, fmt.Sprintf("space_id = %q", lowerSpace), `description = "changed"`),
			ConfigPlanChecks: environmentPlan(plancheck.ResourceActionUpdate),
			Check:            resource.TestCheckResourceAttr(environmentAddress, "space_id", lowerSpace),
		},
	)
}

func TestAccEnvironmentImport(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	incorrect := regexp.MustCompile(`Incorrect\s+Import\s+Identifier`)
	environmentTest(t,
		resource.TestStep{Config: environmentResourceConfig(name)},
		resource.TestStep{
			ResourceName:      environmentAddress,
			ImportState:       true,
			ImportStateVerify: true,
			ImportStateIdFunc: func(s *terraform.State) (string, error) {
				return s.RootModule().Resources[environmentAddress].Primary.ID, nil
			},
		},
		resource.TestStep{
			ResourceName:      environmentAddress,
			ImportState:       true,
			ImportStateVerify: true,
			ImportStateIdFunc: func(s *terraform.State) (string, error) {
				return octoClient.GetSpaceID() + ":" + s.RootModule().Resources[environmentAddress].Primary.ID, nil
			},
		},
		resource.TestStep{ResourceName: environmentAddress, ImportState: true, ImportStateId: "Environments-abc", ExpectError: incorrect},
		resource.TestStep{ResourceName: environmentAddress, ImportState: true, ImportStateId: "../lifecycles/Environments-1", ExpectError: incorrect},
		resource.TestStep{ResourceName: environmentAddress, ImportState: true, ImportStateId: "Spaces-1:Environments-1:2", ExpectError: incorrect},
		resource.TestStep{ResourceName: environmentAddress, ImportState: true, ImportStateId: ":Environments-1", ExpectError: incorrect},
		resource.TestStep{ResourceName: environmentAddress, ImportState: true, ImportStateId: "Environments-1:", ExpectError: incorrect},
	)
}

// The environment was deleted behind Terraform's back, and the destroy failed on the 404.
func TestAccEnvironmentDeletedBeforeTheDestroy(t *testing.T) {
	t.Parallel()
	name, id := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha), ""
	environmentTest(t,
		resource.TestStep{Config: environmentResourceConfig(name), Check: saveEnvironmentID(&id)},
		resource.TestStep{
			Config: "# the environment is gone",
			ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
				plancheck.ExpectResourceAction(environmentAddress, plancheck.ResourceActionDestroy),
				betweenPlanAndApply(func() error {
					return environments.DeleteByID(octoClient, octoClient.GetSpaceID(), id)
				}),
			}},
			Check: func(*terraform.State) error {
				if _, err := environments.GetByID(octoClient, octoClient.GetSpaceID(), id); !errors.IsNotFound(err) {
					return fmt.Errorf("expected the environment to be gone, got %v", err)
				}
				return nil
			},
		},
	)
}

// environmentStringValidator runs every validator of a string attribute of the environment schema.
func environmentStringValidator(t *testing.T, attribute string) func(string) bool {
	t.Helper()
	attributeSchema, ok := schemas.EnvironmentSchema{}.GetResourceSchema().Attributes[attribute].(resourceSchema.StringAttribute)
	require.True(t, ok, "%s is a string attribute", attribute)
	require.NotEmpty(t, attributeSchema.Validators, "%s has validators", attribute)
	return func(value string) bool {
		response := &validator.StringResponse{}
		for _, v := range attributeSchema.Validators {
			v.ValidateString(context.Background(), validator.StringRequest{Path: path.Root(attribute), ConfigValue: types.StringValue(value)}, response)
		}
		return !response.Diagnostics.HasError()
	}
}

func TestEnvironmentTagsValidator(t *testing.T) {
	tags := func(values ...attr.Value) bool {
		attributeSchema, ok := schemas.EnvironmentSchema{}.GetResourceSchema().Attributes["environment_tags"].(resourceSchema.SetAttribute)
		require.True(t, ok)
		require.NotEmpty(t, attributeSchema.Validators)
		response := &validator.SetResponse{}
		for _, v := range attributeSchema.Validators {
			v.ValidateSet(context.Background(), validator.SetRequest{Path: path.Root("environment_tags"), ConfigValue: types.SetValueMust(types.StringType, values)}, response)
		}
		return !response.Diagnostics.HasError()
	}
	require.True(t, tags(types.StringValue("Region/APAC")))
	require.True(t, tags(types.StringValue("region/apac")), "the provider keeps the configured case")
	require.True(t, tags(), "an empty set removes the tags")
	require.False(t, tags(types.StringValue("")))
	require.False(t, tags(types.StringValue("\t")))
	require.False(t, tags(types.StringValue("TagSets-1/Tags-1")))
	require.False(t, tags(types.StringValue("tagsets-1/tags-1")))
	require.False(t, tags(types.StringValue("Region/APAC"), types.StringValue("")))
	require.False(t, tags(types.StringNull()), "a null element is refused by the schema")
}

func TestEnvironmentImportID(t *testing.T) {
	for id, valid := range map[string]bool{
		"Environments-1":               true,
		"environments-1":               true,
		"Spaces-2:Environments-1":      true,
		"spaces-2:environments-1":      true,
		"":                             false,
		"Environments-abc":             false,
		"Environments-1:2":             false,
		"Spaces-2:Environments-1:2":    false,
		":Environments-1":              false,
		"Environments-1:":              false,
		"Spaces-2:":                    false,
		":Environments-":               false,
		"../lifecycles/Environments-1": false,
		"Spaces-2:../lifecycles/1":     false,
		"projects/Environments-1":      false,
		"Environments-1/2":             false,
	} {
		require.Equal(t, valid, environmentImportID.MatchString(id), "%q", id)
	}
}
