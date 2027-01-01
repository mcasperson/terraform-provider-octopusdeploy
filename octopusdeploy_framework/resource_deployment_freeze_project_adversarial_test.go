package octopusdeploy_framework

import (
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/newclient"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
	"github.com/stretchr/testify/require"
)

const freezeScopeAddress = "octopusdeploy_deployment_freeze_project.test"

// freezeScopeTest has two projects and two environments.
type freezeScopeTest struct {
	*freezeTest
	space        *TestSpace
	projects     []string
	environments []string
}

func newFreezeScopeTest(t *testing.T) *freezeScopeTest {
	return &freezeScopeTest{freezeTest: newFreezeTest(t), space: NewTestSpace(t)}
}

func (f *freezeScopeTest) with(scopes string) string {
	return providerSpaceConfig(f.space.ID) + f.config("start = \"2040-01-01T00:00:00Z\"\nend = \"2040-01-02T00:00:00Z\"") + fmt.Sprintf(`
resource "octopusdeploy_environment" "test" {
  count = 2
  name  = "Environment ${count.index}"
}
resource "octopusdeploy_project" "test" {
  count            = 2
  name             = "Project ${count.index}"
  lifecycle_id     = %q
  project_group_id = %q
}
`, f.space.LifecycleID, f.space.ProjectGroupID) + scopes
}

func freezeScope(name, project, environments, extra string) string {
	return fmt.Sprintf(`
resource "octopusdeploy_deployment_freeze_project" %q {
  deploymentfreeze_id = octopusdeploy_deployment_freeze.test.id
  project_id          = %s
  environment_ids     = [%s]
  %s
}
`, name, project, environments, extra)
}

const (
	firstProject      = "octopusdeploy_project.test[0].id"
	secondProject     = "octopusdeploy_project.test[1].id"
	firstEnvironment  = "octopusdeploy_environment.test[0].id"
	secondEnvironment = "octopusdeploy_environment.test[1].id"
)

// holds checks the scopes in Octopus. Each one is written as the index of a project, a colon and those of its environments.
func (f *freezeScopeTest) holds(want ...string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		if err := f.saveID(s); err != nil {
			return err
		}
		f.projects, f.environments = nil, nil
		for index := range 2 {
			f.projects = append(f.projects, s.RootModule().Resources[fmt.Sprintf("octopusdeploy_project.test.%d", index)].Primary.ID)
			f.environments = append(f.environments, s.RootModule().Resources[fmt.Sprintf("octopusdeploy_environment.test.%d", index)].Primary.ID)
		}
		freeze, err := getDeploymentFreeze(octoClient, f.id)
		if err != nil {
			return err
		}
		var got []string
		for project, environments := range freeze.ProjectEnvironmentScope {
			indexes := ""
			for index, id := range f.environments {
				if slices.Contains(environments, id) {
					indexes += fmt.Sprint(index)
				}
			}
			got = append(got, fmt.Sprintf("%d:%s", slices.Index(f.projects, project), indexes))
		}
		slices.Sort(got)
		if !slices.Equal(got, want) {
			return fmt.Errorf("the freeze should have the scopes %v, got %v", want, got)
		}
		return nil
	}
}

func freezeScopeAction(action plancheck.ResourceActionType) resource.ConfigPlanChecks {
	return resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(freezeScopeAddress, action)}}
}

// Octopus answers its own spelling of an ID. The scope was then not found: the apply failed, and a destroy reported success
// and left the project frozen.
func TestAccDeploymentFreezeProjectIDsInAnotherCase(t *testing.T) {
	t.Parallel()
	f := newFreezeScopeTest(t)
	config := f.with(freezeScope("test", "lower("+firstProject+")", "upper("+secondEnvironment+"), "+firstEnvironment+", "+firstEnvironment, ""))
	f.run(t,
		resource.TestStep{Config: config, Check: f.holds("0:01")},
		resource.TestStep{Config: config, ConfigPlanChecks: freezeScopeAction(plancheck.ResourceActionNoop)},
		resource.TestStep{
			Config:           strings.Replace(config, "octopusdeploy_deployment_freeze.test.id", "lower(octopusdeploy_deployment_freeze.test.id)", 1),
			ConfigPlanChecks: freezeScopeAction(plancheck.ResourceActionUpdate),
			Check:            f.holds("0:01"),
		},
		resource.TestStep{Config: f.with(""), Check: f.holds()},
	)
}

