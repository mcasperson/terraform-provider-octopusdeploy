package octopusdeploy_framework

import (
	"fmt"
	"os/exec"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/newclient"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal/errors"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/require"
)

const projectFreezeAddress = "octopusdeploy_project_deployment_freeze.test"

// seededFreezeTest creates its environments and projects through the API. An unlicensed instance
// refuses to create a project, so there the projects are seeded as dbo.Project rows instead (the
// deployment freeze handler only checks that the owner and environments exist).
type seededFreezeTest struct {
	id           string
	name         string
	projects     []string
	environments []string
	// seeded is true when the projects are rows that the API did not create.
	seeded bool
}

func newSeededFreezeTest(t *testing.T) *seededFreezeTest {
	TestAccPreCheck(t)
	f := &seededFreezeTest{name: "Adversarial " + acctest.RandStringFromCharSet(12, acctest.CharSetAlpha)}
	t.Cleanup(func() {
		if f.id != "" {
			_ = newclient.Delete(octoClient.HttpSession(), deploymentFreezePath(f.id))
		}
		if f.seeded {
			_ = deleteFreezeProjects(f.projects)
		} else {
			for _, project := range f.projects {
				_ = newclient.Delete(octoClient.HttpSession(), "/api/Spaces-1/projects/"+project)
			}
		}
		for _, env := range f.environments {
			_ = newclient.Delete(octoClient.HttpSession(), "/api/Spaces-1/environments/"+env)
		}
	})
	for i := range 2 {
		env, err := newclient.Post[struct{ ID string }](octoClient.HttpSession(), "/api/Spaces-1/environments", map[string]any{
			"Name": fmt.Sprintf("Env %d %s", i, acctest.RandStringFromCharSet(8, acctest.CharSetAlpha)),
		})
		require.NoError(t, err)
		f.environments = append(f.environments, env.ID)
	}
	f.createProjects(t)
	return f
}

func (f *seededFreezeTest) createProjects(t *testing.T) {
	for range 2 {
		project, err := newclient.Post[struct{ ID string }](octoClient.HttpSession(), "/api/Spaces-1/projects", map[string]any{
			"Name":           "Freeze " + acctest.RandStringFromCharSet(12, acctest.CharSetAlpha),
			"LifecycleId":    "Lifecycles-1",
			"ProjectGroupId": "ProjectGroups-1",
		})
		if err != nil && len(f.projects) == 0 && strings.Contains(err.Error(), "limits of your current license") {
			f.seeded = true
			break
		}
		require.NoError(t, err)
		f.projects = append(f.projects, project.ID)
	}
	if f.seeded {
		suffix := int(time.Now().UnixNano() % 100000000)
		f.projects = []string{fmt.Sprintf("Projects-%d", suffix), fmt.Sprintf("Projects-%d", suffix+1)}
		require.NoError(t, seedFreezeProjects(f.projects))
	}
}

// seedFreezeProjects inserts minimal dbo.Project rows; the freeze handler only checks existence.
func seedFreezeProjects(ids []string) error {
	var values []string
	for _, id := range ids {
		values = append(values, fmt.Sprintf("('%s','Seeded %s','seeded-%s',0,'VariableSets-%s','DeploymentProcess-%s','ProjectGroups-%s',NULL,0,'{}',0,NULL,'Spaces-1',SYSUTCDATETIME(),0,NULL,NULL,NULL,NULL,0,0,0)",
			id, id, id, id, id, id))
	}
	return runFreezeSQL(fmt.Sprintf("INSERT INTO dbo.Project (Id, Name, Slug, IsDisabled, VariableSetId, DeploymentProcessId, ProjectGroupId, LifecycleId, AutoCreateRelease, JSON, DiscreteChannelRelease, ClonedFromProjectId, SpaceId, LastModified, AllowIgnoreChannelRules, PrimaryFeatureToggleClientIdentifierSigningKey, ExpiringFeatureToggleClientIdentifierSigningKey, ProvisioningRunbookId, DeprovisioningRunbookId, CombineHealthAndSyncStatusInDashboardLiveStatus, IsBadgesEnabled, FeatureFlagRulesEnabled) VALUES %s", strings.Join(values, ", ")))
}

