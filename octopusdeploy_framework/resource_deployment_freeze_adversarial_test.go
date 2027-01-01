package octopusdeploy_framework

import (
	"fmt"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/newclient"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal/errors"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/require"
)

const (
	freezeAddress      = "octopusdeploy_deployment_freeze.test"
	freezeWindow       = "start = \"2030-03-04T06:00:00+10:00\"\nend = \"2030-03-04T07:30:00+10:00\"\n"
	mondayFreeze       = freezeWindow + "recurring_schedule = {\ntype = \"Weekly\"\nunit = 1\nend_type = \"Never\"\ndays_of_week = [\"Monday\"]\n}"
	firstMonday        = "2030-03-04T06:00:00+10:00"
	unusableFreezeUnit = 1 << 29
)

// freezeTest holds the ID of the freeze, so that a test can also change it in Octopus.
type freezeTest struct {
	id   string
	name string
}

func newFreezeTest(t *testing.T) *freezeTest {
	TestAccPreCheck(t)
	f := &freezeTest{name: "Adversarial " + acctest.RandStringFromCharSet(12, acctest.CharSetAlpha)}
	// A freeze that a failed test leaves behind could block the deployments of the server.
	t.Cleanup(func() {
		if f.id != "" {
			_ = newclient.Delete(octoClient.HttpSession(), deploymentFreezePath(f.id))
		}
	})
	return f
}

func (f *freezeTest) config(settings string) string {
	return fmt.Sprintf("resource \"octopusdeploy_deployment_freeze\" \"test\" {\nname = %q\n%s\n}\n", f.name, settings)
}

// scoped adds a project and a scope for it.
func (f *freezeTest) scoped(space *TestSpace, settings string) string {
	return providerSpaceConfig(space.ID) + f.config(settings) + `
resource "octopusdeploy_environment" "test" {
  name = "Production"
}
resource "octopusdeploy_lifecycle" "test" {
  name = "Lifecycle"
}
resource "octopusdeploy_project_group" "test" {
  name = "Group"
}
resource "octopusdeploy_project" "test" {
  name                              = "Project"
  lifecycle_id                      = octopusdeploy_lifecycle.test.id
  project_group_id                  = octopusdeploy_project_group.test.id
  tenanted_deployment_participation = "TenantedOrUntenanted"
}
resource "octopusdeploy_tenant" "test" {
  name = "Tenant"
}
resource "octopusdeploy_tenant_project" "test" {
  tenant_id       = octopusdeploy_tenant.test.id
  project_id      = octopusdeploy_project.test.id
  environment_ids = [octopusdeploy_environment.test.id]
}
resource "octopusdeploy_deployment_freeze_project" "test" {
  deploymentfreeze_id = octopusdeploy_deployment_freeze.test.id
  project_id          = octopusdeploy_project.test.id
  environment_ids     = [octopusdeploy_environment.test.id]
}
resource "octopusdeploy_deployment_freeze_tenant" "test" {
  deploymentfreeze_id = octopusdeploy_deployment_freeze.test.id
  tenant_id           = octopusdeploy_tenant_project.test.tenant_id
  project_id          = octopusdeploy_project.test.id
  environment_id      = octopusdeploy_environment.test.id
}
`
}

func (f *freezeTest) run(t *testing.T, steps ...resource.TestStep) {
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy: func(*terraform.State) error {
			if _, err := getDeploymentFreeze(octoClient, f.id); !errors.IsNotFound(err) {
				return fmt.Errorf("the freeze should be gone, got %v", err)
			}
			return nil
		},
		Steps: steps,
	})
}

func (f *freezeTest) saveID(s *terraform.State) error {
	f.id = s.RootModule().Resources[freezeAddress].Primary.ID
	return nil
}