// The destroy comes last with create_before_destroy, and removed the scope that was just written.
func TestAccDeploymentFreezeProjectSurvivesItsReplacement(t *testing.T) {
	t.Parallel()
	f := newFreezeScopeTest(t)
	config := f.with(freezeScope("test", firstProject, firstEnvironment, "lifecycle {\ncreate_before_destroy = true\n}"))
	f.run(t,
		resource.TestStep{Config: config, Check: f.holds("0:0")},
		resource.TestStep{Config: config, Taint: []string{freezeScopeAddress}, ConfigPlanChecks: freezeScopeAction(plancheck.ResourceActionCreateBeforeDestroy), Check: f.holds("0:0")},
		resource.TestStep{Config: f.with(""), Check: f.holds()},
	)
}

// A replacement removed the old scope before Octopus refused the new one.
func TestAccDeploymentFreezeProjectMovesInPlace(t *testing.T) {
	t.Parallel()
	f := newFreezeScopeTest(t)
	f.run(t,
		resource.TestStep{Config: f.with(freezeScope("test", firstProject, firstEnvironment, "")), Check: f.holds("0:0")},
		resource.TestStep{Config: f.with(freezeScope("test", `"Projects-999999999"`, firstEnvironment, "")), ExpectError: regexp.MustCompile(`do\s+not\s+exist`)},
		resource.TestStep{
			PreConfig: func() {
				freeze, err := getDeploymentFreeze(octoClient, f.id)
				require.NoError(t, err)
				require.Contains(t, freeze.ProjectEnvironmentScope, f.projects[0], "the project should still be frozen")
			},
			Config:           f.with(freezeScope("test", secondProject, secondEnvironment, "")),
			ConfigPlanChecks: freezeScopeAction(plancheck.ResourceActionUpdate),
			Check:            f.holds("1:1"),
		},
		// Two resources that swap their projects must not remove the scope of each other.
		resource.TestStep{Config: f.with(freezeScope("test", secondProject, secondEnvironment, "") + freezeScope("other", firstProject, firstEnvironment, "")), Check: f.holds("0:0", "1:1")},
		resource.TestStep{Config: f.with(freezeScope("test", firstProject, secondEnvironment, "") + freezeScope("other", secondProject, firstEnvironment, "")), Check: f.holds("0:1", "1:0")},
	)
}

// Only the environments of the last resource were frozen, and every apply changed which ones.
func TestAccDeploymentFreezeProjectRefusesASecondScope(t *testing.T) {
	t.Parallel()
	f := newFreezeScopeTest(t)
	first := freezeScope("test", firstProject, firstEnvironment, "")
	f.run(t,
		resource.TestStep{Config: f.with(first), Check: f.holds("0:0")},
		resource.TestStep{Config: f.with(first + freezeScope("other", "lower("+firstProject+")", secondEnvironment, "")), ExpectError: regexp.MustCompile(`another\s+resource\s+gives\s+project`)},
		resource.TestStep{Config: f.with(first), ConfigPlanChecks: freezeScopeAction(plancheck.ResourceActionNoop), Check: f.holds("0:0")},
	)
}

func TestAccDeploymentFreezeProjectDrift(t *testing.T) {
	t.Parallel()
	f := newFreezeScopeTest(t)
	config := f.with(freezeScope("test", firstProject, firstEnvironment+", "+secondEnvironment, ""))
	setScope := func(scope func() map[string]any) func() {
		return func() {
			f.change(t, func(document map[string]any) { document["ProjectEnvironmentScope"] = scope() })
		}
	}
	f.run(t,
		resource.TestStep{Config: config, Check: f.holds("0:01")},
		resource.TestStep{
			PreConfig: setScope(func() map[string]any {
				return map[string]any{f.projects[0]: []string{f.environments[1], f.environments[0]}}
			}),
			Config:           config,
			ConfigPlanChecks: freezeScopeAction(plancheck.ResourceActionNoop),
		},
		resource.TestStep{
			PreConfig: setScope(func() map[string]any {
				return map[string]any{f.projects[1]: []string{f.environments[0]}}
			}),
			Config: config,
			// The ID stays known, so that what depends on it does not change.
			ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
				plancheck.ExpectResourceAction(freezeScopeAddress, plancheck.ResourceActionUpdate),
				plancheck.ExpectKnownValue(freezeScopeAddress, tfjsonpath.New("id"), knownvalue.NotNull()),
			}},
			Check: f.holds("0:01", "1:0"),
		},
	)
}

