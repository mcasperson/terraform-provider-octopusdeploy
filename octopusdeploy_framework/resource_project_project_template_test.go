package octopusdeploy_framework

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/require"
)

// testProjectTemplate is a Platform Hub project template in a repository on this machine.
type testProjectTemplate struct {
	t       *testing.T
	git     *localGitServer
	slug    string
	managed bool
}

const testProjectTemplatePath = "platformhub/refs%2Fheads%2Fmain/projecttemplates"

func hubRequest(t *testing.T, method, path string, body any) map[string]any {
	t.Helper()
	var content io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		require.NoError(t, err)
		content = strings.NewReader(string(encoded))
	}
	request, err := http.NewRequest(method, "/api/"+path, content)
	require.NoError(t, err)
	response, err := octoClient.HttpSession().DoRawRequest(request)
	require.NoError(t, err)
	defer response.Body.Close()
	answer, err := io.ReadAll(response.Body)
	require.NoError(t, err)
	require.Less(t, response.StatusCode, 300, "%s %s: %s", method, path, answer)
	document := map[string]any{}
	if strings.HasPrefix(strings.TrimSpace(string(answer)), "{") {
		require.NoError(t, json.Unmarshal(answer, &document))
	}
	return document
}

// newTestProjectTemplate points Platform Hub at a repository on this machine, and puts the old settings back when the test
// ends. Octopus never returns the password and asks for it again with a new address, so this only runs where the settings
// come from TestAccPlatformHubVersionControlUsernamePasswordSettingsBasic or need no password.
func newTestProjectTemplate(t *testing.T, managed bool) *testProjectTemplate {
	t.Helper()
	server := newLocalGitServer(t)
	TestAccPreCheck(t)

	before := hubRequest(t, http.MethodGet, "platformhub/versioncontrol", nil)
	// A full run points Platform Hub at a repository anyway, in TestAccPlatformHubVersionControlAnonymousSettingsBasic. Do
	// the same here, because that test can run later.
	if (before["Url"] == nil || before["Url"] == "") && flag.Lookup("test.run").Value.String() == "" {
		before = map[string]any{
			"Url": "https://github.com/acme/hello-world.git", "DefaultBranch": "main", "BasePath": ".octopus",
			"Credentials": map[string]any{"Type": "Anonymous"}, "ProtectedDefaultBranch": false, "ProtectedBranchNamePatterns": []string{},
		}
	}
	credentials, _ := before["Credentials"].(map[string]any)
	switch {
	case before["Url"] == nil || before["Url"] == "":
		t.Skip("Skipping: Platform Hub has no repository, and Octopus cannot return it to that state after the test")
	case credentials["Type"] == "Anonymous":
	case credentials["Username"] == "test-user":
		credentials["Password"] = map[string]any{"HasValue": true, "NewValue": "test-password"}
	default:
		t.Skip("Skipping: the password of the Platform Hub repository could not be put back after the test")
	}
	server.createRepository("hub")
	t.Cleanup(func() { hubRequest(t, http.MethodPut, "platformhub/versioncontrol", before) })
	hubRequest(t, http.MethodPut, "platformhub/versioncontrol", map[string]any{
		"Url": server.url + "/hub", "DefaultBranch": "main", "BasePath": ".octopus", "Credentials": credentials,
		"ProtectedDefaultBranch": false, "ProtectedBranchNamePatterns": []string{},
	})

	name := "gh311-" + strings.ToLower(acctest.RandStringFromCharSet(10, acctest.CharSetAlpha))
	template := &testProjectTemplate{t: t, git: server, slug: name, managed: managed}
	hubRequest(t, http.MethodPost, testProjectTemplatePath, map[string]any{"Name": name, "GitRef": "refs/heads/main", "UseManagedChannelsAndLifecycles": managed})
	// Octopus keeps the published versions, so at least take them away from the space
	t.Cleanup(func() { template.share() })
	return template
}

func (p *testProjectTemplate) request(method, path string, body map[string]any) {
	p.t.Helper()
	body["GitRef"], body["Slug"], body["TemplateSlug"] = "refs/heads/main", p.slug, p.slug
	hubRequest(p.t, method, testProjectTemplatePath+"/"+p.slug+path, body)
}

