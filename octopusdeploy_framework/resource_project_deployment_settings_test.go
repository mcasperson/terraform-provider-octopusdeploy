package octopusdeploy_framework

import (
	"encoding/json"
	"fmt"
	"net/http/cgi"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/projects"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/require"
)

const projectSettingsPrefix = "octopusdeploy_project.test"

// localGitServer serves bare repositories over HTTP from this process, so the
// version controlled tests need no account with a Git host. Octopus has to run on
// this machine to reach it.
type localGitServer struct {
	t    *testing.T
	root string
	url  string
}

func newLocalGitServer(t *testing.T) *localGitServer {
	t.Helper()
	if os.Getenv("TF_ACC_LOCAL") == "" {
		t.Skip("Skipping: the local Git server is only reachable from an Octopus instance on this machine (TF_ACC_LOCAL)")
	}
	git, err := exec.LookPath("git")
	if err != nil {
		t.Skip("Skipping: git is not installed")
	}

	root := t.TempDir()
	server := httptest.NewServer(&cgi.Handler{
		Path: git,
		Args: []string{"http-backend"},
		Env:  []string{"GIT_PROJECT_ROOT=" + root, "GIT_HTTP_EXPORT_ALL=1"},
	})
	t.Cleanup(server.Close)
	return &localGitServer{t: t, root: root, url: server.URL}
}

func (s *localGitServer) git(dir string, args ...string) string {
	s.t.Helper()
	command := exec.Command("git", args...)
	command.Dir = dir
	command.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=test", "GIT_AUTHOR_EMAIL=test@example.org",
		"GIT_COMMITTER_NAME=test", "GIT_COMMITTER_EMAIL=test@example.org")
	output, err := command.CombinedOutput()
	require.NoError(s.t, err, "git %s: %s", strings.Join(args, " "), output)
	return string(output)
}

func (s *localGitServer) createRepository(name string) {
	s.t.Helper()
	bare := filepath.Join(s.root, name)
	s.git(s.root, "init", "--quiet", "--bare", "--initial-branch=main", bare)
	s.git(bare, "config", "http.receivepack", "true")

	work := s.t.TempDir()
	s.git(work, "clone", "--quiet", bare, ".")
	s.git(work, "commit", "--quiet", "--allow-empty", "--message", "init")
	s.git(work, "push", "--quiet", "origin", "HEAD:main")
}

// branchWithSettings creates a branch from main with these lines added to its
// deployment settings.
func (s *localGitServer) branchWithSettings(name, branch, lines string) {
	s.t.Helper()
	work := s.t.TempDir()
	s.git(work, "clone", "--quiet", filepath.Join(s.root, name), "--branch", "main", ".")
	settings := filepath.Join(work, ".octopus", "deployment_settings.ocl")
	content, err := os.ReadFile(settings)
	require.NoError(s.t, err)
	require.NoError(s.t, os.WriteFile(settings, []byte(lines+"\n"+string(content)), 0o600))
	s.git(work, "commit", "--quiet", "--all", "--message", "change settings")
	s.git(work, "push", "--quiet", "origin", "HEAD:"+branch)
}

func (s *localGitServer) commitCount(name, branch string) string {
	return strings.TrimSpace(s.git(filepath.Join(s.root, name), "rev-list", "--count", branch))
}

func (s *localGitServer) settings(name, branch string) string {
	return s.git(filepath.Join(s.root, name), "show", branch+":.octopus/deployment_settings.ocl")
}

func (s *localGitServer) block(name, branch string, protected ...string) string {
	if protected == nil {
		protected = []string{}
	}
	patterns, _ := json.Marshal(protected)
	return fmt.Sprintf(`
		  git_username_password_persistence_settings {
		    url                = "%s/%s"
		    username           = "test"
		    password           = "test"
		    default_branch     = "%s"
		    protected_branches = %s
		  }`, s.url, name, branch, patterns)
}

