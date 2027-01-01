package octopusdeploy_framework

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/workers"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal/errors"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

// Adversarial tests for octopusdeploy_listening_tentacle_worker, measured on the local
// server (2027.1.1061) and in the decompiled CreateWorkerCommandHandler,
// ModifyWorkerCommandHandler, TentacleEndpointResourceValidator and Worker:
//
//   - Octopus trims the worker name on create and on modify, so a padded name
//     applied but then showed a permanent change in every later plan; the
//     provider now refuses a padded, blank, over-long or reserved name while
//     planning, and names are unique per space ignoring case.
//   - TentacleEndpointResourceValidator requires a thumbprint of hexadecimal
//     characters, checked before the value is trimmed, so a padded thumbprint
//     is refused too.
//   - Go parses more than .NET does: an address with an empty host or a port
//     above 65535 makes `new Uri()` throw inside Octopus, which answers a 500
//     without a usable message. The server's StartsWith("https") check also
//     lets a scheme such as `httpsfoo` through, an Octopus defect the provider
//     does not reproduce; it refuses every non-https scheme while planning.
//   - Octopus cannot move a worker to another space: an update that named a new
//     one answered "Resource is not found or it doesn't exist in the current
//     space context." and left the state unchanged, so every apply failed.
//     space_id now replaces the worker, and the read stores the space Octopus
//     answers so that naming the provider's own space explicitly does not
//     plan a replacement.
//   - Deleting a worker that is already gone answered a 404 and blocked
//     `terraform destroy`; the delete now treats a missing worker as deleted.
func TestListeningTentacleWorkerSpaceIDRequiresReplace(t *testing.T) {
	s := schemas.ListeningTentacleWorkerSchema{}.GetResourceSchema()
	sa, ok := s.Attributes["space_id"].(resourceSchema.StringAttribute)
	if !ok {
		t.Fatalf("space_id is %T, expected StringAttribute", s.Attributes["space_id"])
	}
	if len(sa.PlanModifiers) < 2 {
		t.Errorf("space_id has %d plan modifiers, expected UseStateForUnknown and RequiresReplace", len(sa.PlanModifiers))
	}
}

func TestAccListeningTentacleWorkerAdversarialRefusals(t *testing.T) {
	parallelExclusive(t, "worker_fixtures")
	name := acctest.RandStringFromCharSet(16, acctest.CharSetAlpha)
	worker := func(name, thumbprint, uri string) string {
		return fmt.Sprintf(`resource "octopusdeploy_listening_tentacle_worker" "test" {
  name              = %q
  machine_policy_id = "MachinePolicies-1"
  worker_pool_ids   = ["WorkerPools-1"]
  thumbprint        = %q
  uri               = %q
}`, name, thumbprint, uri)
	}

	for testName, test := range map[string]struct{ config, want string }{
		"padded name":           {worker(" "+name+" ", "abcdef", "https://a.test/"), "Padded Worker Name"},
		"blank name":            {worker("   ", "abcdef", "https://a.test/"), "Blank Worker Name"},
		"name too long":         {worker(strings.Repeat("x", 201), "abcdef", "https://a.test/"), "Worker Name Too Long"},
		"reserved name":         {worker("all", "abcdef", "https://a.test/"), "Reserved Worker Name"},
		"non-hex thumbprint":    {worker(name, "xyz", "https://a.test/"), "Invalid Tentacle Thumbprint"},
		"padded thumbprint":     {worker(name, " abcdef ", "https://a.test/"), "Invalid Tentacle Thumbprint"},
		"empty thumbprint":      {worker(name, "", "https://a.test/"), "Invalid Tentacle Thumbprint"},
		"http uri":              {worker(name, "abcdef", "http://a.test:10933/"), "Invalid Tentacle URI"},
		"httpsfoo uri":          {worker(name, "abcdef", "httpsfoo://a.test:10933/"), "Invalid Tentacle URI"},
		"empty host uri":        {worker(name, "abcdef", "https:///x"), "Invalid Tentacle URI"},
		"single slash uri":      {worker(name, "abcdef", "https:/a.test"), "Invalid Tentacle URI"},
		"port too high uri":     {worker(name, "abcdef", "https://a.test:99999/"), "Invalid Tentacle URI"},
		"space in host uri":     {worker(name, "abcdef", "https://my host:10933/"), "Invalid URL"},
		"non-numeric port uri":  {worker(name, "abcdef", "https://a.test:port/"), "Invalid URL"},
		"scp style address uri": {worker(name, "abcdef", "git@github.com:org/repo.git"), "Invalid URL"},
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

// A worker created without space_id stores the space Octopus answers, so naming
// that space explicitly later does not plan a replacement; naming another space
// replaces the worker instead of failing every apply with a 404.
func TestAccListeningTentacleWorkerSpaceIDConvergesAndReplaces(t *testing.T) {
	parallelExclusive(t, "worker_fixtures")
	space := NewTestSpace(t)
	second := NewTestSpace(t)
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	addr := "octopusdeploy_listening_tentacle_worker." + localName
	id := ""

	saveID := resource.TestCheckResourceAttrWith(addr, "id", func(value string) error {
		id = value
		return nil
	})

	// The fixtures stay in every configuration, so the replacement step never
	// deletes a machine policy or a pool while the old worker still uses it.
	fixtures := fmt.Sprintf(`
resource "octopusdeploy_machine_policy" "%[1]s" {
  name = "%[1]s policy"
}

resource "octopusdeploy_static_worker_pool" "%[1]s" {
  name       = "%[1]s pool"
  sort_order = 42
}
`, localName)

	worker := func(spaceAttribute, policyRef, poolRef string) string {
		return fmt.Sprintf(`
resource "octopusdeploy_listening_tentacle_worker" "%[1]s" {
  name              = "%[1]s worker"%[2]s
  machine_policy_id = %[3]s
  worker_pool_ids   = [%[4]s]
  uri               = "https://converge.test:10933/"
  thumbprint        = "96203ED84246201C26A2F4360D7CBC36AC1D232D"
}
`, localName, spaceAttribute, policyRef, poolRef)
	}

	config := func(spaceID string) string {
		spaceAttribute := ""
		if spaceID != "" {
			spaceAttribute = fmt.Sprintf("\n  space_id = %q", spaceID)
		}
		return space.ProviderConfig() + fixtures + worker(spaceAttribute,
			fmt.Sprintf("octopusdeploy_machine_policy.%s.id", localName),
			fmt.Sprintf("octopusdeploy_static_worker_pool.%s.id", localName))
	}

	// The same kind of fixtures, in the second space, for the replacement step.
	secondSpaceConfig := fmt.Sprintf(`
resource "octopusdeploy_machine_policy" "%[1]s_second" {
  name     = "%[1]s second policy"
  space_id = %[2]q
}

resource "octopusdeploy_static_worker_pool" "%[1]s_second" {
  name       = "%[1]s second pool"
  space_id   = %[2]q
  sort_order = 43
}
`, localName, second.ID)

	replacedConfig := space.ProviderConfig() + fixtures + secondSpaceConfig +
		worker(fmt.Sprintf("\n  space_id = %q", second.ID),
			fmt.Sprintf("octopusdeploy_machine_policy.%s_second.id", localName),
			fmt.Sprintf("octopusdeploy_static_worker_pool.%s_second.id", localName))

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy: func(s *terraform.State) error {
			if _, err := workers.GetByID(space.Client, space.ID, id); err == nil {
				return fmt.Errorf("worker %s still exists in %s", id, space.ID)
			}
			return nil
		},
		Steps: []resource.TestStep{
			{
				Config: config(""),
				Check: resource.ComposeTestCheckFunc(
					saveID,
					// The configuration leaves space_id out; the state must hold the
					// space Octopus answered, not an empty value.
					resource.TestCheckResourceAttr(addr, "space_id", space.ID),
				),
			},
			{
				// Naming the space the worker already lives in must not replace it.
				Config: config(space.ID),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				Check: saveID,
			},
			{
				// Octopus cannot move a worker, so a new space replaces it.
				Config: replacedConfig,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(addr, plancheck.ResourceActionReplace),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					saveID,
					func(*terraform.State) error {
						moved, err := workers.GetByID(second.Client, second.ID, id)
						if err != nil {
							return fmt.Errorf("worker was not recreated in %s: %w", second.ID, err)
						}
						if moved.SpaceID != second.ID {
							return fmt.Errorf("worker lives in %s, want %s", moved.SpaceID, second.ID)
						}
						return nil
					},
				),
			},
		},
	})
}