func (p *testProjectTemplate) setTenantedMode(mode string) {
	p.t.Helper()
	resources := []string{}
	if p.managed {
		resources = append(resources, "ChannelsAndLifecycles")
	}
	p.request(http.MethodPut, "", map[string]any{"Name": p.slug, "Steps": []any{}, "TenantedDeploymentMode": mode, "ManagedTemplateResources": resources})
}

// publish writes the parameters, given as name, control type and default, and publishes them as a version.
func (p *testProjectTemplate) publish(version string, parameters ...[3]string) {
	p.t.Helper()
	documents := []any{}
	// Without a default, Octopus only fills in the worker pool while the space has a single one, and other tests add more.
	for _, parameter := range append([][3]string{{"Worker.Pool", "WorkerPool", "WorkerPools-1"}}, parameters...) {
		values := []any{}
		if parameter[2] != "" {
			values = append(values, map[string]any{"Value": parameter[2], "Scope": map[string]any{}})
		}
		documents = append(documents, map[string]any{
			"Name": parameter[0], "Label": parameter[0], "HelpText": "", "Values": values,
			"DisplaySettings": map[string]string{"Octopus.ControlType": parameter[1]},
		})
	}
	p.request(http.MethodPut, "/parameters", map[string]any{"ParameterSet": map[string]any{"ProjectTemplateSlug": p.slug, "Parameters": documents}})
	p.request(http.MethodPut, "/deploymentprocess", map[string]any{"Steps": []any{map[string]any{
		"Name": "Run", "Slug": "run", "PackageRequirement": "LetOctopusDecide", "Condition": "Success", "StartTrigger": "StartAfterPrevious", "Properties": map[string]any{},
		"Actions": []any{map[string]any{
			"Name": "Run", "Slug": "run", "ActionType": "Octopus.Script", "IsDisabled": false, "WorkerPoolVariable": "Worker.Pool",
			"Packages": []any{}, "Environments": []any{}, "ExcludedEnvironments": []any{}, "Channels": []any{}, "TenantTags": []any{},
			"Properties": map[string]string{
				"Octopus.Action.RunOnServer": "true", "Octopus.Action.Script.ScriptSource": "Inline",
				"Octopus.Action.Script.Syntax": "Bash", "Octopus.Action.Script.ScriptBody": "echo hi",
			},
		}},
	}}})
	p.request(http.MethodPost, "/versions", map[string]any{"Version": version})
	p.share("Spaces-1")
}

func (p *testProjectTemplate) share(spaces ...string) {
	p.t.Helper()
	p.request(http.MethodPost, "/share", map[string]any{"IndividuallySharedSpaceIds": append([]string{}, spaces...), "ShareToAllSpaces": false})
}

func (p *testProjectTemplate) attribute(mask, body string) string {
	return fmt.Sprintf(`
		  project_template = {
		    slug         = %q
		    version_mask = %q
		    %s
		  }`, p.slug, mask, body)
}

func serviceTemplate(t *testing.T) *testProjectTemplate {
	t.Helper()
	template := newTestProjectTemplate(t, false)
	template.publish("1.0.0", serviceParameters...)
	return template
}

var serviceParameters = [][3]string{
	{"Site.Name", "SingleLineText", ""},
	{"With.Default", "SingleLineText", "default"},
	{"App.Package", "Package", ""},
	{"Api.Key", "Sensitive", ""},
	{"Parent.Project", "Project", "Projects-0"},
}

const (
	servicePackage = `package_parameter_values = { "App.Package" = { package_id = "Acme.Web", feed_id = "feeds-builtin" } }` + "\n"
	serviceSecret  = `sensitive_parameter_values = { "Api.Key" = "s3cret" }` + "\n"
)

func serviceValues(site string) string {
	return servicePackage + serviceSecret + fmt.Sprintf(`parameter_values = { "Site.Name" = %q }`, site)
}

func boundServiceValues(site string) string {
	return servicePackage + fmt.Sprintf(`parameter_values = { "Site.Name" = %q, "Api.Key" = "#{Key}" }`, site)
}