// change edits the freeze the way another client does, without the offset of the schedule. The times end in Z, because a
// server that does not run in UTC shifts the schedule when they end in +00:00.
func (f *freezeTest) change(t *testing.T, edit func(document map[string]any)) {
	t.Helper()
	document, err := newclient.Get[map[string]any](octoClient.HttpSession(), deploymentFreezePath(f.id))
	require.NoError(t, err)
	for _, name := range []string{"Start", "End"} {
		(*document)[name] = strings.Replace((*document)[name].(string), "+00:00", "Z", 1)
	}
	edit(*document)
	_, err = newclient.Put[map[string]any](octoClient.HttpSession(), deploymentFreezePath(f.id), *document)
	require.NoError(t, err)
}

// next checks when Octopus freezes the next time, in the offset it holds, and how many scopes there are.
func (f *freezeTest) next(want string, scopes int) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		if err := f.saveID(s); err != nil {
			return err
		}
		freeze, err := getDeploymentFreeze(octoClient, f.id)
		if err != nil {
			return err
		}
		if got := freeze.RecurringSchedule.StartDate.Format(time.RFC3339); got != want {
			return fmt.Errorf("the next freeze should be at %s, got %s", want, got)
		}
		if got := len(freeze.ProjectEnvironmentScope) + len(freeze.TenantProjectEnvironmentScope); got != scopes {
			return fmt.Errorf("the freeze should have %d scopes, got %d", scopes, got)
		}
		return nil
	}
}

func freezeAction(action plancheck.ResourceActionType) resource.ConfigPlanChecks {
	return resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(freezeAddress, action)}}
}

// Octopus reset the offset to 0 in every write that did not change the start or the end. With a freeze on Monday at 06:00
// in +10:00, that made it Tuesday. Adding a scope was enough.
func TestAccDeploymentFreezeKeepsItsOffset(t *testing.T) {
	t.Parallel()
	space := NewTestSpace(t)
	f := newFreezeTest(t)
	first := f.scoped(space, mondayFreeze)
	f.name += " renamed"
	renamed := f.scoped(space, mondayFreeze)

	f.run(t,
		resource.TestStep{Config: first, Check: f.next(firstMonday, 2)},
		resource.TestStep{Config: renamed, ConfigPlanChecks: freezeAction(plancheck.ResourceActionUpdate), Check: f.next(firstMonday, 2)},
		resource.TestStep{
			PreConfig: func() {
				f.change(t, func(document map[string]any) { document["Description"] = "Set in Octopus" })
				freeze, err := getDeploymentFreeze(octoClient, f.id)
				require.NoError(t, err)
				require.Equal(t, "2030-03-05T06:00:00+10:00", freeze.RecurringSchedule.StartDate.In(time.FixedZone("", 10*60*60)).Format(time.RFC3339), "without its offset the freeze is on Tuesday")
			},
			Config:           renamed,
			ConfigPlanChecks: freezeAction(plancheck.ResourceActionUpdate),
			Check: resource.ComposeTestCheckFunc(f.next(firstMonday, 2), func(*terraform.State) error {
				document, err := newclient.Get[map[string]any](octoClient.HttpSession(), deploymentFreezePath(f.id))
				if err == nil && (*document)["Description"] != "Set in Octopus" {
					err = fmt.Errorf("the description should be kept, got %v", (*document)["Description"])
				}
				return err
			}),
		},
		resource.TestStep{Config: renamed, ConfigPlanChecks: freezeAction(plancheck.ResourceActionNoop)},
	)
}

// The offset follows start, so moving start to another offset has to move the schedule too.
func TestAccDeploymentFreezeOffsetFollowsStart(t *testing.T) {
	t.Parallel()
	f := newFreezeTest(t)
	f.run(t,
		resource.TestStep{Config: f.config(mondayFreeze), Check: f.next(firstMonday, 0)},
		resource.TestStep{
			Config:           f.config(strings.ReplaceAll(mondayFreeze, "+10:00", "-05:00")),
			ConfigPlanChecks: freezeAction(plancheck.ResourceActionUpdate),
			Check: resource.ComposeTestCheckFunc(f.next("2030-03-04T06:00:00-05:00", 0),
				resource.TestCheckResourceAttr(freezeAddress, "recurring_schedule.utc_offset_in_minutes", "-300")),
		},
	)
}