func TestAccDeploymentFreezeProjectImport(t *testing.T) {
	t.Parallel()
	f := newFreezeScopeTest(t)
	config := f.with(freezeScope("test", firstProject, firstEnvironment+", "+secondEnvironment, ""))
	imported := func(id func() string, want string) resource.TestStep {
		step := resource.TestStep{Config: config, ResourceName: freezeScopeAddress, ImportState: true, ImportStateIdFunc: func(*terraform.State) (string, error) { return id(), nil }}
		if want == "" {
			step.ImportStateVerify = true
		} else {
			step.ExpectError = regexp.MustCompile(strings.ReplaceAll(want, " ", `\s+`))
		}
		return step
	}
	f.run(t,
		resource.TestStep{Config: config, Check: f.holds("0:01")},
		imported(func() string { return f.id + ":" + f.projects[0] }, ""),
		imported(func() string { return strings.ToLower(f.id + ":" + f.projects[0]) }, ""),
		imported(func() string { return f.id + ":" + f.projects[1] }, "has no scope for project"),
		imported(func() string { return f.id }, "Expected <deployment-freeze-id>:<project-id>"),
		imported(func() string { return "../spaces:" + f.projects[0] }, "Expected <deployment-freeze-id>:<project-id>"),
	)
}

func TestAccDeploymentFreezeProjectOfADeletedFreeze(t *testing.T) {
	t.Parallel()
	f := newFreezeScopeTest(t)
	f.run(t,
		resource.TestStep{Config: f.with(freezeScope("test", firstProject, firstEnvironment, "")), Check: f.holds("0:0")},
		resource.TestStep{
			Config: f.with(freezeScope("test", firstProject, secondEnvironment, "")),
			ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{betweenPlanAndApply(func() error {
				return newclient.Delete(octoClient.HttpSession(), deploymentFreezePath(f.id))
			})}},
			ExpectError: regexp.MustCompile(`does\s+not\s+exist`),
		},
		resource.TestStep{Config: f.with(freezeScope("test", firstProject, secondEnvironment, "")), Check: f.holds("0:1")},
	)
}

// The plan did not say that a new resource takes over a scope, or that a freeze blocks nothing in another space.
func TestAccDeploymentFreezeProjectWarnings(t *testing.T) {
	t.Parallel()
	f := newFreezeScopeTest(t)
	other := NewTestSpace(t)
	elsewhere, err := newclient.Post[struct{ ID string }](octoClient.HttpSession(), "/api/"+other.ID+"/environments", map[string]any{"Name": "Elsewhere"})
	require.NoError(t, err)

	f.run(t, resource.TestStep{Config: f.with(freezeScope("test", firstProject, firstEnvironment+", "+secondEnvironment, "")), Check: resource.ComposeTestCheckFunc(f.holds("0:01"), func(*terraform.State) error {
		scopes := &deploymentFreezeProjectResource{Config: &Config{Client: f.space.Client}}
		project, first, second := f.projects[0], f.environments[0], f.environments[1]

		require.Empty(t, scopes.warnAboutReplacedScope(f.id, project, []string{strings.ToLower(second), first}))
		require.Empty(t, scopes.warnAboutReplacedScope(f.id, f.projects[1], []string{first}))
		replaced := scopes.warnAboutReplacedScope(f.id, strings.ToLower(project), []string{first})
		require.Len(t, replaced, 1)
		require.Contains(t, replaced[0].Detail(), "deployments to "+second+".")

		require.Empty(t, scopes.warnAboutOtherSpace(project, []string{first, second}))
		otherSpace := scopes.warnAboutOtherSpace(project, []string{first, elsewhere.ID})
		require.Len(t, otherSpace, 1)
		require.Contains(t, otherSpace[0].Detail(), "find "+elsewhere.ID+" in")
		return nil
	})})
}