// heldTemplateValues are the values in Octopus. A secret is answered as "<secret>".
func heldTemplateValues(t *testing.T, projectID string) map[string]string {
	t.Helper()
	path := "projects/" + projectID
	if project := octopusDocument(t, path, nil); project["IsVersionControlled"] == true {
		path += "/main"
	}
	values := map[string]string{}
	for _, item := range octopusDocument(t, path+"/template/parameters", nil)["ParameterValues"].([]any) {
		value := item.(map[string]any)
		switch value["Type"] {
		case "Package":
			values[value["Name"].(string)] = fmt.Sprintf("%v@%v", value["PackageId"], value["Feed"])
		case "Sensitive":
			values[value["Name"].(string)] = "<secret>"
		default:
			values[value["Name"].(string)] = fmt.Sprint(value["Value"])
		}
	}
	return values
}

func checkTemplateValues(t *testing.T, want map[string]string) resource.TestCheckFunc {
	return func(state *terraform.State) error {
		if held := heldTemplateValues(t, state.RootModule().Resources[projectSettingsPrefix].Primary.ID); !reflect.DeepEqual(held, want) {
			return fmt.Errorf("Octopus holds %v, want %v", held, want)
		}
		return nil
	}
}

func changeTemplateValues(t *testing.T, projectID string, values ...map[string]any) {
	t.Helper()
	hubRequest(t, http.MethodPut, "Spaces-1/projects/"+projectID+"/template/parameters", map[string]any{"ParameterValues": values})
}

// Issue #311: a project could not be created from a Platform Hub project template.
func TestAccProjectFromProjectTemplate(t *testing.T) {
	parallelExclusive(t, "platform_hub_version_control")
	template := serviceTemplate(t)
	name := projectSettingsName()
	config := func(values, more string) string {
		return projectSettingsConfig(name, template.attribute("1.X", values)+"\n"+more)
	}
	var id string
	saveID := func(state *terraform.State) error {
		id = state.RootModule().Resources[projectSettingsPrefix].Primary.ID
		return nil
	}
	sameID := func(state *terraform.State) error {
		if now := state.RootModule().Resources[projectSettingsPrefix].Primary.ID; now != id {
			return fmt.Errorf("the project was replaced: %s became %s", id, now)
		}
		return nil
	}
	want := map[string]string{"Site.Name": "one", "App.Package": "Acme.Web@feeds-builtin", "Api.Key": "<secret>"}

	runProjectSettingsTest(t,
		resource.TestStep{
			Config: config(serviceValues("one"), ""),
			Check: resource.ComposeTestCheckFunc(
				saveID, checkTemplateValues(t, want),
				resource.TestCheckResourceAttr(projectSettingsPrefix, "project_template.slug", template.slug),
				resource.TestCheckResourceAttr(projectSettingsPrefix, "project_template.package_parameter_values.App.Package.package_id", "Acme.Web"),
			),
		},
		resource.TestStep{
			ResourceName:            projectSettingsPrefix,
			ImportState:             true,
			ImportStateVerify:       true,
			ImportStateVerifyIgnore: []string{"project_template.sensitive_parameter_values"},
		},
		resource.TestStep{
			Config:           config(serviceValues("two"), `description = "changed"`),
			ConfigPlanChecks: expectProjectAction(plancheck.ResourceActionUpdate),
			Check: resource.ComposeTestCheckFunc(sameID, checkTemplateValues(t, map[string]string{
				"Site.Name": "two", "App.Package": "Acme.Web@feeds-builtin", "Api.Key": "<secret>",
			})),
		},
		// Changes made in Octopus: a configured value is put back, one that is not configured is kept, and so is the secret.
		resource.TestStep{
			PreConfig: func() {
				changeTemplateValues(t, id,
					map[string]any{"Name": "Site.Name", "Type": "String", "Value": "portal"},
					map[string]any{"Name": "With.Default", "Type": "String", "Value": "portal"},
					map[string]any{"Name": "App.Package", "Type": "Package", "PackageId": "Other", "Feed": "feeds-builtin"},
					map[string]any{"Name": "Api.Key", "Type": "Sensitive", "Value": map[string]any{"HasValue": true}},
				)
			},
			Config:           config(serviceValues("two"), `description = "changed"`),
			ConfigPlanChecks: expectProjectAction(plancheck.ResourceActionUpdate),
			Check: resource.ComposeTestCheckFunc(sameID, checkTemplateValues(t, map[string]string{
				"Site.Name": "two", "With.Default": "portal", "App.Package": "Acme.Web@feeds-builtin", "Api.Key": "<secret>",
			})),
		},
		// The secret becomes a variable
		resource.TestStep{
			Config: config(boundServiceValues("two"), ""),
			Check: checkTemplateValues(t, map[string]string{
				"Site.Name": "two", "With.Default": "portal", "App.Package": "Acme.Web@feeds-builtin", "Api.Key": "#{Key}",
			}),
		},
		// Leaving the attribute out keeps the link and the values, and it can be added again.
		resource.TestStep{
			Config: projectSettingsConfig(name, `description = "x"`),
			Check: resource.ComposeTestCheckFunc(sameID,
				resource.TestCheckNoResourceAttr(projectSettingsPrefix, "project_template.slug"),
				checkTemplateValues(t, map[string]string{
					"Site.Name": "two", "With.Default": "portal", "App.Package": "Acme.Web@feeds-builtin", "Api.Key": "#{Key}",
				})),
		},
		resource.TestStep{
			Config:           config(boundServiceValues("three"), ""),
			ConfigPlanChecks: expectProjectAction(plancheck.ResourceActionUpdate),
			Check:            sameID,
		},
	)
}

