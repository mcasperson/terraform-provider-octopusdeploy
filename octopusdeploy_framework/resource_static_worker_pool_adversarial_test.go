package octopusdeploy_framework

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/workerpools"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/require"
)

const staticWorkerPoolAddress = "octopusdeploy_static_worker_pool.test"

type staticWorkerPoolFixture struct {
	space *TestSpace
	id    string
}

func newStaticWorkerPoolFixture(t *testing.T) *staticWorkerPoolFixture {
	t.Helper()
	return &staticWorkerPoolFixture{space: NewTestSpace(t)}
}

func (f *staticWorkerPoolFixture) pool(label string, attributes ...string) string {
	text := strings.Join(attributes, "\n  ")
	for name, value := range map[string]string{"name": label, "space_id": f.space.ID} {
		if !regexp.MustCompile(`(?m)^\s*` + name + ` = `).MatchString(text) {
			text += fmt.Sprintf("\n  %s = %q", name, value)
		}
	}
	return fmt.Sprintf("resource \"octopusdeploy_static_worker_pool\" %q {\n  %s\n}\n", label, text)
}

func (f *staticWorkerPoolFixture) test(t *testing.T, steps ...resource.TestStep) {
	t.Helper()
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps:                    steps,
	})
}

func (f *staticWorkerPoolFixture) saveID() resource.TestCheckFunc {
	return resource.TestCheckResourceAttrWith(staticWorkerPoolAddress, "id", func(value string) error {
		f.id = value
		return nil
	})
}

func (f *staticWorkerPoolFixture) get(t *testing.T) workerpools.IWorkerPool {
	t.Helper()
	pool, err := workerpools.GetByID(octoClient, f.space.ID, f.id)
	require.NoError(t, err)
	return pool
}

func (f *staticWorkerPoolFixture) makeDefault(t *testing.T) {
	t.Helper()
	pool := f.get(t)
	pool.SetIsDefault(true)
	_, err := workerpools.Update(octoClient, pool)
	require.NoError(t, err)
}

// releaseDefault gives the default back to the pool Octopus created with the
// space, so the test pools can be destroyed.
func (f *staticWorkerPoolFixture) releaseDefault(t *testing.T) {
	t.Helper()
	pools, err := workerpools.Get(octoClient, f.space.ID, workerpools.WorkerPoolsQuery{Take: 100})
	require.NoError(t, err)
	for _, pool := range pools.Items {
		if pool.GetName() == "Default Worker Pool" {
			pool.SetIsDefault(true)
			_, err := workerpools.Update(octoClient, pool)
			require.NoError(t, err)
			return
		}
	}
	t.Fatal("the space has no Default Worker Pool")
}

func (f *staticWorkerPoolFixture) isDefault(t *testing.T) resource.TestCheckFunc {
	return func(*terraform.State) error {
		pools, err := workerpools.Get(octoClient, f.space.ID, workerpools.WorkerPoolsQuery{Take: 100})
		if err != nil {
			return err
		}
		var defaults []string
		for _, pool := range pools.Items {
			if pool.GetIsDefault() {
				defaults = append(defaults, pool.GetName())
			}
		}
		if len(defaults) != 1 {
			return fmt.Errorf("defaults are %v, want exactly one", defaults)
		}
		return nil
	}
}

func staticPoolAction(action plancheck.ResourceActionType, checks ...plancheck.PlanCheck) resource.ConfigPlanChecks {
	return resource.ConfigPlanChecks{PreApply: append([]plancheck.PlanCheck{plancheck.ExpectResourceAction(staticWorkerPoolAddress, action)}, checks...)}
}

// Octopus trims names and descriptions, assigns a sort order for 0, and ignores
// a sort order on update: none of those may leave a permanent diff.
func TestAccStaticWorkerPoolReachesAnEmptyPlan(t *testing.T) {
	t.Parallel()
	f := newStaticWorkerPoolFixture(t)
	f.test(t,
		resource.TestStep{Config: f.pool("test", `name = " padded "`, `description = " a line\n"`, `sort_order = 0`, fmt.Sprintf(`space_id = %q`, strings.ToLower(f.space.ID)))},
		resource.TestStep{Config: f.pool("test", `name = "padded"`, `description = "a line"`, `sort_order = 70`), ConfigPlanChecks: staticPoolAction(plancheck.ResourceActionNoop)},
	)
}