func deleteFreezeProjects(ids []string) error {
	if len(ids) == 0 {
		return nil
	}
	return runFreezeSQL(fmt.Sprintf("SET QUOTED_IDENTIFIER ON; DELETE FROM dbo.Project WHERE Id IN ('%s')", strings.Join(ids, "', '")))
}

// runFreezeSQL runs sqlcmd in the MSSQL container, trying the known container names.
func runFreezeSQL(query string) error {
	var lastErr error
	for _, container := range []string{"octopus-test-mssql-1", "octopusmssql", "octopus-test-mssql"} {
		cmd := exec.Command("docker", "exec", container, "sh", "-c",
			fmt.Sprintf("/opt/mssql-tools18/bin/sqlcmd -C -S localhost -U SA -P 'Password01!' -d Octopus -h -1 -W -Q \"%s\"", query))
		if out, err := cmd.CombinedOutput(); err == nil && !strings.Contains(string(out), "Error") {
			return nil
		} else {
			lastErr = fmt.Errorf("container %s: %v: %s", container, err, string(out))
		}
	}
	return lastErr
}

func (f *seededFreezeTest) config(settings string) string {
	return providerSpaceConfig("Spaces-1") + fmt.Sprintf("resource \"octopusdeploy_project_deployment_freeze\" \"test\" {\nname = %q\n%s\n}\n", f.name, settings)
}

func (f *seededFreezeTest) settings(project int, environments ...int) string {
	var envs []string
	for _, e := range environments {
		envs = append(envs, fmt.Sprintf("%q", f.environments[e]))
	}
	return fmt.Sprintf("owner_id = %q\nenvironment_ids = [%s]\n%s", f.projects[project], strings.Join(envs, ", "), projectFreezeWindow)
}

func (f *seededFreezeTest) run(t *testing.T, steps ...resource.TestStep) {
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy: func(*terraform.State) error {
			if f.id == "" {
				return nil
			}
			if _, err := getDeploymentFreeze(octoClient, f.id); !errors.IsNotFound(err) {
				return fmt.Errorf("the freeze should be gone, got %v", err)
			}
			return nil
		},
		Steps: steps,
	})
}

func (f *seededFreezeTest) saveID(s *terraform.State) error {
	f.id = s.RootModule().Resources[projectFreezeAddress].Primary.ID
	return nil
}

func (f *seededFreezeTest) next(want string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		if err := f.saveID(s); err != nil {
			return err
		}
		freeze, err := getDeploymentFreeze(octoClient, f.id)
		if err != nil {
			return err
		}
		if freeze.RecurringSchedule == nil || freeze.RecurringSchedule.StartDate == nil {
			return fmt.Errorf("the freeze should recur")
		}
		if got := freeze.RecurringSchedule.StartDate.Format(time.RFC3339); got != want {
			return fmt.Errorf("the next freeze should be at %s, got %s", want, got)
		}
		return nil
	}
}

func (f *seededFreezeTest) scope(project int, environments ...int) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		if err := f.saveID(s); err != nil {
			return err
		}
		freeze, err := getDeploymentFreeze(octoClient, f.id)
		if err != nil {
			return err
		}
		_, got, found := projectFreezeScope(freeze, f.projects[project])
		if !found {
			return fmt.Errorf("the freeze has no scope for %s", f.projects[project])
		}
		for _, e := range environments {
			if !contains(got, f.environments[e]) {
				return fmt.Errorf("the scope should contain %s, got %v", f.environments[e], got)
			}
		}
		if len(got) != len(environments) {
			return fmt.Errorf("the scope should have %d environments, got %v", len(environments), got)
		}
		return nil
	}
}

func contains(list []string, want string) bool {
	for _, v := range list {
		if v == want {
			return true
		}
	}
	return false
}