func TestAccProjectTemplateMistakesAreRefused(t *testing.T) {
	parallelExclusive(t, "platform_hub_version_control")
	template := serviceTemplate(t)
	name := projectSettingsName()
	config := func(values string) string { return projectSettingsConfig(name, template.attribute("1.X", values)) }
	noLifecycle := func(body string) string {
		return regexp.MustCompile(`(?m)^\s*lifecycle_id .*$`).ReplaceAllString(projectSettingsConfig(name, body), "")
	}
	refused := func(config, message string) resource.TestStep {
		return resource.TestStep{Config: config, ExpectError: regexp.MustCompile(strings.ReplaceAll(message, " ", `\s+`))}
	}

	runProjectSettingsTest(t,
		refused(noLifecycle(""), "Missing lifecycle_id"),
		refused(projectSettingsConfig(name, template.attribute("1.0.0", serviceValues("a"))), "must be a major version"),
		refused(config(serviceValues("")), "string length must be at least 1"),
		refused(config(servicePackage+serviceSecret+`parameter_values = { "Site.Name" = "a", "Api.Key" = "#{b}" }`), "Parameter with more than one value"),
		refused(projectSettingsConfig(name, template.attribute("1.X", serviceValues("a"))+template.git.block("app", "main")), "Secret in a version controlled project"),
		// These are only known to Octopus, after the project is created. The next apply replaces it.
		refused(config(servicePackage+`parameter_values = { "Site.Name" = "a", "Api.Key" = "plain" }`), "would store this value as plain text"),
		refused(config(servicePackage+serviceSecret+`parameter_values = { "Site.Name" = "a", "Nope" = "b" }`), "Nope"),
		resource.TestStep{Config: config(serviceValues("a"))},
		refused(config(servicePackage+serviceSecret), "Site.Name"),
		resource.TestStep{Config: config(serviceValues("a")), ConfigPlanChecks: expectProjectAction(plancheck.ResourceActionNoop)},
	)
}