func TestAccDeploymentFreezeValuesKnownDuringTheApply(t *testing.T) {
	t.Parallel()
	f := newFreezeTest(t)
	f.run(t, resource.TestStep{
		Config: `
resource "terraform_data" "test" {
  input = { start = "2030-03-04T06:00:00+10:00", type = "Weekly" }
}
` + f.config(strings.NewReplacer(`"2030-03-04T06:00:00+10:00"`, "terraform_data.test.output.start", `"Weekly"`, "terraform_data.test.output.type").Replace(mondayFreeze)),
		Check: resource.ComposeTestCheckFunc(f.next(firstMonday, 0),
			resource.TestCheckResourceAttr(freezeAddress, "recurring_schedule.utc_offset_in_minutes", "600")),
	})
}

func TestAccDeploymentFreezeScheduleRemovedInOctopusIsPlanned(t *testing.T) {
	t.Parallel()
	f := newFreezeTest(t)
	f.run(t,
		resource.TestStep{Config: f.config(mondayFreeze), Check: f.next(firstMonday, 0)},
		resource.TestStep{
			PreConfig:        func() { f.change(t, func(document map[string]any) { document["RecurringSchedule"] = nil }) },
			Config:           f.config(mondayFreeze),
			ConfigPlanChecks: freezeAction(plancheck.ResourceActionUpdate),
			Check:            f.next(firstMonday, 0),
		},
	)
}

func TestAccDeploymentFreezeImport(t *testing.T) {
	t.Parallel()
	f := newFreezeTest(t)
	settings := strings.Replace(mondayFreeze, `"Never"`, "\"OnDate\"\nend_on_date = \"2031-01-01T08:00:00+10:00\"", 1)
	f.run(t,
		resource.TestStep{Config: f.config(settings), Check: f.next(firstMonday, 0)},
		resource.TestStep{ResourceName: freezeAddress, ImportState: true, ImportStateVerify: true},
		resource.TestStep{ResourceName: freezeAddress, ImportState: true, ImportStateId: "../spaces", ExpectError: regexp.MustCompile("is not the ID of a deployment")},
	)
}

// Octopus refuses to remove the scope of a freeze that has ended, which made it impossible to destroy.
func TestAccDeploymentFreezeThatHasEndedCanBeDestroyed(t *testing.T) {
	t.Parallel()
	space := NewTestSpace(t)
	f := newFreezeTest(t)
	window := func(end time.Time) string {
		return fmt.Sprintf("start = \"2026-01-01T00:00:00Z\"\nend = %q\n", end.UTC().Format(time.RFC3339))
	}
	ending := window(time.Now().Add(20 * time.Second))
	extended := window(time.Now().Add(35 * time.Second))
	waitForTheEnd := func() {
		require.Eventually(t, func() bool {
			freeze, err := getDeploymentFreeze(octoClient, f.id)
			return err == nil && time.Now().After(freeze.End.Add(time.Second))
		}, time.Minute, time.Second)
	}
	f.run(t,
		resource.TestStep{Config: f.scoped(space, ending), Check: f.saveID},
		resource.TestStep{PreConfig: waitForTheEnd, Config: f.scoped(space, extended), ConfigPlanChecks: freezeAction(plancheck.ResourceActionUpdate)},
		resource.TestStep{PreConfig: waitForTheEnd, Config: f.scoped(space, extended), ConfigPlanChecks: freezeAction(plancheck.ResourceActionNoop)},
	)
}

