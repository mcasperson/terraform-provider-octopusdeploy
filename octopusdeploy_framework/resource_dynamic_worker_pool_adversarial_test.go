package octopusdeploy_framework

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/newclient"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/workerpools"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/require"
)

const dynamicWorkerPoolAddress = "octopusdeploy_dynamic_worker_pool.test"

// dynamicWorkerImages is the service of Octopus Cloud that tells a server which images there are. Without it a server
// refuses every dynamic worker pool.
type dynamicWorkerImages struct {
	mutex  sync.Mutex
	images []string
}

func (s *dynamicWorkerImages) offer(images ...string) {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	s.images = images
}

// enableDynamicWorkers connects Octopus to a fake service, and restores the setting of the server after the test.
// Do not run two of these tests at the same time against one server.
func enableDynamicWorkers(t *testing.T) *dynamicWorkerImages {
	t.Helper()
	if octoClient == nil {
		t.Skip("this test needs an Octopus server")
	}
	service := &dynamicWorkerImages{images: []string{"Ubuntu2404", "UbuntuDefault", "Windows2022", "WindowsDefault", "Ubuntu3004"}}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		service.mutex.Lock()
		defer service.mutex.Unlock()
		types := []map[string]string{}
		for _, image := range service.images {
			types = append(types, map[string]string{"Id": image, "Type": image, "Description": image})
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(types)
	}))
	t.Cleanup(server.Close)

	const path = "/api/configuration/dynamicworkerpool/values"
	previous, err := newclient.Get[map[string]any](octoClient.HttpSession(), path)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, err := newclient.Put[map[string]any](octoClient.HttpSession(), path, previous)
		require.NoError(t, err)
	})
	_, err = newclient.Put[map[string]any](octoClient.HttpSession(), path, map[string]any{
		"Id": "dynamicworkerpool", "LeaserHost": server.URL, "LeaserApiKey": "fake",
		"PoolTemplates": []map[string]any{{"Name": "Hosted Ubuntu", "Description": "Ubuntu", "WorkerType": "UbuntuDefault", "IsDefault": true}},
	})
	require.NoError(t, err)

	types, err := newclient.Get[workerpools.DynamicWorkerPoolTypes](octoClient.HttpSession(), "/api/Spaces-1/workerpools/dynamicworkertypes")
	require.NoError(t, err)
	if len(types.WorkerTypes) == 0 {
		t.Skip("the Octopus server can't reach the fake service of this test")
	}
	return service
}

type dynamicWorkerPoolFixture struct {
	space  *TestSpace
	images *dynamicWorkerImages
	id     string
}

func newDynamicWorkerPoolFixture(t *testing.T) *dynamicWorkerPoolFixture {
	images := enableDynamicWorkers(t)
	return &dynamicWorkerPoolFixture{space: NewTestSpace(t), images: images}
}

// pool is HCL for a pool in the space of the test. The attributes replace the ones it has by default.
func (f *dynamicWorkerPoolFixture) pool(label string, attributes ...string) string {
	text := strings.Join(attributes, "\n  ")
	for name, value := range map[string]string{"name": label, "worker_type": "Ubuntu2404", "space_id": f.space.ID} {
		if !regexp.MustCompile(`(?m)^\s*` + name + ` = `).MatchString(text) {
			text += fmt.Sprintf("\n  %s = %q", name, value)
		}
	}
	return fmt.Sprintf("resource \"octopusdeploy_dynamic_worker_pool\" %q {\n  %s\n}\n", label, text)
}

func (f *dynamicWorkerPoolFixture) test(t *testing.T, steps ...resource.TestStep) {
	t.Helper()
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps:                    steps,
	})
}

func (f *dynamicWorkerPoolFixture) saveID() resource.TestCheckFunc {
	return resource.TestCheckResourceAttrWith(dynamicWorkerPoolAddress, "id", func(value string) error {
		f.id = value
		return nil
	})
}

func (f *dynamicWorkerPoolFixture) all(t *testing.T) []workerpools.IWorkerPool {
	pools, err := workerpools.Get(octoClient, f.space.ID, workerpools.WorkerPoolsQuery{Take: 100})
	require.NoError(t, err)
	return pools.Items
}

// makeDefault does in Octopus what another user can do.
func (f *dynamicWorkerPoolFixture) makeDefault(t *testing.T, match func(workerpools.IWorkerPool) bool) {
	for _, pool := range f.all(t) {
		if match(pool) {
			pool.SetIsDefault(true)
			_, err := workerpools.Update(octoClient, pool)
			require.NoError(t, err)
			return
		}
	}
	t.Fatal("there is no such worker pool")
}