// A project cannot be moved to another template, or be linked to one afterwards.
func TestAccProjectIsReplacedForAnotherProjectTemplate(t *testing.T) {
	parallelExclusive(t, "platform_hub_version_control")
	template := newTestProjectTemplate(t, false)
	template.publish("1.0.0", [3]string{"A", "SingleLineText", "a"})
	name := projectSettingsName()

	runProjectSettingsTest(t,
		resource.TestStep{Config: projectSettingsConfig(name, "")},
		resource.TestStep{
			Config:           projectSettingsConfig(name, template.attribute("1.X", "")),
			ConfigPlanChecks: expectProjectAction(plancheck.ResourceActionReplace),
		},
		// The slug ignores case
		resource.TestStep{
			Config:           strings.ReplaceAll(projectSettingsConfig(name, template.attribute("1.X", "")), template.slug, strings.ToUpper(template.slug)),
			ConfigPlanChecks: expectProjectAction(plancheck.ResourceActionUpdate),
		},
		resource.TestStep{
			Config:           strings.ReplaceAll(projectSettingsConfig(name, template.attribute("1.X", "")), template.slug, "another-template"),
			ExpectError:      regexp.MustCompile("another-template"),
			ConfigPlanChecks: expectProjectAction(plancheck.ResourceActionReplace),
		},
		resource.TestStep{Config: projectSettingsConfig(name, template.attribute("1.X", ""))},
	)
}

// The next version of the template can add and remove parameters, and Octopus refuses a value that is left over.
func TestAccProjectFollowsVersionsOfItsProjectTemplate(t *testing.T) {
	parallelExclusive(t, "platform_hub_version_control")
	template := newTestProjectTemplate(t, false)
	template.publish("1.0.0", [3]string{"A", "SingleLineText", ""}, [3]string{"B", "SingleLineText", "b"})
	name := projectSettingsName()
	config := func(mask, values string) string {
		return projectSettingsConfig(name, template.attribute(mask, "parameter_values = "+values))
	}
	var id string

	runProjectSettingsTest(t,
		resource.TestStep{
			Config: config("1.X", `{ A = "a" }`),
			Check: func(state *terraform.State) error {
				id = state.RootModule().Resources[projectSettingsPrefix].Primary.ID
				return nil
			},
		},
		resource.TestStep{
			PreConfig: func() {
				changeTemplateValues(t, id, map[string]any{"Name": "A", "Type": "String", "Value": "a"}, map[string]any{"Name": "B", "Type": "String", "Value": "portal"})
				template.publish("2.0.0", [3]string{"A", "SingleLineText", ""}, [3]string{"C", "SingleLineText", ""})
			},
			Config:           config("2.X", `{ A = "a", C = "c" }`),
			ConfigPlanChecks: expectProjectAction(plancheck.ResourceActionUpdate),
			Check:            checkTemplateValues(t, map[string]string{"A": "a", "C": "c"}),
		},
		// Nothing can be read from a template that is no longer shared, which must not look like a change.
		resource.TestStep{
			PreConfig:        func() { template.share() },
			Config:           config("2.X", `{ A = "a", C = "c" }`),
			ConfigPlanChecks: expectProjectAction(plancheck.ResourceActionNoop),
		},
	)
}

func TestAccProjectTemplateDecidesTenantedDeploymentMode(t *testing.T) {
	parallelExclusive(t, "platform_hub_version_control")
	template := newTestProjectTemplate(t, false)
	template.setTenantedMode("Tenanted")
	template.publish("1.0.0")
	name := projectSettingsName()
	mode := func(mode string) string {
		return projectSettingsConfig(name, template.attribute("1.X", "")+fmt.Sprintf("\ntenanted_deployment_participation = %q", mode))
	}

	runProjectSettingsTest(t,
		resource.TestStep{
			Config: projectSettingsConfig(name, template.attribute("1.X", "")),
			Check:  resource.TestCheckResourceAttr(projectSettingsPrefix, "tenanted_deployment_participation", "Tenanted"),
		},
		resource.TestStep{Config: mode("Untenanted"), ExpectError: regexp.MustCompile("The project template decides the tenanted deployment mode")},
		resource.TestStep{Config: mode("Tenanted")},
	)
}