// Once Octopus cannot evaluate a freeze, it refuses the deployments of every project, and also to answer the freeze. This
// blocked the plan, and with it the way to remove the freeze.
func TestAccDeploymentFreezeThatOctopusCannotEvaluateCanBeReplaced(t *testing.T) {
	t.Parallel()
	space := NewTestSpace(t)
	f := newFreezeTest(t)
	f.run(t,
		resource.TestStep{Config: f.scoped(space, mondayFreeze), Check: f.next(firstMonday, 2)},
		resource.TestStep{
			PreConfig: func() {
				start := time.Now().UTC().Add(3 * time.Second)
				f.change(t, func(document map[string]any) {
					document["Start"], document["End"] = start.Format(time.RFC3339), start.Add(2*time.Second).Format(time.RFC3339)
					document["RecurringSchedule"] = map[string]any{"Type": "Weekly", "Unit": unusableFreezeUnit, "EndType": "Never", "DaysOfWeek": []string{start.Weekday().String()}}
				})
				require.Eventually(t, func() bool {
					_, err := getDeploymentFreeze(octoClient, f.id)
					return isUnusableDeploymentFreeze(err)
				}, 30*time.Second, time.Second)
			},
			Config: f.scoped(space, mondayFreeze),
			Taint:  []string{freezeAddress},
			Check:  f.next(firstMonday, 2),
		},
	)
}

func TestAccDeploymentFreezeThatIsAlreadyGoneCanBeDestroyed(t *testing.T) {
	t.Parallel()
	f := newFreezeTest(t)
	f.run(t,
		resource.TestStep{Config: f.config(mondayFreeze), Check: f.next(firstMonday, 0)},
		resource.TestStep{
			Config: " ",
			ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{betweenPlanAndApply(func() error {
				return newclient.Delete(octoClient.HttpSession(), deploymentFreezePath(f.id))
			})}},
		},
	)
}

func TestAccDeploymentFreezeRefusesWhatOctopusCannotUse(t *testing.T) {
	t.Parallel()
	for name, test := range map[string]struct{ freeze, settings, want string }{
		"unit":             {"Name", strings.Replace(mondayFreeze, "unit = 1", fmt.Sprintf("unit = %d", unusableFreezeUnit), 1), "no project can be"},
		"end before start": {"Name", "start = \"2030-03-03T22:00:00Z\"\nend = \"2030-03-03T23:00:00+10:00\"", "end must be after start"},
		"blank name":       {" ", freezeWindow, "must not be blank"},
		"reserved name":    {"ALL", freezeWindow, "must be none of"},
		"long name":        {strings.Repeat("é", 201), freezeWindow, "at most 200"},
		"offset":           {"Name", strings.Replace(mondayFreeze, "unit = 1", "unit = 1\nutc_offset_in_minutes = 841", 1), "between -840 and 840"},
	} {
		t.Run(name, func(t *testing.T) {
			f := &freezeTest{name: test.freeze}
			resource.Test(t, resource.TestCase{
				PreCheck:                 func() { TestAccPreCheck(t) },
				ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
				Steps:                    []resource.TestStep{{Config: f.config(test.settings), PlanOnly: true, ExpectError: regexp.MustCompile(strings.ReplaceAll(test.want, " ", `\s+`))}},
			})
		})
	}
}

// The portal and other clients can send times with an offset.
func TestAccDeploymentFreezeShiftedByTheServerIsCorrected(t *testing.T) {
	t.Parallel()
	f := newFreezeTest(t)
	created, err := newclient.Post[deploymentFreezeDocument](octoClient.HttpSession(), "/api/deploymentfreezes", map[string]any{
		"Name": f.name, "Start": "2030-03-04T06:00:00+10:00", "End": "2030-03-04T07:00:00+10:00",
		"RecurringSchedule": map[string]any{"Type": "Daily", "Unit": 1, "EndType": "Never"},
	})
	require.NoError(t, err)
	f.id = created.ID
	held, err := getDeploymentFreeze(octoClient, f.id)
	require.NoError(t, err)
	if _, offset := held.Start.Zone(); offset == 0 {
		t.Skip("only a server that does not run in UTC shifts the schedule")
	}
	require.False(t, sameInstant(held.Start, held.RecurringSchedule.StartDate))

	updated, err := updateDeploymentFreeze(octoClient, held, held)
	require.NoError(t, err)
	require.True(t, sameInstant(updated.Start, updated.RecurringSchedule.StartDate))
	require.True(t, sameInstant(held.End, updated.End))
}

