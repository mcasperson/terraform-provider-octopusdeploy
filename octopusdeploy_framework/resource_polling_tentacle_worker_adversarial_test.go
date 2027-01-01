package octopusdeploy_framework

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/workers"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal/errors"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	fwresource "github.com/hashicorp/terraform-plugin-framework/resource"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Adversarial tests for octopusdeploy_polling_tentacle_worker, measured against the local
// server (2027.0.13669) with direct API probes:
//
//   - Octopus trims the worker name (padded names stored trimmed) and refuses blank,
//     over-long and reserved ("all") names; names are unique per space. The provider
//     refuses those while planning instead of applying and showing a permanent diff.
//   - Thumbprints must be non-empty hexadecimal, checked before trimming, so a padded
//     thumbprint is refused too.
//   - The URI scheme check is case-sensitive StartsWith("poll"): "POLL://" and
//     "https://…" are refused, while "pollfoo://", "poll:/" and "poll:///" are stored
//     as-is, and a port above 65535 / non-numeric port / space in host answers a 500.
//     The provider refuses all of these while planning.
//   - A null worker-pool element answers a 500; a malformed policy/pool ID answers a
//     404. Both are refused while planning.
//   - Octopus cannot move a worker to another space, so space_id requires replacement.
//   - Deleting a worker that is already gone answered a 404 and blocked destroy; the
//     delete now treats a missing worker as deleted.
func TestPollingTentacleWorkerSpaceIDRequiresReplace(t *testing.T) {
	s := schemas.PollingTentacleWorkerSchema{}.GetResourceSchema()
	sa, ok := s.Attributes["space_id"].(resourceSchema.StringAttribute)
	require.True(t, ok)
	require.Len(t, sa.PlanModifiers, 2, "space_id must keep UseStateForUnknown and add RequiresReplace")
}

func TestPollingTentacleWorkerImportRejectsMalformedID(t *testing.T) {
	r := NewPollingTentacleWorkerResource().(*pollingTentacleWorkerResource)
	resp := &fwresource.ImportStateResponse{}
	r.ImportState(context.Background(), fwresource.ImportStateRequest{ID: "Workers-abc"}, resp)
	assert.True(t, resp.Diagnostics.HasError())
	assert.Contains(t, resp.Diagnostics.Errors()[0].Detail(), "not a worker ID")
}

func TestAccPollingTentacleWorkerAdversarialRefusals(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(16, acctest.CharSetAlpha)
	worker := func(name, thumbprint, uri, policy string, pools string) string {
		return fmt.Sprintf(`resource "octopusdeploy_polling_tentacle_worker" "test" {
  name              = %q
  machine_policy_id = %q
  worker_pool_ids   = [%s]
  thumbprint        = %q
  uri               = %q
}`, name, policy, pools, thumbprint, uri)
	}
	base := func(name, thumbprint, uri string) string {
		return worker(name, thumbprint, uri, "MachinePolicies-1", `"WorkerPools-1"`)
	}

	for testName, test := range map[string]struct{ config, want string }{
		"padded name":        {base(" "+name+" ", "abcdef", "poll://abc/"), "Padded Worker Name"},
		"blank name":         {base("   ", "abcdef", "poll://abc/"), "Blank Worker Name"},
		"name too long":      {base(strings.Repeat("x", 201), "abcdef", "poll://abc/"), "Worker Name Too Long"},
		"reserved name":      {base("all", "abcdef", "poll://abc/"), "Reserved Worker Name"},
		"non-hex thumbprint": {base(name, "xyz", "poll://abc/"), "Invalid Tentacle Thumbprint"},
		"padded thumbprint":  {base(name, " abcdef ", "poll://abc/"), "Invalid Tentacle Thumbprint"},
		"empty thumbprint":   {base(name, "", "poll://abc/"), "Invalid Tentacle Thumbprint"},
		"uppercase POLL":     {base(name, "abcdef", "POLL://abc/"), "Invalid Tentacle URI"},
		"https uri":          {base(name, "abcdef", "https://abc/"), "Invalid Tentacle URI"},
		"pollfoo uri":        {base(name, "abcdef", "pollfoo://abc/"), "Invalid Tentacle URI"},
		"single slash uri":   {base(name, "abcdef", "poll:/abc"), "Invalid Tentacle URI"},
		"empty host uri":     {base(name, "abcdef", "poll:///x"), "Invalid Tentacle URI"},
		"port too high uri":  {base(name, "abcdef", "poll://abc:99999/"), "Invalid Tentacle URI"},
		"space in host uri":  {base(name, "abcdef", "poll://my host/"), "Invalid URL"},
		"bad machine policy": {worker(name, "abcdef", "poll://abc/", "NotAPolicy", `"WorkerPools-1"`), "machine_policy_id must be"},
		"bad worker pool":    {worker(name, "abcdef", "poll://abc/", "MachinePolicies-1", `"NotAPool"`), "worker_pool_ids must be"},
		"null worker pool":   {worker(name, "abcdef", "poll://abc/", "MachinePolicies-1", `null`), "null"},
	} {
		t.Run(testName, func(t *testing.T) {
			resource.Test(t, resource.TestCase{
				PreCheck:                 func() { TestAccPreCheck(t) },
				ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
				Steps: []resource.TestStep{{
					Config:      test.config,
					PlanOnly:    true,
					ExpectError: regexp.MustCompile(test.want),
				}},
			})
		})
	}
}