func projectSettingsConfig(name, body string) string {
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
		}`, name, body)
}

func projectTemplates(notes, changes string) string {
	return fmt.Sprintf("release_notes_template = %q\ndeployment_changes_template = %q\n", notes, changes)
}

// checkProjectTemplates checks the state and what Octopus holds.
func checkProjectTemplates(notes, changes string) resource.TestCheckFunc {
	return resource.ComposeTestCheckFunc(
		resource.TestCheckResourceAttr(projectSettingsPrefix, "release_notes_template", notes),
		resource.TestCheckResourceAttr(projectSettingsPrefix, "deployment_changes_template", changes),
		func(state *terraform.State) error {
			id := state.RootModule().Resources[projectSettingsPrefix].Primary.ID
			project, err := projects.GetByID(octoClient, octoClient.GetSpaceID(), id)
			if err != nil {
				return err
			}
			branch := ""
			if settings, ok := project.PersistenceSettings.(projects.GitPersistenceSettings); ok {
				branch = settings.DefaultBranch()
			}
			held, err := octoClient.Deployments.GetDeploymentSettings(project, branch)
			if err != nil {
				return err
			}
			if held.ReleaseNotesTemplate != notes || held.DeploymentChangesTemplate != changes {
				return fmt.Errorf("Octopus holds templates %q and %q, want %q and %q",
					held.ReleaseNotesTemplate, held.DeploymentChangesTemplate, notes, changes)
			}
			return nil
		},
	)
}

func runProjectSettingsTest(t *testing.T, steps ...resource.TestStep) {
	t.Helper()
	resource.Test(t, resource.TestCase{
		CheckDestroy:             testAccProjectCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps:                    steps,
	})
}

func projectSettingsName() string {
	return "gh300-" + acctest.RandStringFromCharSet(10, acctest.CharSetAlpha)
}

func TestAccProjectTemplatesCanBeCleared(t *testing.T) {
	t.Parallel()
	name := projectSettingsName()
	runProjectSettingsTest(t,
		resource.TestStep{Config: projectSettingsConfig(name, projectTemplates("notes", "changes")), Check: checkProjectTemplates("notes", "changes")},
		// Leaving a template out keeps it.
		resource.TestStep{Config: projectSettingsConfig(name, `release_notes_template = ""`), Check: checkProjectTemplates("", "changes")},
		resource.TestStep{Config: projectSettingsConfig(name, projectTemplates("", "")), Check: checkProjectTemplates("", "")},
	)
}

// The configuration of upstream issue 300: neither template is configured and the
// new default branch holds values of its own.
func TestAccProjectCaCDefaultBranchWithOtherSettings(t *testing.T) {
	t.Parallel()
	server := newLocalGitServer(t)
	name := projectSettingsName()
	server.createRepository(name)

	runProjectSettingsTest(t,
		resource.TestStep{Config: projectSettingsConfig(name, server.block(name, "main")), Check: checkProjectTemplates("", "")},
		resource.TestStep{
			PreConfig: func() {
				server.branchWithSettings(name, "feature/dev", `release_notes_template = "#{ReleaseNotesTemplate}"