// The template can manage the lifecycles. Octopus then answers a slug from the template instead of the configured ID.
func TestAccProjectTemplateManagesLifecycles(t *testing.T) {
	parallelExclusive(t, "platform_hub_version_control")
	requireProjectTemplateLifecycles(t)
	template := newTestProjectTemplate(t, true)
	template.publish("1.0.0", [3]string{"Envs", "Environments", ""})
	name := projectSettingsName()
	values := template.attribute("1.X", `parameter_values = { Envs = octopusdeploy_environment.test.id }`)
	environment := fmt.Sprintf(`
		resource "octopusdeploy_environment" "test" {
		  name = %q
		}`, name)
	withLifecycle := projectSettingsConfig(name, values) + environment
	withoutLifecycle := strings.Replace(withLifecycle, "lifecycle_id     = data.octopusdeploy_lifecycles.default.lifecycles[0].id", "", 1)
	require.NotEqual(t, withLifecycle, withoutLifecycle)

	runProjectSettingsTest(t,
		resource.TestStep{
			Config: withoutLifecycle,
			Check:  resource.TestCheckResourceAttr(projectSettingsPrefix, "lifecycle_id", "default"),
		},
		resource.TestStep{
			Config: withLifecycle,
			Check:  resource.TestCheckResourceAttrPair(projectSettingsPrefix, "lifecycle_id", "data.octopusdeploy_lifecycles.default", "lifecycles.0.id"),
		},
	)
}

// A version controlled project keeps the values in its repository.
func TestAccVersionControlledProjectFromProjectTemplate(t *testing.T) {
	parallelExclusive(t, "platform_hub_version_control")
	template := serviceTemplate(t)
	template.git.createRepository("app")
	name := projectSettingsName()
	config := func(site, more string) string {
		return projectSettingsConfig(name, template.attribute("1.X", boundServiceValues(site))+template.git.block("app", "main")+more)
	}
	want := func(site string) resource.TestCheckFunc {
		return checkTemplateValues(t, map[string]string{"Site.Name": site, "App.Package": "Acme.Web@feeds-builtin", "Api.Key": "#{Key}"})
	}
	var commits string
	saveCommits := func(*terraform.State) error {
		commits = template.git.commitCount("app", "main")
		return nil
	}

	runProjectSettingsTest(t,
		resource.TestStep{Config: config("one", ""), Check: want("one")},
		resource.TestStep{Config: config("two", ""), Check: resource.ComposeTestCheckFunc(want("two"), saveCommits)},
		// An update that changes no value is not a commit
		resource.TestStep{Config: config("two", "\ndescription = \"x\""), Check: func(*terraform.State) error {
			if now := template.git.commitCount("app", "main"); now != commits {
				return fmt.Errorf("the repository has %s commits, want %s", now, commits)
			}
			return nil
		}},
		resource.TestStep{Config: config("two", ""), Destroy: true},
		// Octopus connects only an empty project to a repository that already holds a configuration.
		resource.TestStep{Config: config("three", ""), Check: resource.ComposeTestCheckFunc(want("three"), func(*terraform.State) error {
			file := template.git.git(filepath.Join(template.git.root, "app"), "show", "main:.octopus/templated_project_values.ocl")
			if !strings.Contains(file, "three") {
				return fmt.Errorf("the repository does not hold the value:\n%s", file)
			}
			return nil
		})},
	)
}

// Octopus refuses to convert a project that holds a secret, so the value has to be replaced first.
func TestAccProjectFromProjectTemplateIsConvertedToCaC(t *testing.T) {
	parallelExclusive(t, "platform_hub_version_control")
	template := serviceTemplate(t)
	template.git.createRepository("app")
	name := projectSettingsName()

	runProjectSettingsTest(t,
		resource.TestStep{Config: projectSettingsConfig(name, template.attribute("1.X", serviceValues("one")))},
		resource.TestStep{
			Config:           projectSettingsConfig(name, template.attribute("1.X", boundServiceValues("two"))+template.git.block("app", "main")),
			ConfigPlanChecks: expectProjectAction(plancheck.ResourceActionUpdate),
			Check:            checkTemplateValues(t, map[string]string{"Site.Name": "two", "App.Package": "Acme.Web@feeds-builtin", "Api.Key": "#{Key}"}),
		},
	)
}