// The expected results are those of the compiled schedule code of Octopus.
func TestDeploymentFreezeWarnings(t *testing.T) {
	weekly := func(unit int64, days ...string) recurringScheduleModel {
		list, _ := types.ListValueFrom(t.Context(), types.StringType, days)
		return recurringScheduleModel{Type: types.StringValue("Weekly"), Unit: types.Int64Value(unit), DaysOfWeek: list}
	}
	monthly := func(unit int64, date string) recurringScheduleModel {
		return recurringScheduleModel{Type: types.StringValue("Monthly"), Unit: types.Int64Value(unit), MonthlyScheduleType: types.StringValue("DateOfMonth"), DateOfMonth: types.StringValue(date)}
	}
	weekday := func(number string, day string) recurringScheduleModel {
		return recurringScheduleModel{Type: types.StringValue("Monthly"), Unit: types.Int64Value(1), MonthlyScheduleType: types.StringValue("DayOfMonth"), DayNumberOfMonth: types.StringValue(number), DayOfWeek: types.StringValue(day)}
	}
	daily := func(unit int64) recurringScheduleModel {
		return recurringScheduleModel{Type: types.StringValue("Daily"), Unit: types.Int64Value(unit)}
	}

	for name, test := range map[string]struct {
		schedule   recurringScheduleModel
		start, end string
		want       string
	}{
		"weekend":                              {weekly(1, "Friday"), "2027-01-01T18:00:00Z", "2027-01-04T08:00:00Z", "Saturday and Sunday"},
		"weekend as a daily freeze":            {daily(7), "2027-01-01T18:00:00Z", "2027-01-04T08:00:00Z", ""},
		"until the end of the week":            {weekly(1, "Friday"), "2027-01-01T18:00:00Z", "2027-01-03T00:00:00Z", ""},
		"Sunday covers the rest":               {weekly(1, "Sunday", "Saturday"), "2027-01-02T00:00:00Z", "2027-01-03T12:00:00Z", ""},
		"Sunday is not frozen every week":      {weekly(2, "Sunday", "Saturday"), "2027-01-02T00:00:00Z", "2027-01-03T12:00:00Z", "Saturday and Sunday"},
		"Sunday starts too late":               {weekly(1, "Sunday", "Saturday"), "2027-01-02T01:00:00Z", "2027-01-03T12:00:00Z", "Saturday and Sunday"},
		"end of February":                      {monthly(1, "28"), "2027-01-28T00:00:00Z", "2027-01-31T00:00:00Z", "end of the month"},
		"end of February in the first freeze":  {monthly(1, "28"), "2027-02-28T00:00:00Z", "2027-03-03T00:00:00Z", ""},
		"never in February":                    {monthly(2, "28"), "2027-01-28T00:00:00Z", "2027-01-31T00:00:00Z", ""},
		"leap day":                             {monthly(1, "29"), "2027-01-29T12:00:00Z", "2027-01-30T06:00:00Z", "end of the month"},
		"last day":                             {monthly(1, "L"), "2027-01-31T12:00:00Z", "2027-01-31T23:00:00Z", ""},
		"last Friday":                          {weekday("L", "Friday"), "2027-01-29T18:00:00Z", "2027-01-31T08:00:00Z", "end of the month"},
		"first Friday":                         {weekday("1", "Friday"), "2027-01-01T18:00:00Z", "2027-01-04T08:00:00Z", ""},
		"end is the end of the series":         {daily(1), "2027-01-01T22:00:00Z", "2027-02-01T06:00:00Z", "no time without a freeze"},
		"a unit that would overflow the check": {weekly(unusableFreezeUnit, "Monday"), "2027-01-04T18:00:00Z", "2027-01-04T19:00:00Z", ""},
	} {
		t.Run(name, func(t *testing.T) {
			start, err := time.Parse(time.RFC3339, test.start)
			require.NoError(t, err)
			end, err := time.Parse(time.RFC3339, test.end)
			require.NoError(t, err)
			warnings := strings.Join(deploymentFreezeWarnings(test.schedule, start, end), "\n")
			if test.want == "" {
				require.Empty(t, warnings)
			}
			require.Contains(t, warnings, test.want)
		})
	}
}