deployment_changes_template = "#{DeploymentChangesTemplate}"
default_guided_failure_mode = "Off"
default_to_skip_if_already_installed = true`)
			},
			// The branch is protected: taking its values must not write to it.
			Config: projectSettingsConfig(name, server.block(name, "feature/dev", "feature/*")),
			Check: resource.ComposeTestCheckFunc(
				checkProjectTemplates("#{ReleaseNotesTemplate}", "#{DeploymentChangesTemplate}"),
				resource.TestCheckResourceAttr(projectSettingsPrefix, "default_guided_failure_mode", "Off"),
				resource.TestCheckResourceAttr(projectSettingsPrefix, "default_to_skip_if_already_installed", "true"),
			),
		},
		resource.TestStep{Config: projectSettingsConfig(name, server.block(name, "main")), Check: checkProjectTemplates("", "")},
	)
}

func TestAccProjectCaCConfiguredSettingsFollowDefaultBranch(t *testing.T) {
	t.Parallel()
	server := newLocalGitServer(t)
	name := projectSettingsName()
	server.createRepository(name)
	configured := projectTemplates("notes", "changes") + `
		  connectivity_policy {
		    allow_deployments_to_no_targets = true
		  }
		  versioning_strategy {
		    template = "1.2.#{Octopus.Version.NextPatch}"
		  }`
	var commits string

	runProjectSettingsTest(t,
		resource.TestStep{Config: projectSettingsConfig(name, configured+server.block(name, "main")), Check: checkProjectTemplates("notes", "changes")},
		resource.TestStep{
			PreConfig: func() {
				server.branchWithSettings(name, "same", "")
				server.branchWithSettings(name, "other", "force_package_download = true\nfail_target_discovery = true")
				work := t.TempDir()
				server.git(work, "clone", "--quiet", filepath.Join(server.root, name), "--branch", "other", ".")
				file := filepath.Join(work, ".octopus", "deployment_settings.ocl")
				content, err := os.ReadFile(file)
				require.NoError(t, err)
				changed := strings.NewReplacer(`"notes"`, `"other notes"`, `"changes"`, `"other changes"`, `"1.2.`, `"9.9.`).Replace(string(content))
				require.NotEqual(t, string(content), changed)
				require.NoError(t, os.WriteFile(file, []byte(changed), 0o600))
				server.git(work, "commit", "--quiet", "--all", "--message", "other values")
				server.git(work, "push", "--quiet", "origin", "HEAD:other")
			},
			Config: projectSettingsConfig(name, configured+server.block(name, "other")),
			Check: resource.ComposeTestCheckFunc(
				checkProjectTemplates("notes", "changes"),
				resource.TestCheckResourceAttr(projectSettingsPrefix, "versioning_strategy.0.template", "1.2.#{Octopus.Version.NextPatch}"),
				func(*terraform.State) error {
					// Settings this provider does not model survive the write.
					settings := server.settings(name, "other")
					for _, want := range []string{"force_package_download = true", "fail_target_discovery = true"} {
						if !strings.Contains(settings, want) {
							return fmt.Errorf("%q was lost from the branch:\n%s", want, settings)
						}
					}
					commits = server.commitCount(name, "same")
					return nil
				},
			),
		},
		resource.TestStep{
			// A protected branch that already holds the values is only selected.
			Config: projectSettingsConfig(name, `description = "x"`+"\n"+configured+server.block(name, "same", "same")),
			Check: resource.ComposeTestCheckFunc(checkProjectTemplates("notes", "changes"), func(*terraform.State) error {
				if now := server.commitCount(name, "same"); now != commits {
					return fmt.Errorf("branch has %s commits, want %s", now, commits)
				}
				return nil
			}),
		},
		resource.TestStep{
			Config: projectSettingsConfig(name, projectTemplates("", "")+server.block(name, "main")),
			Check: resource.ComposeTestCheckFunc(checkProjectTemplates("", ""), func(*terraform.State) error {
				if settings := server.settings(name, "main"); strings.Contains(settings, "_template =") {
					return fmt.Errorf("a cleared template is still in the repository:\n%s", settings)
				}
				return nil
			}),
		},
	)
}

func TestAccProjectConvertedToCaCKeepsConfiguredSettings(t *testing.T) {
	t.Parallel()
	server := newLocalGitServer(t)
	name := projectSettingsName()
	server.createRepository(name)

	runProjectSettingsTest(t,
		resource.TestStep{Config: projectSettingsConfig(name, projectTemplates("notes", "changes")), Check: checkProjectTemplates("notes", "changes")},
		resource.TestStep{
			Config: projectSettingsConfig(name, projectTemplates("new notes", "")+server.block(name, "main")),
			Check: resource.ComposeTestCheckFunc(
				checkProjectTemplates("new notes", ""),
				resource.TestCheckResourceAttr(projectSettingsPrefix, "is_version_controlled", "true"),
			),
		},
	)
}

func TestAccProjectCaCUnreadableSettingsCanBeRepaired(t *testing.T) {
	t.Parallel()
	server := newLocalGitServer(t)
	name := projectSettingsName()
	server.createRepository(name)

	runProjectSettingsTest(t,
		resource.TestStep{Config: projectSettingsConfig(name, server.block(name, "main")), Check: checkProjectTemplates("", "")},
		resource.TestStep{
			PreConfig: func() {
				server.branchWithSettings(name, "good", `release_notes_template = "good notes"`)
				server.branchWithSettings(name, "main", `not { valid`)
			},
			Config: projectSettingsConfig(name, server.block(name, "good")),
			Check:  checkProjectTemplates("good notes", ""),
		},
	)
}

// Octopus writes OCL it cannot read back for a template with a line that is only
// "EOT". The project exists by then, so it has to end up in the state.
func TestAccProjectCaCCreateFailureKeepsProjectInState(t *testing.T) {
	t.Parallel()
	server := newLocalGitServer(t)
	name := projectSettingsName()
	server.createRepository(name)

	runProjectSettingsTest(t,
		resource.TestStep{
			Config:      projectSettingsConfig(name, projectTemplates("a\nEOT\nb", "")+server.block(name, "main")),
			ExpectError: regexp.MustCompile(`Error applying deployment settings to created project`),
		},
		// Only possible when the failed project was recorded: names are unique.
		resource.TestStep{Config: projectSettingsConfig(name, projectTemplates("fine", "")), Check: checkProjectTemplates("fine", "")},
	)
}

func TestProjectUpdateRequestTemplates(t *testing.T) {
	project := &projects.Project{Name: "p", ReleaseNotesTemplate: "stale"}
	encode := func(plan projectResourceModel, isGit bool) map[string]any {
		body, err := json.Marshal(newProjectUpdateRequest(project, plan, isGit))
		require.NoError(t, err)
		var fields map[string]any
		require.NoError(t, json.Unmarshal(body, &fields))
		require.Equal(t, "p", fields["Name"])
		return fields
	}

	cleared := projectResourceModel{ReleaseNotesTemplate: types.StringValue(""), DeploymentChangesTemplate: types.StringUnknown()}
	fields := encode(cleared, false)
	require.Equal(t, "", fields["ReleaseNotesTemplate"])
	require.NotContains(t, fields, "DeploymentChangesTemplate")
	require.NotContains(t, encode(cleared, true), "ReleaseNotesTemplate")
}

func TestDeploymentSettingsLocationChanged(t *testing.T) {
	block := func(url, base string, branch types.String) types.List {
		attributes := map[string]attr.Value{"url": types.StringValue(url), "base_path": types.StringValue(base), "default_branch": branch}
		objectType := map[string]attr.Type{"url": types.StringType, "base_path": types.StringType, "default_branch": types.StringType}
		return types.ListValueMust(types.ObjectType{AttrTypes: objectType}, []attr.Value{types.ObjectValueMust(objectType, attributes)})
	}
	main := types.StringValue("main")
	state := projectResourceModel{GitUsernamePasswordPersistenceSettings: block("u", "b", main)}

	for name, test := range map[string]struct {
		plan, state projectResourceModel
		want        bool
	}{
		"database":              {projectResourceModel{}, projectResourceModel{}, false},
		"unchanged":             {state, state, false},
		"converted":             {state, projectResourceModel{}, true},
		"branch":                {projectResourceModel{GitUsernamePasswordPersistenceSettings: block("u", "b", types.StringValue("dev"))}, state, true},
		"branch unknown":        {projectResourceModel{GitUsernamePasswordPersistenceSettings: block("u", "b", types.StringUnknown())}, state, true},
		"base path":             {projectResourceModel{GitUsernamePasswordPersistenceSettings: block("u", "c", main)}, state, true},
		"repository":            {projectResourceModel{GitUsernamePasswordPersistenceSettings: block("v", "b", main)}, state, true},
		"other credential type": {projectResourceModel{GitLibraryPersistenceSettings: block("u", "b", main)}, state, false},
	} {
		t.Run(name, func(t *testing.T) {
			require.Equal(t, test.want, deploymentSettingsLocationChanged(test.plan, test.state))
		})
	}
}