func TestAccDeploymentFreezeProjectRefusesInvalidValues(t *testing.T) {
	t.Parallel()
	for name, test := range map[string]struct{ freeze, project, environments, want string }{
		"freeze":              {"DeploymentFreezes-1?x=1", "Projects-1", `["Environments-1"]`, "must be the ID of a deployment freeze"},
		"project slug":        {"DeploymentFreezes-1", "my-project", `["Environments-1"]`, "must be the ID of a project"},
		"environment slug":    {"DeploymentFreezes-1", "Projects-1", `["production"]`, "must be the ID of an environment"},
		"blank environment":   {"DeploymentFreezes-1", "Projects-1", `[""]`, "must be the ID of an environment"},
		"null environment":    {"DeploymentFreezes-1", "Projects-1", `[null]`, "must not contain null elements"},
		"no environments":     {"DeploymentFreezes-1", "Projects-1", `[]`, "at least 1 elements"},
		"left out by a value": {"DeploymentFreezes-1", "Projects-1", `null`, "environment_ids"},
	} {
		t.Run(name, func(t *testing.T) {
			resource.Test(t, resource.TestCase{
				PreCheck:                 func() { TestAccPreCheck(t) },
				ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
				Steps: []resource.TestStep{{
					Config:   fmt.Sprintf("resource \"octopusdeploy_deployment_freeze_project\" \"test\" {\ndeploymentfreeze_id = %q\nproject_id = %q\nenvironment_ids = %s\n}", test.freeze, test.project, test.environments),
					PlanOnly: true, ExpectError: regexp.MustCompile(strings.ReplaceAll(test.want, " ", `\s+`)),
				}},
			})
		})
	}
}

// freezeServer holds one freeze. intercept runs before each write and can change the freeze or refuse the write.
func freezeServer(t *testing.T, scope map[string][]string, intercept func(write int, held map[string][]string) (refusal string)) (*deploymentFreezeProjectResource, func() map[string][]string) {
	writes := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if !strings.HasPrefix(r.URL.Path, "/api/deploymentfreezes/") {
			_, _ = w.Write([]byte(`{"Version":"2099.1.1","Id":"Spaces-1","Name":"Default","Items":[{"Id":"Spaces-1","Name":"Default","IsDefault":true}],"Links":{"Self":"/api","Spaces":"/api/spaces{/id}"}}`))
			return
		}
		document := map[string]any{"Id": "DeploymentFreezes-1", "Name": "Freeze", "Start": "2040-01-01T00:00:00Z", "End": "2040-01-02T00:00:00Z"}
		if r.Method == http.MethodPut {
			writes++
			var request struct{ ProjectEnvironmentScope map[string][]string }
			_ = json.NewDecoder(r.Body).Decode(&request)
			sent := maps.Clone(request.ProjectEnvironmentScope)
			if refusal := intercept(writes, scope); refusal != "" {
				w.WriteHeader(http.StatusBadRequest)
				_ = json.NewEncoder(w).Encode(map[string]any{"ErrorMessage": "There was a problem with your request.", "Errors": []string{refusal}})
				return
			}
			clear(scope)
			maps.Copy(scope, sent)
		}
		document["ProjectEnvironmentScope"] = scope
		_ = json.NewEncoder(w).Encode(document)
	}))
	t.Cleanup(server.Close)
	config := &Config{Address: server.URL, ApiKey: "API-AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA", SpaceID: "Spaces-1"}
	require.Empty(t, config.SetOctopus(t.Context()).Errors())
	return &deploymentFreezeProjectResource{Config: config}, func() map[string][]string { return scope }
}

