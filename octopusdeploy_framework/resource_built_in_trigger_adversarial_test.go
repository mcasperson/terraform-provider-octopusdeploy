package octopusdeploy_framework

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/newclient"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/packages"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/projects"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/require"
)

// builtInTriggerProject is a project outside Terraform with the steps "one", which has the packages "one" and "", and
// "off", which is disabled. The slug of the project is its name.
type builtInTriggerProject struct {
	space           *TestSpace
	id              string
	first, second   string // channels
	action, primary string // IDs of step "one" and of its primary package
	edition         string // of PowerShell, as JSON
}

func newBuiltInTriggerProject(t *testing.T, space *TestSpace, name string) *builtInTriggerProject {
	t.Helper()
	type document = map[string]any
	session, root := space.Client.HttpSession(), "/api/"+space.ID
	feed, err := findBuiltInFeed(space.Client, space.ID)
	require.NoError(t, err)
	project, err := newclient.Post[projects.Project](session, root+"/projects", document{
		"Name": name, "LifecycleId": space.LifecycleID, "ProjectGroupId": space.ProjectGroupID,
	})
	require.NoError(t, err)
	// A create ignores the edition.
	fields, err := getProjectFields(space.Client, space.ID, project.ID)
	require.NoError(t, err)
	fields.fields["DefaultPowerShellEdition"] = json.RawMessage(`"Core"`)
	_, err = writeReleaseCreation(space.Client, space.ID, fields, nil)
	require.NoError(t, err)

	step := func(name string, disabled bool) document {
		watched := func(name string) document {
			return document{"Name": name, "PackageId": "package", "FeedId": feed.ID, "AcquisitionLocation": "Server", "Properties": document{}}
		}
		return document{"Name": name, "Actions": []any{document{
			"Name": name, "ActionType": "Octopus.Script", "IsDisabled": disabled, "Packages": []any{watched(name), watched("")},
			"Properties": document{"Octopus.Action.RunOnServer": "True", "Octopus.Action.Script.ScriptSource": "Package", "Octopus.Action.Script.ScriptFileName": "a.sh", "Octopus.Action.Package.FeedId": feed.ID, "Octopus.Action.Package.PackageId": "package"},
		}}}
	}
	path := root + "/projects/" + project.ID + "/deploymentprocesses"
	process, err := newclient.Get[document](session, path)
	require.NoError(t, err)
	(*process)["Steps"] = []any{step("one", false), step("off", true)}
	_, err = newclient.Put[document](session, path, process)
	require.NoError(t, err)

	result := &builtInTriggerProject{space: space, id: project.ID, edition: `"Core"`}
	for name, id := range map[string]*string{"first": &result.first, "second": &result.second} {
		channel, err := newclient.Post[struct{ Id string }](session, root+"/channels", document{"Name": name, "ProjectId": project.ID})
		require.NoError(t, err)
		*id = channel.Id
	}
	action := findWatchedAction(space.Client, space.ID, project, "one")
	require.NotNil(t, action)
	result.action = action.ID
	for _, item := range action.Packages {
		if item.Name == "" {
			result.primary = item.ID
		}
	}
	require.NotEmpty(t, result.primary)
	return result
}

// config watches a package of the project. The reference is left out when it is empty.
func (p *builtInTriggerProject) config(name, channel, action, reference string, extra ...string) string {
	if reference != "" {
		reference = fmt.Sprintf("package_reference = %q", reference)
	}
	return fmt.Sprintf(`
resource "octopusdeploy_built_in_trigger" %q {
  project_id = %q
  channel_id = %q
  release_creation_package = {
    deployment_action = %q
    %s
  }
  %s
}
`, name, p.id, channel, action, reference, strings.Join(extra, "\n  "))
}

func (p *builtInTriggerProject) read() (*projectFields, error) {
	return getProjectFields(p.space.Client, p.space.ID, p.id)
}

// set does what somebody does in the portal.
func (p *builtInTriggerProject) set(channel string) error {
	project, err := p.read()
	if err != nil {
		return err
	}
	var strategy *projects.ReleaseCreationStrategy
	if channel != "" {
		strategy = &projects.ReleaseCreationStrategy{ChannelID: channel, ReleaseCreationPackage: &packages.DeploymentActionPackage{DeploymentAction: "one", PackageReference: "one"}}
	}
	_, err = writeReleaseCreation(p.space.Client, p.space.ID, project, strategy)
	return err
}

// check takes the channel of the trigger, or an empty text when there must be no trigger.
func (p *builtInTriggerProject) check(channel string) resource.TestCheckFunc {
	return func(*terraform.State) error {
		project, err := p.read()
		if err != nil {
			return err
		}
		held := ""
		if project.AutoCreateRelease && project.ReleaseCreationStrategy != nil {
			held = project.ReleaseCreationStrategy.ChannelID
		}
		if held != channel {
			return fmt.Errorf("expected a trigger for channel %q, got %q", channel, held)
		}
		if edition := string(project.fields["DefaultPowerShellEdition"]); edition != p.edition {
			return fmt.Errorf("the edition of PowerShell changed to %s", edition)
		}
		return nil
	}
}