// releaseDefault gives the default back to the pool that Octopus created with the space, so that the others can be deleted.
func (f *dynamicWorkerPoolFixture) releaseDefault(t *testing.T) {
	f.makeDefault(t, func(pool workerpools.IWorkerPool) bool { return pool.GetName() == "Hosted Ubuntu" })
}

func (f *dynamicWorkerPoolFixture) isDefault(t *testing.T, name string) resource.TestCheckFunc {
	return func(*terraform.State) error {
		var defaults []string
		for _, pool := range f.all(t) {
			if pool.GetIsDefault() {
				defaults = append(defaults, pool.GetName())
			}
		}
		if len(defaults) != 1 || defaults[0] != name {
			return fmt.Errorf("the default is %v instead of %q", defaults, name)
		}
		return nil
	}
}

func (f *dynamicWorkerPoolFixture) stillExists(*terraform.State) error {
	_, err := workerpools.GetByID(octoClient, f.space.ID, f.id)
	return err
}

func dynamicWorkerPoolAction(action plancheck.ResourceActionType, checks ...plancheck.PlanCheck) resource.ConfigPlanChecks {
	return resource.ConfigPlanChecks{PreApply: append([]plancheck.PlanCheck{plancheck.ExpectResourceAction(dynamicWorkerPoolAddress, action)}, checks...)}
}

// Every step fails when the next plan is not empty.
func TestAccDynamicWorkerPoolReachesAnEmptyPlan(t *testing.T) {
	f := newDynamicWorkerPoolFixture(t)
	f.test(t,
		resource.TestStep{
			Config: f.pool("test", `name = " padded "`, `description = "a line\n"`, `sort_order = 0`, fmt.Sprintf(`space_id = %q`, strings.ToLower(f.space.ID))),
			Check:  f.saveID(),
		},
		// Octopus ignores the sort order of an existing pool.
		resource.TestStep{Config: f.pool("test", `name = "padded"`, `description = "a line"`, `sort_order = 70`), ConfigPlanChecks: dynamicWorkerPoolAction(plancheck.ResourceActionNoop)},
		// An image that this provider has never heard of.
		resource.TestStep{Config: f.pool("test", `name = "padded"`, `worker_type = "Ubuntu3004"`), ConfigPlanChecks: dynamicWorkerPoolAction(plancheck.ResourceActionUpdate)},
	)
}

// Terraform does not order the two updates, and Octopus refuses the one that gives the default away when it comes first.
func TestAccDynamicWorkerPoolMovesTheDefault(t *testing.T) {
	f := newDynamicWorkerPoolFixture(t)
	config := func(first, second, static bool) string {
		return f.pool("first", fmt.Sprintf("is_default = %v", first)) + f.pool("second", fmt.Sprintf("is_default = %v", second)) +
			fmt.Sprintf("resource \"octopusdeploy_static_worker_pool\" \"static\" {\n  name = \"static\"\n  space_id = %q\n  is_default = %v\n}\n", f.space.ID, static)
	}
	f.test(t,
		resource.TestStep{Config: config(true, false, false), Check: f.isDefault(t, "first")},
		resource.TestStep{Config: config(false, true, false), Check: f.isDefault(t, "second")},
		resource.TestStep{Config: config(false, false, true), Check: f.isDefault(t, "static")},
		resource.TestStep{Config: config(true, false, false), Check: f.isDefault(t, "first")},
		resource.TestStep{Config: config(true, true, false), PlanOnly: true, ExpectError: regexp.MustCompile(`both\s+have\s+is_default`)},
		resource.TestStep{Config: config(true, false, true), PlanOnly: true, ExpectError: regexp.MustCompile(`both\s+have\s+is_default`)},
		resource.TestStep{
			PreConfig: func() { f.releaseDefault(t) },
			Config:    f.pool("first") + f.pool("second"),
			Check:     f.isDefault(t, "Hosted Ubuntu"),
		},
	)
}