func projectFreezeAction(action plancheck.ResourceActionType) resource.ConfigPlanChecks {
	return resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(projectFreezeAddress, action)}}
}

const projectFreezeWindow = "start = \"2030-03-04T06:00:00+10:00\"\nend = \"2030-03-04T07:30:00+10:00\"\n"

// A rename alone used to reset the schedule offset to 0, moving a Monday 06:00 +10:00 freeze to Tuesday.
func TestAccProjectDeploymentFreezeKeepsItsOffset(t *testing.T) {
	t.Parallel()
	f := newSeededFreezeTest(t)
	settings := f.settings(0, 0) + "recurring_schedule = { type = \"Weekly\", unit = 1, end_type = \"Never\", days_of_week = [\"Monday\"] }\n"
	first := f.config(settings)
	f.name += " renamed"
	f.run(t,
		resource.TestStep{Config: first, Check: f.next("2030-03-04T06:00:00+10:00")},
		resource.TestStep{
			Config:           f.config(settings),
			ConfigPlanChecks: projectFreezeAction(plancheck.ResourceActionUpdate),
			Check:            f.next("2030-03-04T06:00:00+10:00"),
		},
		resource.TestStep{Config: f.config(settings), ConfigPlanChecks: projectFreezeAction(plancheck.ResourceActionNoop)},
	)
}

// The offset follows start, so moving start to another offset has to move the schedule too.
func TestAccProjectDeploymentFreezeOffsetFollowsStart(t *testing.T) {
	t.Parallel()
	f := newSeededFreezeTest(t)
	base := f.settings(0, 0) + "recurring_schedule = { type = \"Weekly\", unit = 1, end_type = \"Never\", days_of_week = [\"Monday\"] }\n"
	f.run(t,
		resource.TestStep{Config: f.config(base), Check: f.next("2030-03-04T06:00:00+10:00")},
		resource.TestStep{
			Config:           f.config(strings.ReplaceAll(base, "+10:00", "-05:00")),
			ConfigPlanChecks: projectFreezeAction(plancheck.ResourceActionUpdate),
			Check:            f.next("2030-03-04T06:00:00-05:00"),
		},
	)
}

func TestAccProjectDeploymentFreezeImport(t *testing.T) {
	t.Parallel()
	f := newSeededFreezeTest(t)
	settings := f.settings(0, 0) +
		"recurring_schedule = { type = \"Weekly\", unit = 1, end_type = \"OnDate\", days_of_week = [\"Monday\"], end_on_date = \"2031-01-01T08:00:00+10:00\" }\n"
	f.run(t,
		resource.TestStep{Config: f.config(settings), Check: f.next("2030-03-04T06:00:00+10:00")},
		resource.TestStep{ResourceName: projectFreezeAddress, ImportState: true, ImportStateVerify: true},
		resource.TestStep{ResourceName: projectFreezeAddress, ImportState: true, ImportStateId: "../spaces", ExpectError: regexp.MustCompile("is not the ID of a deployment")},
	)
}

func TestAccProjectDeploymentFreezeOwnerMovesScope(t *testing.T) {
	t.Parallel()
	f := newSeededFreezeTest(t)
	f.run(t,
		resource.TestStep{Config: f.config(f.settings(0, 0)), Check: f.scope(0, 0)},
		// Octopus validates the scope against the stored owner, so changing owner_id replaces the freeze.
		resource.TestStep{
			Config: f.config(f.settings(1, 1)),
			Check:  f.scope(1, 1),
		},
	)
}

func TestAccProjectDeploymentFreezeAlreadyGoneCanBeDestroyed(t *testing.T) {
	t.Parallel()
	f := newSeededFreezeTest(t)
	f.run(t,
		resource.TestStep{Config: f.config(f.settings(0, 0)), Check: f.saveID},
		resource.TestStep{
			Config: " ",
			ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{betweenPlanAndApply(func() error {
				return newclient.Delete(octoClient.HttpSession(), deploymentFreezePath(f.id))
			})}},
		},
	)
}