// A worker deleted out of band between the plan and the apply must not block
// `terraform destroy` with a 404.
func TestAccPollingTentacleWorkerDeletedBeforeTheDestroy(t *testing.T) {
	t.Parallel()
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	addr := "octopusdeploy_polling_tentacle_worker." + localName
	id := ""

	fixtures := fmt.Sprintf(`
resource "octopusdeploy_machine_policy" "%[1]s" {
  name = "Polling policy %[1]s"
}
resource "octopusdeploy_static_worker_pool" "%[1]s" {
  name       = "Polling pool %[1]s"
  sort_order = 47
}
`, localName)

	withWorker := fixtures + fmt.Sprintf(`
resource "octopusdeploy_polling_tentacle_worker" "%[1]s" {
  name              = "%[1]s worker"
  machine_policy_id = octopusdeploy_machine_policy.%[1]s.id
  worker_pool_ids   = [octopusdeploy_static_worker_pool.%[1]s.id]
  uri               = "poll://deleted-before-destroy/"
  thumbprint        = "abcdef"
}
`, localName, localName, localName)

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testPollingTentacleWorkerCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: withWorker,
				Check: resource.TestCheckResourceAttrWith(addr, "id", func(value string) error {
					id = value
					return nil
				}),
			},
			{
				Config: fixtures,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(addr, plancheck.ResourceActionDestroy),
						betweenPlanAndApply(func() error {
							return workers.DeleteByID(octoClient, octoClient.GetSpaceID(), id)
						}),
					},
				},
				Check: func(*terraform.State) error {
					if _, err := workers.GetByID(octoClient, octoClient.GetSpaceID(), id); !errors.IsNotFound(err) {
						return fmt.Errorf("expected the worker to be gone, got %v", err)
					}
					return nil
				},
			},
		},
	})
}

// is_disabled = false must answer only enabled workers: the typed query dropped
// the false as a zero value and Octopus read a missing filter as "either state".
func TestAccDataSourcePollingTentacleWorkersDisabledFalse(t *testing.T) {
	t.Parallel()
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	dataPrefix := "data.octopusdeploy_polling_tentacle_workers." + localName

	config := fmt.Sprintf(`
resource "octopusdeploy_polling_tentacle_worker" "%[1]s_enabled" {
  name              = "%[1]s enabled"
  machine_policy_id = "MachinePolicies-1"
  worker_pool_ids   = ["WorkerPools-1"]
  uri               = "poll://enabled-%[1]s/"
  thumbprint        = "abcdef"
}
resource "octopusdeploy_polling_tentacle_worker" "%[1]s_disabled" {
  name              = "%[1]s disabled"
  machine_policy_id = "MachinePolicies-1"
  worker_pool_ids   = ["WorkerPools-1"]
  uri               = "poll://disabled-%[1]s/"
  thumbprint        = "abcdef"
  is_disabled       = true
}
data "octopusdeploy_polling_tentacle_workers" "%[1]s" {
  partial_name = "%[1]s"
  is_disabled  = false
  depends_on   = [octopusdeploy_polling_tentacle_worker.%[1]s_enabled, octopusdeploy_polling_tentacle_worker.%[1]s_disabled]
}
`, localName)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{{
			Config: config,
			Check: resource.ComposeTestCheckFunc(
				resource.TestCheckResourceAttr(dataPrefix, "polling_tentacle_workers.#", "1"),
				resource.TestCheckResourceAttrPair(dataPrefix, "polling_tentacle_workers.0.id", "octopusdeploy_polling_tentacle_worker."+localName+"_enabled", "id"),
			),
		}},
	})
}