func TestAccStaticWorkerPoolKeepsADefaultItDoesNotName(t *testing.T) {
	t.Parallel()
	f := newStaticWorkerPoolFixture(t)
	f.test(t,
		resource.TestStep{Config: f.pool("test"), Check: f.saveID()},
		resource.TestStep{
			Config: f.pool("test", `description = "changed"`),
			ConfigPlanChecks: staticPoolAction(plancheck.ResourceActionUpdate, betweenPlanAndApply(func() error {
				f.makeDefault(t)
				return nil
			})),
			Check: f.isDefault(t),
		},
		resource.TestStep{Config: f.pool("test", `description = "changed"`), ConfigPlanChecks: staticPoolAction(plancheck.ResourceActionNoop)},
		resource.TestStep{PreConfig: func() { f.releaseDefault(t) }, Config: f.pool("test", `description = "changed"`)},
	)
}

func TestAccStaticWorkerPoolMovesTheDefault(t *testing.T) {
	t.Parallel()
	f := newStaticWorkerPoolFixture(t)
	config := func(first, second bool) string {
		return f.pool("first", fmt.Sprintf("is_default = %v", first)) + f.pool("second", fmt.Sprintf("is_default = %v", second))
	}
	f.test(t,
		resource.TestStep{Config: config(true, false)},
		resource.TestStep{Config: config(false, true)},
		resource.TestStep{Config: config(true, true), PlanOnly: true, ExpectError: regexp.MustCompile(`both\s+have\s+is_default`)},
		resource.TestStep{PreConfig: func() { f.releaseDefault(t) }, Config: config(false, false)},
	)
}

func TestAccStaticWorkerPoolRefusesInvalidNamesAndSpaces(t *testing.T) {
	t.Parallel()
	f := newStaticWorkerPoolFixture(t)
	f.test(t,
		resource.TestStep{Config: f.pool("test"), Check: f.saveID()},
		resource.TestStep{Config: f.pool("test", `name = "all"`), ExpectError: regexp.MustCompile(`must not be "all"`)},
		resource.TestStep{Config: f.pool("test", `name = "a/b"`), ExpectError: regexp.MustCompile(`must not contain a slash`)},
		resource.TestStep{Config: f.pool("test", `name = "`+strings.Repeat("x", 51)+`"`), ExpectError: regexp.MustCompile(`more than 50 characters`)},
		resource.TestStep{Config: f.pool("test", `name = ".."`), ExpectError: regexp.MustCompile(`only have dots`)},
		resource.TestStep{Config: f.pool("test", `space_id = "Spaces-999999"`), ExpectError: regexp.MustCompile(`holds\s+no\s+space`)},
		resource.TestStep{Config: f.pool("test"), ConfigPlanChecks: staticPoolAction(plancheck.ResourceActionNoop)},
	)
}

func TestAccStaticWorkerPoolImportFromAnotherSpace(t *testing.T) {
	t.Parallel()
	f := newStaticWorkerPoolFixture(t)
	f.test(t,
		resource.TestStep{Config: f.pool("test", `description = "imported"`), Check: f.saveID()},
		resource.TestStep{
			ResourceName:      staticWorkerPoolAddress,
			ImportState:       true,
			ImportStateVerify: true,
			ImportStateIdFunc: func(*terraform.State) (string, error) { return f.space.ID + ":" + f.id, nil },
		},
		resource.TestStep{ResourceName: staticWorkerPoolAddress, ImportState: true, ImportStateId: "bogus", ExpectError: regexp.MustCompile(`incorrect import identifier`)},
	)
}

func TestAccStaticWorkerPoolDestroyAlreadyDeleted(t *testing.T) {
	t.Parallel()
	f := newStaticWorkerPoolFixture(t)
	f.test(t,
		resource.TestStep{Config: f.pool("test"), Check: f.saveID()},
		resource.TestStep{
			Config:  f.pool("test"),
			Destroy: true,
			ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{betweenPlanAndApply(func() error {
				return workerpools.DeleteByID(octoClient, f.space.ID, f.id)
			})}},
		},
	)
}