func TestAccDataSourceProjectsAnswersProjectTemplate(t *testing.T) {
	parallelExclusive(t, "platform_hub_version_control")
	template := newTestProjectTemplate(t, false)
	template.publish("1.0.0")
	name := projectSettingsName()

	runProjectSettingsTest(t, resource.TestStep{
		Config: projectSettingsConfig(name, template.attribute("1.X", "")) + `
			data "octopusdeploy_projects" "test" {
			  ids  = [octopusdeploy_project.test.id]
			  take = 1
			}`,
		Check: resource.ComposeTestCheckFunc(
			resource.TestCheckResourceAttr("data.octopusdeploy_projects.test", "projects.0.project_template.slug", template.slug),
			resource.TestCheckResourceAttr("data.octopusdeploy_projects.test", "projects.0.project_template.version_mask", "1.X"),
		),
	})
}

func TestMergeProjectTemplateValues(t *testing.T) {
	text := func(name, value string) projectTemplateParameterValue {
		return projectTemplateParameterValue{Name: name, Type: parameterValueString, Value: value}
	}
	model := func(values map[string]string) *projectTemplateModel {
		elements := map[string]attr.Value{}
		for name, value := range values {
			elements[name] = types.StringValue(value)
		}
		return &projectTemplateModel{ParameterValues: types.MapValueMust(types.StringType, elements)}
	}
	held := projectTemplateParameters{
		Parameters: []projectTemplateParameter{
			{Name: "Configured"}, {Name: "Removed"}, {Name: "Portal"}, {Name: "Retyped", DisplaySettings: map[string]string{"Octopus.ControlType": "Package"}},
		},
		ParameterValues: []projectTemplateParameterValue{text("Configured", "a"), text("Removed", "a"), text("Portal", "a"), text("Retyped", "a"), text("Old", "a")},
	}

	values, err := mergeProjectTemplateValues(held, model(map[string]string{"Configured": "b"}), model(map[string]string{"Configured": "a", "Removed": "a"}))

	require.NoError(t, err)
	require.Equal(t, []projectTemplateParameterValue{text("Portal", "a"), text("Configured", "b")}, values)
}

func TestProjectTemplateValuesChanged(t *testing.T) {
	text := func(value string) []projectTemplateParameterValue {
		return []projectTemplateParameterValue{{Name: "A", Type: parameterValueString, Value: value}}
	}
	secret := func(value string) *projectTemplateModel {
		return &projectTemplateModel{SensitiveParameterValues: types.MapValueMust(types.StringType, map[string]attr.Value{"S": types.StringValue(value)})}
	}

	none := &projectTemplateModel{}
	require.False(t, projectTemplateValuesChanged(text("a"), text("a"), none, nil, false))
	require.True(t, projectTemplateValuesChanged(text("a"), text("b"), none, nil, false))
	require.True(t, projectTemplateValuesChanged(text("a"), nil, none, nil, false))
	// A repository rewrites the line endings
	require.False(t, projectTemplateValuesChanged(text("a\r\nb"), text("a\nb"), none, nil, true))
	require.True(t, projectTemplateValuesChanged(text("a\r\nb"), text("a\nb"), none, nil, false))
	require.False(t, projectTemplateValuesChanged(nil, nil, secret("a"), secret("a"), false))
	require.True(t, projectTemplateValuesChanged(nil, nil, secret("b"), secret("a"), false))
	require.True(t, projectTemplateValuesChanged(nil, nil, secret("a"), nil, false))
}

// requireProjectTemplateLifecycles skips the test on a server that lists project-template-lifecycles as disabled, such as
// 2027.0.13668: managed lifecycles need it there, and turning it on makes Octopus refuse to publish any template without
// an Environments parameter, which the other template tests rely on. A server that no longer lists the toggle has the
// feature.
func requireProjectTemplateLifecycles(t *testing.T) {
	t.Helper()
	TestAccPreCheck(t)
	configuration := Config{Client: octoClient}
	configuration.SetFeatureToggles(context.Background())
	if enabled, listed := configuration.FeatureToggles["project-template-lifecycles"]; listed && !enabled {
		t.Skip("project-template-lifecycles is not enabled on this Octopus Server")
	}
}