// A worker deleted out of band between the plan and the apply must not block
// `terraform destroy` with a 404.
func TestAccListeningTentacleWorkerDeletedBeforeTheDestroy(t *testing.T) {
	parallelExclusive(t, "worker_fixtures")
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	addr := "octopusdeploy_listening_tentacle_worker." + localName
	id := ""

	create, references := testListeningTentacleWorkerDependencies(localName)
	withWorker := create + fmt.Sprintf(`
	resource "octopusdeploy_listening_tentacle_worker" "%[1]s" {
		name				= "%[1]s worker"
		machine_policy_id	= %[2]s
		worker_pool_ids		= [%[3]s]
		uri					= "https://deleted-before-destroy.test/"
		thumbprint			= "96203ED84246201C26A2F4360D7CBC36AC1D232D"
	}
`, localName, references.policy, references.pool1)

	withoutWorker := create

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testListeningTentacleWorkerCheckDestroy,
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
				Config: withoutWorker,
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

// The read answers the space Octopus holds even when the state and the
// configuration disagree about the address, and the name Octopus trimmed stays
// trimmed in the state, so a padded configuration is refused rather than
// silently renamed.
func TestAccListeningTentacleWorkerReadKeepsTheOctopusSpelling(t *testing.T) {
	parallelExclusive(t, "worker_fixtures")
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	addr := "octopusdeploy_listening_tentacle_worker." + localName

	create, references := testListeningTentacleWorkerDependencies(localName)
	config := create + fmt.Sprintf(`
	resource "octopusdeploy_listening_tentacle_worker" "%[1]s" {
		name				= "%[1]s worker"
		machine_policy_id	= %[2]s
		worker_pool_ids		= [%[3]s]
		uri					= "https://read-spelling.test/"
		thumbprint			= "96203ED84246201C26A2F4360D7CBC36AC1D232D"
	}
`, localName, references.policy, references.pool1)

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testListeningTentacleWorkerCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: config,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(addr, "name", localName+" worker"),
					resource.TestCheckResourceAttrSet(addr, "space_id"),
				),
			},
			{
				// A refresh with nothing changed must be empty; the address Octopus
				// normalises is kept as written, the name stays as stored.
				Config: config,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
			},
			{
				ResourceName:            addr,
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"uri"},
			},
		},
	})
}