// The plan removed the default when the configuration does not name it, and Octopus refused every apply.
func TestAccDynamicWorkerPoolKeepsADefaultItDoesNotName(t *testing.T) {
	f := newDynamicWorkerPoolFixture(t)
	isTest := func(pool workerpools.IWorkerPool) bool { return pool.GetID() == f.id }
	f.test(t,
		resource.TestStep{Config: f.pool("test"), Check: f.saveID()},
		resource.TestStep{
			Config: f.pool("test", `description = "changed"`),
			ConfigPlanChecks: dynamicWorkerPoolAction(plancheck.ResourceActionUpdate, betweenPlanAndApply(func() error {
				f.makeDefault(t, isTest)
				return nil
			})),
			Check: f.isDefault(t, "test"),
		},
		resource.TestStep{Config: f.pool("test", `description = "changed"`), ConfigPlanChecks: dynamicWorkerPoolAction(plancheck.ResourceActionNoop)},
		resource.TestStep{Config: f.pool("test"), Destroy: true, ExpectError: regexp.MustCompile(`always\s+needs\s+a\s+default`)},
		resource.TestStep{PreConfig: func() { f.releaseDefault(t) }, Config: f.pool("test")},
	)
}

// Octopus checks the image in every write that names it, so a pool with a retired image could not be changed, and a
// replacement deleted the pool and then failed.
func TestAccDynamicWorkerPoolWithARetiredImage(t *testing.T) {
	f := newDynamicWorkerPoolFixture(t)
	f.test(t,
		resource.TestStep{Config: f.pool("test", `worker_type = "Windows2022"`), Check: f.saveID()},
		resource.TestStep{
			PreConfig: func() { f.images.offer("Ubuntu2404") },
			Config:    f.pool("test", `name = "renamed"`, `worker_type = "Windows2022"`),
			Check:     resource.TestCheckResourceAttr(dynamicWorkerPoolAddress, "worker_type", "Windows2022"),
		},
		resource.TestStep{
			Config:      f.pool("test", `worker_type = "Windows2022"`, `space_id = "Spaces-1"`),
			ExpectError: regexp.MustCompile(`does\s+not\s+offer\s+the\s+worker_type`),
		},
		resource.TestStep{
			PreConfig:   func() { f.images.offer() },
			Config:      f.pool("test", `worker_type = "Windows2022"`, `space_id = "Spaces-1"`),
			ExpectError: regexp.MustCompile(`only\s+exist\s+in\s+Octopus\s+Cloud`),
		},
		resource.TestStep{Config: f.pool("test", `name = "renamed"`, `worker_type = "Windows2022"`), Check: f.stillExists},
	)
}

// A new space_id deletes the pool first, so everything that Octopus would refuse has to be refused before.
func TestAccDynamicWorkerPoolRefusesAReplacementThatFails(t *testing.T) {
	f := newDynamicWorkerPoolFixture(t)
	f.test(t,
		resource.TestStep{Config: f.pool("test"), Check: f.saveID()},
		resource.TestStep{Config: f.pool("test", `name = "a/b"`, `space_id = "Spaces-1"`), ExpectError: regexp.MustCompile(`must\s+not\s+contain\s+a\s+slash`)},
		resource.TestStep{Config: f.pool("test", `space_id = "Spaces-999999"`), ExpectError: regexp.MustCompile(`holds\s+no\s+space`)},
		resource.TestStep{Config: f.pool("test"), ConfigPlanChecks: dynamicWorkerPoolAction(plancheck.ResourceActionNoop), Check: f.stillExists},
	)
}

// The create and the destroy of a renamed resource run at the same time, and both have the name.
func TestAccDynamicWorkerPoolRenamedResource(t *testing.T) {
	f := newDynamicWorkerPoolFixture(t)
	f.test(t,
		resource.TestStep{Config: f.pool("one", `name = "same"`)},
		resource.TestStep{Config: f.pool("two", `name = "same"`)},
		resource.TestStep{Config: f.pool("one", `name = "same"`)},
	)
}

func TestAccDynamicWorkerPoolImportFromAnotherSpaceAndAlreadyDeleted(t *testing.T) {
	f := newDynamicWorkerPoolFixture(t)
	f.test(t,
		resource.TestStep{Config: f.pool("test"), Check: f.saveID()},
		resource.TestStep{
			ResourceName:      dynamicWorkerPoolAddress,
			ImportState:       true,
			ImportStateVerify: true,
			ImportStateIdFunc: func(*terraform.State) (string, error) { return f.space.ID + ":" + f.id, nil },
		},
		resource.TestStep{
			Config:  f.pool("test"),
			Destroy: true,
			ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{betweenPlanAndApply(func() error {
				return workerpools.DeleteByID(octoClient, f.space.ID, f.id)
			})}},
		},
	)
}

func TestAccDynamicWorkerPoolManyAtOnce(t *testing.T) {
	f := newDynamicWorkerPoolFixture(t)
	name := acctest.RandStringFromCharSet(10, acctest.CharSetAlpha)
	f.test(t, resource.TestStep{Config: f.pool("test", "count = 20", fmt.Sprintf(`name = "%s ${count.index}"`, name))})
}