func planOnlyProjectFreezeConfig(name, settings string) string {
	return providerSpaceConfig("Spaces-1") + fmt.Sprintf("resource \"octopusdeploy_project_deployment_freeze\" \"test\" {\nname = %q\n%s\n}\n", name, settings)
}

func TestAccProjectDeploymentFreezeRefusesWhatOctopusCannotUse(t *testing.T) {
	t.Parallel()
	base := "owner_id = \"Projects-1\"\nenvironment_ids = [\"Environments-1\"]\n" + projectFreezeWindow
	for name, test := range map[string]struct{ settings, want string }{
		"unit zero":           {base + "recurring_schedule = { type = \"Weekly\", unit = 0, end_type = \"Never\", days_of_week = [\"Monday\"] }\n", "at least 1"},
		"huge unit":           {base + fmt.Sprintf("recurring_schedule = { type = \"Weekly\", unit = %d, end_type = \"Never\", days_of_week = [\"Monday\"] }\n", 1<<29), "more than 1000 years"},
		"offset":              {base + "recurring_schedule = { type = \"Weekly\", unit = 1, utc_offset_in_minutes = 841, end_type = \"Never\", days_of_week = [\"Monday\"] }\n", "between -840 and 840"},
		"end before start":    {"owner_id = \"Projects-1\"\nenvironment_ids = [\"Environments-1\"]\nstart = \"2030-03-03T22:00:00Z\"\nend = \"2030-03-03T23:00:00+10:00\"\n", "end must be after start"},
		"past end":            {"owner_id = \"Projects-1\"\nenvironment_ids = [\"Environments-1\"]\nstart = \"2020-01-01T00:00:00Z\"\nend = \"2020-01-02T00:00:00Z\"\n", "end must be in the future"},
		"bad owner":           {"owner_id = \"Project-1\"\nenvironment_ids = [\"Environments-1\"]\n" + projectFreezeWindow, "project ID"},
		"duplicate env":       {"owner_id = \"Projects-1\"\nenvironment_ids = [\"Environments-1\", \"Environments-1\"]\n" + projectFreezeWindow, "repeats"},
		"empty env":           {"owner_id = \"Projects-1\"\nenvironment_ids = []\n" + projectFreezeWindow, "at least one"},
		"bad env":             {"owner_id = \"Projects-1\"\nenvironment_ids = [\"Environments\"]\n" + projectFreezeWindow, "not an environment ID"},
		"OnDate without date": {base + "recurring_schedule = { type = \"Weekly\", unit = 1, end_type = \"OnDate\", days_of_week = [\"Monday\"] }\n", "end_on_date must be set"},
	} {
		t.Run(name, func(t *testing.T) {
			resource.Test(t, resource.TestCase{
				PreCheck:                 func() { TestAccPreCheck(t) },
				ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
				Steps:                    []resource.TestStep{{Config: planOnlyProjectFreezeConfig("Adversarial", test.settings), PlanOnly: true, ExpectError: regexp.MustCompile(strings.ReplaceAll(test.want, " ", `\s+`))}},
			})
		})
	}
}

func TestAccProjectDeploymentFreezeRefusesBadNames(t *testing.T) {
	t.Parallel()
	for name, test := range map[string]struct{ name, want string }{
		"blank": {" ", "must not be blank"},
		"all":   {"ALL", "must be none of"},
		"long":  {strings.Repeat("é", 201), "at most 200"},
	} {
		t.Run(name, func(t *testing.T) {
			resource.Test(t, resource.TestCase{
				PreCheck:                 func() { TestAccPreCheck(t) },
				ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
				Steps:                    []resource.TestStep{{Config: planOnlyProjectFreezeConfig(test.name, "owner_id = \"Projects-1\"\nenvironment_ids = [\"Environments-1\"]\n"+projectFreezeWindow), PlanOnly: true, ExpectError: regexp.MustCompile(strings.ReplaceAll(test.want, " ", `\s+`))}},
			})
		})
	}
}