// runBuiltInTriggerTest uses the space of the provider, and expects that a destroy switches the triggers off.
func runBuiltInTriggerTest(t *testing.T, project *builtInTriggerProject, steps ...resource.TestStep) {
	t.Helper()
	for i := range steps {
		if steps[i].Config != "" {
			steps[i].Config = project.space.ProviderConfig() + steps[i].Config
		}
	}
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             project.check(""),
		Steps:                    steps,
	})
}

// The create and the destroy of a renamed trigger can run in any order, and with create_before_destroy the destroy is
// always the last. The trigger was off afterwards, and the apply did not always report it.
func TestAccBuiltInTriggerSurvivesAReplacement(t *testing.T) {
	t.Parallel()
	project := newBuiltInTriggerProject(t, NewTestSpace(t), "project")
	keep := "lifecycle { create_before_destroy = true }"
	deprecated := fmt.Sprintf(`
resource "octopusdeploy_project_auto_create_release" "test" {
  space_id              = %q
  deployment_process_id = "deploymentprocess-%s"
  channel_id            = %q
  release_creation_package {
    deployment_action = "one"
    package_reference = "one"
  }
}
`, project.space.ID, project.id, project.first)
	steps := []resource.TestStep{
		{Config: deprecated, Check: project.check(project.first)},
	}
	for i, extra := range []string{"", "", keep, keep, keep} {
		steps = append(steps, resource.TestStep{
			Config: project.config(fmt.Sprintf("test%d", i), project.first, "one", "one", extra),
			Check:  project.check(project.first),
		})
	}
	runBuiltInTriggerTest(t, project, steps...)
}

// Every write of the resource cleared the edition of PowerShell, which the client library does not know. project.check
// looks at it after each step and after the destroy.
func TestAccBuiltInTriggerChangesNothingElseInTheProject(t *testing.T) {
	t.Parallel()
	project := newBuiltInTriggerProject(t, NewTestSpace(t), "project")
	runBuiltInTriggerTest(t, project,
		resource.TestStep{Config: project.config("test", project.first, "one", "one"), Check: project.check(project.first)},
		resource.TestStep{Config: project.config("test", project.second, "one", ""), Check: project.check(project.second)},
	)
}

// Both resources read the project and write it back, and one undid the other.
func TestAccBuiltInTriggerWithAnotherSettingOfTheProject(t *testing.T) {
	t.Parallel()
	space := NewTestSpace(t)
	config := ""
	checks := []resource.TestCheckFunc{}
	var project *builtInTriggerProject
	for i := range 4 {
		project = newBuiltInTriggerProject(t, space, fmt.Sprintf("project%d", i))
		held := project
		config += project.config(fmt.Sprintf("test%d", i), project.first, "one", "one") + fmt.Sprintf(`
resource "octopusdeploy_project_versioning_strategy" "test%d" {
  space_id   = %q
  project_id = %q
  template   = "7.0.i"
}
`, i, space.ID, project.id)
		checks = append(checks, func(*terraform.State) error {
			fields, err := held.read()
			if err != nil {
				return err
			}
			if !fields.AutoCreateRelease || fields.VersioningStrategy == nil || fields.VersioningStrategy.Template != "7.0.i" {
				return fmt.Errorf("%s lost a setting: trigger %t, versioning %v", held.id, fields.AutoCreateRelease, fields.VersioningStrategy)
			}
			return nil
		})
	}
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps:                    []resource.TestStep{{Config: space.ProviderConfig() + config, Check: resource.ComposeAggregateTestCheckFunc(checks...)}},
	})
}

// Octopus stores these and answers other values, so the trigger was active and the apply failed.
func TestAccBuiltInTriggerRefusesValuesThatOctopusRewrites(t *testing.T) {
	t.Parallel()
	project := newBuiltInTriggerProject(t, NewTestSpace(t), "project")
	refused := func(config, message string) resource.TestStep {
		return resource.TestStep{Config: config, ExpectError: regexp.MustCompile(message)}
	}
	unchanged := func(step resource.TestStep) resource.TestStep {
		step.PreConfig = func() {
			if err := project.check("")(nil); err != nil {
				t.Errorf("a refused trigger was written: %s", err)
			}
		}
		return step
	}
	runBuiltInTriggerTest(t, project,
		refused(project.config("test", project.first, "one", project.primary), `ID of a Package Reference`),
		unchanged(refused(project.config("test", project.first, "one", "one", `release_creation_package_step_id = "another"`), `Not the ID of the Watched Action`)),
		unchanged(refused(project.config("test", project.first, "", "one"), `string length must be at\s+least 1`)),
		// Both name the action in a way that Octopus answers differently.
		unchanged(resource.TestStep{Config: project.config("test", project.first, project.action, "one"), Check: project.check(project.first)}),
		resource.TestStep{Config: project.config("test", project.second, "one", "one", `release_creation_package_step_id = ""`), Check: project.check(project.second)},
	)
}