// Two Terraform runs that add scopes to one freeze reported success, and half of the scopes were missing.
func TestDeploymentFreezeProjectScopeIsNotLostToAnotherClient(t *testing.T) {
	t.Parallel()
	want := map[string][]string{"Projects-1": {"Environments-1"}, "Projects-2": {"Environments-2"}}

	t.Run("refused write", func(t *testing.T) {
		scopes, held := freezeServer(t, map[string][]string{}, func(write int, held map[string][]string) string {
			if write > 1 {
				return ""
			}
			held["Projects-2"] = []string{"Environments-2"}
			return "Modification failed for 'DeploymentFreeze' document with 'DeploymentFreezes-1' Id because submitted data was out of date. Refresh the document and try again."
		})
		require.NoError(t, scopes.writeProjectScope(t.Context(), "DeploymentFreezes-1", "Projects-1", "", []string{"Environments-1"}))
		require.Equal(t, want, held())
	})

	t.Run("overwritten change", func(t *testing.T) {
		scopes, held := freezeServer(t, map[string][]string{}, func(int, map[string][]string) string { return "" })
		time.AfterFunc(freezeSettleTime/2, func() {
			_, err := newclient.Put[map[string]any](scopes.Client.HttpSession(), deploymentFreezePath("DeploymentFreezes-1"),
				map[string]any{"ProjectEnvironmentScope": map[string][]string{"Projects-2": {"Environments-2"}}})
			require.NoError(t, err)
		})
		require.NoError(t, scopes.writeProjectScope(t.Context(), "DeploymentFreezes-1", "Projects-1", "", []string{"Environments-1"}))
		require.Equal(t, want, held())
	})

	// An overlapping write can take longer to show up when another client is busy with the freeze.
	t.Run("refused and then overwritten late", func(t *testing.T) {
		scopes, held := freezeServer(t, map[string][]string{}, func(write int, _ map[string][]string) string {
			if write > 1 {
				return ""
			}
			return "Modification failed because submitted data was out of date. Refresh the document and try again."
		})
		time.AfterFunc(freezeSettleTime+freezeContendedSettleTime/2+variableSetBackoff(1), func() {
			_, _ = newclient.Put[map[string]any](scopes.Client.HttpSession(), deploymentFreezePath("DeploymentFreezes-1"),
				map[string]any{"ProjectEnvironmentScope": map[string][]string{"Projects-2": {"Environments-2"}}})
		})
		require.NoError(t, scopes.writeProjectScope(t.Context(), "DeploymentFreezes-1", "Projects-1", "", []string{"Environments-1"}))
		require.Equal(t, want, held())
	})

	t.Run("deleted environment of another scope", func(t *testing.T) {
		scopes, held := freezeServer(t, map[string][]string{"Projects-2": {"Environments-2", "Environments-3"}}, func(write int, held map[string][]string) string {
			if write > 1 {
				return ""
			}
			held["Projects-2"] = []string{"Environments-2"}
			return `One or more referenced environments do not exist: "Environments-3" provided for ProjectEnvironmentScope`
		})
		require.NoError(t, scopes.writeProjectScope(t.Context(), "DeploymentFreezes-1", "Projects-1", "", []string{"Environments-1"}))
		require.Equal(t, want, held())
	})

	t.Run("missing environment of this scope", func(t *testing.T) {
		writes := 0
		scopes, _ := freezeServer(t, map[string][]string{}, func(write int, _ map[string][]string) string {
			writes = write
			return `One or more referenced environments do not exist: "environments-1" provided for ProjectEnvironmentScope`
		})
		require.ErrorContains(t, scopes.writeProjectScope(t.Context(), "DeploymentFreezes-1", "Projects-1", "", []string{"Environments-1"}), "do not exist")
		require.Equal(t, 1, writes)
	})

	t.Run("ended freeze", func(t *testing.T) {
		scopes, _ := freezeServer(t, map[string][]string{}, func(int, map[string][]string) string { return "The end date must be set in the future" })
		require.ErrorContains(t, scopes.writeProjectScope(t.Context(), "DeploymentFreezes-1", "Projects-1", "", []string{"Environments-1"}), "has ended")
	})
}

func TestDeploymentFreezeProjectKeepsAScopeOfTheSameRun(t *testing.T) {
	t.Parallel()
	scopes, held := freezeServer(t, map[string][]string{"Projects-1": {"Environments-1"}, "Projects-2": {"Environments-1"}, "Projects-3": {"Environments-1"}}, func(int, map[string][]string) string { return "" })
	// The first of three elements of count is removed, and the later one is written first.
	require.NoError(t, scopes.writeProjectScope(t.Context(), "DeploymentFreezes-1", "Projects-2", "Projects-1", []string{"Environments-1"}))
	require.NoError(t, scopes.writeProjectScope(t.Context(), "DeploymentFreezes-1", "Projects-3", "Projects-2", []string{"Environments-1"}))
	require.Equal(t, map[string][]string{"Projects-2": {"Environments-1"}, "Projects-3": {"Environments-1"}}, held())
}

func TestDeploymentFreezeProjectWarnsAboutARemovedDuplicate(t *testing.T) {
	for _, keepsFirst := range []bool{true, false} {
		scopes := &deploymentFreezeProjectResource{Config: &Config{}}
		require.Empty(t, scopes.warnAboutRemovedDuplicate("DeploymentFreezes-1", "Projects-1", keepsFirst))
		require.Empty(t, scopes.warnAboutRemovedDuplicate("DeploymentFreezes-1", "Projects-2", !keepsFirst))
		require.Len(t, scopes.warnAboutRemovedDuplicate("DeploymentFreezes-1", "projects-1", !keepsFirst), 1)
	}
}