func TestAccBuiltInTriggerRefusesTwoTriggersThatDiffer(t *testing.T) {
	t.Parallel()
	project := newBuiltInTriggerProject(t, NewTestSpace(t), "project")
	one := project.config("test", project.first, "one", "one")
	runBuiltInTriggerTest(t, project,
		resource.TestStep{Config: one + project.config("other", project.second, "one", "one"), ExpectError: regexp.MustCompile(`Conflicting Built-In Triggers`)},
		resource.TestStep{PreConfig: func() { require.NoError(t, project.check("")(nil)) }, Config: one, Check: project.check(project.first)},
	)
}

// Somebody switched the trigger off after the plan was made. An update switched it on again.
func TestAccBuiltInTriggerThatWasSwitchedOffStaysOff(t *testing.T) {
	t.Parallel()
	project := newBuiltInTriggerProject(t, NewTestSpace(t), "project")
	changed := project.config("test", project.second, "one", "one")
	runBuiltInTriggerTest(t, project,
		resource.TestStep{Config: project.config("test", project.first, "one", "one")},
		resource.TestStep{
			Config: changed,
			ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
				plancheck.ExpectResourceAction(builtInTriggerType+".test", plancheck.ResourceActionUpdate),
				betweenPlanAndApply(func() error { return project.set("") }),
			}},
			ExpectError: regexp.MustCompile(`Built-In Trigger Was Switched Off`),
		},
		resource.TestStep{
			PreConfig: func() { require.NoError(t, project.check("")(nil)) },
			Config:    changed,
			ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
				plancheck.ExpectResourceAction(builtInTriggerType+".test", plancheck.ResourceActionCreate),
			}},
			Check: project.check(project.second),
		},
	)
}

// The slug became the ID in the state, so the next plan replaced the trigger.
func TestAccBuiltInTriggerImportStoresTheIDOfTheProject(t *testing.T) {
	t.Parallel()
	project := newBuiltInTriggerProject(t, NewTestSpace(t), "project")
	steps := []resource.TestStep{{Config: project.config("test", project.first, "one", "one")}}
	for _, id := range []string{"project", strings.ToLower(project.id), project.space.ID + ":" + project.id} {
		steps = append(steps, resource.TestStep{
			ResourceName:                         builtInTriggerType + ".test",
			ImportState:                          true,
			ImportStateId:                        id,
			ImportStateVerify:                    true,
			ImportStateVerifyIdentifierAttribute: "project_id",
		})
	}
	runBuiltInTriggerTest(t, project, steps...)
}

func TestBuiltInTriggerWarnsAboutAnInactiveTrigger(t *testing.T) {
	project, action := &projects.Project{}, &watchedAction{Name: "one"}
	require.Empty(t, inactiveTriggerWarning(project, action))
	require.Empty(t, inactiveTriggerWarning(project, nil))
	action.IsDisabled = true
	require.Contains(t, inactiveTriggerWarning(project, action), `Step "one"`)
	project.IsDisabled = true
	require.Contains(t, inactiveTriggerWarning(project, nil), "is disabled")
}

func TestReleaseCreationRequestKeepsWhatTheClientDoesNotKnow(t *testing.T) {
	var project projectFields
	require.NoError(t, json.Unmarshal([]byte(`{"Id": "Projects-1", "Name": "a", "LifecycleId": "Lifecycles-1", "ProjectGroupId": "ProjectGroups-1", "AutoCreateRelease": true, "DefaultPowerShellEdition": "Core", "Future": [1], "VersioningStrategy": {"Template": "1"}}`), &project))
	require.Equal(t, "Projects-1", project.ID)

	request, err := json.Marshal(releaseCreationRequest(&project, nil))
	require.NoError(t, err)
	// Octopus keeps the versioning strategy when the request leaves it out.
	require.JSONEq(t, `{"Id": "Projects-1", "Name": "a", "LifecycleId": "Lifecycles-1", "ProjectGroupId": "ProjectGroups-1", "AutoCreateRelease": false, "ReleaseCreationStrategy": null, "DefaultPowerShellEdition": "Core", "Future": [1]}`, string(request))
}

func TestReleaseCreationWritesAreRememberedPerProject(t *testing.T) {
	config := &Config{}
	settings := releaseCreationSettings{"Channels-1", "one", ""}
	require.NoError(t, config.claimReleaseCreation("Projects-1", settings))
	require.NoError(t, config.claimReleaseCreation("projects-1", releaseCreationSettings{"channels-1", "one", ""}))
	require.NoError(t, config.claimReleaseCreation("Projects-2", releaseCreationSettings{}))
	require.Error(t, config.claimReleaseCreation("Projects-1", releaseCreationSettings{"Channels-1", "One", ""}))

	require.False(t, config.releaseCreationWasWritten("Projects-1") || config.releaseCreationWasCleared("Projects-1"))
	config.recordReleaseCreationWrite("Projects-1", false)
	require.True(t, config.releaseCreationWasCleared("projects-1"))
	config.recordReleaseCreationWrite("projects-1", true)
	require.True(t, config.releaseCreationWasWritten("Projects-1"))
	require.False(t, config.releaseCreationWasCleared("Projects-1"))
}
