package octopusdeploy_framework

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	fwresource "github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/require"
)

// The adversarial tests of octopusdeploy_worker_pool_sort_order. The three
// sort order resources share one implementation, which the environment
// resource's tests cover; these add what is specific to the worker pool
// collection, measured on the local server (2027.0.13664):
//
//   - the refusal Octopus gives for a worker pool order that leaves an item
//     out, which names "worker pools" and must still be recognised as a race;
//   - the space's default worker pool, which cannot be deleted and so is
//     always part of the order the resource writes;
//   - the collection being larger than the paged endpoint's default page,
//     which the provider's whole-collection read must not truncate;
//   - a worker pool's own sort_order attribute, which Octopus only uses when
//     the pool is created: a pool created with one joins the order at that
//     position, among the configured leading pools, and a re-apply of this
//     resource sends it back;
//   - IDs in lower case, which Octopus accepts and the state must keep as the
//     configuration spells them;
//   - a read of a space that is gone, which removes the resource from the
//     state instead of failing.

// The list shapes and space IDs the plan must refuse, for the worker pool
// resource. These are the shapes the environment tests refuse; the resource
// shares their schema, and these pin that the worker pool kind is wired to
// the same validators.
func TestAccWorkerPoolSortOrderRefusesInvalidValues(t *testing.T) {
	parallelExclusive(t, "worker_pool_sort_order")
	for name, test := range map[string]struct{ space, ids, want string }{
		"ID repeated exactly":         {"Spaces-1", `["WorkerPools-1", "WorkerPools-1"]`, "Repeated ID"},
		"ID repeated in another case": {"Spaces-1", `["WorkerPools-1", "workerpools-1"]`, "Repeated ID"},
		"null element":                {"Spaces-1", `["WorkerPools-1", null]`, "must not contain null elements"},
		"blank element":               {"Spaces-1", `[""]`, "Blank ID"},
		"padded element":              {"Spaces-1", `[" WorkerPools-1"]`, "Padded ID"},
		"empty list":                  {"Spaces-1", `[]`, "at least 1 elements"},
		"empty space_id":              {"", `["WorkerPools-1"]`, "space_id is empty"},
		"space_id with a path":        {"Spaces-1/workerpools", `["WorkerPools-1"]`, "not the ID of a space"},
		"space_id with dot segments":  {"Spaces-1/../Spaces-1", `["WorkerPools-1"]`, "not the ID of a space"},
		"space_id with a query":       {"Spaces-1?x=1", `["WorkerPools-1"]`, "not the ID of a space"},
		"space_id with a fragment":    {"Spaces-1#f", `["WorkerPools-1"]`, "not the ID of a space"},
		"space slug":                  {"production", `["WorkerPools-1"]`, "not the ID of a space"},
	} {
		t.Run(name, func(t *testing.T) {
			resource.Test(t, resource.TestCase{
				PreCheck:                 func() { TestAccPreCheck(t) },
				ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
				Steps: []resource.TestStep{{
					Config:      fmt.Sprintf("resource \"octopusdeploy_worker_pool_sort_order\" \"test\" {\nspace_id = %q\nworker_pool_ids = %s\n}", test.space, test.ids),
					PlanOnly:    true,
					ExpectError: regexp.MustCompile(strings.ReplaceAll(test.want, " ", `\s+`)),
				}},
			})
		})
	}
}

// The import ID is written into request paths, so it is held to the shape of a
// space ID. A worker pool ID is not a space ID, even though it names an item
// of the order this resource manages.
func TestWorkerPoolSortOrderImportRefusesIDsThatDoNotAddressASpace(t *testing.T) {
	server := sortOrderByServer(t, schemas.WorkerPoolSortOrderKind, &[]string{}, func(int) string { return "" })
	config := &Config{Address: server.URL, ApiKey: "API-AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA", SpaceID: "Spaces-1"}
	require.Empty(t, config.SetOctopus(t.Context()).Errors())
	r := &sortOrderResource{Config: config, kind: schemas.WorkerPoolSortOrderKind}

	for _, id := range []string{"", "  ", "Spaces-1/workerpools", "Spaces-1/../Spaces-1", "Spaces-1?x=1", "Spaces-1#f", "production", "Spaces-", "Environments-1", "WorkerPools-1"} {
		t.Run(fmt.Sprintf("%q", id), func(t *testing.T) {
			resp := &fwresource.ImportStateResponse{}
			r.ImportState(t.Context(), fwresource.ImportStateRequest{ID: id}, resp)
			require.True(t, resp.Diagnostics.HasError(), "import of %q was not refused", id)
			require.Equal(t, "Invalid import ID", resp.Diagnostics.Errors()[0].Summary())
		})
	}
}

// workerPoolSortOrderRaceRefusal is the refusal the local server gives for a
// worker pool order that leaves an item out, measured by writing a body built
// before another client created a pool. It names "worker pools" where the
// environment's names "environments"; the provider must recognise both.
const workerPoolSortOrderRaceRefusal = "The sort order for one or more worker pools was not specified; an item may have been added recently by another user. Please try again."

// A worker pool created between the read and the write makes Octopus refuse
// the body with its own wording. The provider reads the collection again and
// retries, so the order still converges, and an ID in lower case is matched
// without regard to case, as Octopus matches it.
func TestWorkerPoolSortOrderWriteOrderRetriesTheRaceRefusal(t *testing.T) {
	t.Run("item created mid-flight", func(t *testing.T) {
		held := []string{"WorkerPools-1", "WorkerPools-2"}
		writes := 0
		server := sortOrderByServer(t, schemas.WorkerPoolSortOrderKind, &held, func(write int) string {
			writes = write
			if write > 1 {
				return ""
			}
			// Another client adds a pool after the provider's read.
			held = append(held, "WorkerPools-3")
			return workerPoolSortOrderRaceRefusal
		})

		order, unknown, err := sortOrderByResource(t, server, schemas.WorkerPoolSortOrderKind).writeOrder("Spaces-1", []string{"workerpools-2"})
		require.NoError(t, err)
		require.Empty(t, unknown)
		require.Equal(t, []string{"WorkerPools-2", "WorkerPools-1", "WorkerPools-3"}, order)
		require.Equal(t, []string{"WorkerPools-2", "WorkerPools-1", "WorkerPools-3"}, held)
		require.Equal(t, 2, writes, "the refusal should be retried once with a fresh read")
	})

	t.Run("gives up after the attempt limit", func(t *testing.T) {
		held := []string{"WorkerPools-1"}
		writes := 0
		server := sortOrderByServer(t, schemas.WorkerPoolSortOrderKind, &held, func(write int) string {
			writes = write
			return workerPoolSortOrderRaceRefusal
		})

		_, _, err := sortOrderByResource(t, server, schemas.WorkerPoolSortOrderKind).writeOrder("Spaces-1", []string{"WorkerPools-1"})
		require.ErrorContains(t, err, "was not specified")
		require.Equal(t, sortOrderRaceAttempts, writes)
	})

	t.Run("another refusal is not retried", func(t *testing.T) {
		held := []string{"WorkerPools-1"}
		writes := 0
		server := sortOrderByServer(t, schemas.WorkerPoolSortOrderKind, &held, func(write int) string {
			writes = write
			return "You do not have permission to perform this action."
		})

		_, _, err := sortOrderByResource(t, server, schemas.WorkerPoolSortOrderKind).writeOrder("Spaces-1", []string{"WorkerPools-1"})
		require.ErrorContains(t, err, "permission")
		require.Equal(t, 1, writes)
	})

	t.Run("an unknown ID is refused before any write", func(t *testing.T) {
		held := []string{"WorkerPools-1"}
		writes := 0
		server := sortOrderByServer(t, schemas.WorkerPoolSortOrderKind, &held, func(write int) string {
			writes = write
			return ""
		})

		order, unknown, err := sortOrderByResource(t, server, schemas.WorkerPoolSortOrderKind).writeOrder("Spaces-1", []string{"WorkerPools-999999"})
		require.NoError(t, err)
		require.Equal(t, []string{"WorkerPools-999999"}, unknown)
		require.Equal(t, []string{"WorkerPools-1"}, order, "the order it would have written, which the caller must not")
		require.Equal(t, 0, writes)
	})
}

// A space that is gone answers 404 for the collection. The read must take the
// resource out of the state rather than fail every plan and destroy of a
// configuration that still names it.
func TestWorkerPoolSortOrderReadRemovesTheResourceWhenTheSpaceIsGone(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/workerpools/all") {
			w.WriteHeader(http.StatusNotFound)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"ErrorMessage": "Resource is not found or it doesn't exist in the current space context. Please contact your administrator for more information.",
				"Errors":       []string{"The space does not exist."},
			})
			return
		}
		_, _ = w.Write([]byte(`{"Version":"2099.1.1","Id":"Spaces-1","Name":"Default","Items":[{"Id":"Spaces-1","Name":"Default","IsDefault":true}],"Links":{"Self":"/api","Spaces":"/api/spaces{/id}"}}`))
	}))
	t.Cleanup(server.Close)

	r := sortOrderByResource(t, server, schemas.WorkerPoolSortOrderKind)

	schemaResp := &fwresource.SchemaResponse{}
	r.Schema(t.Context(), fwresource.SchemaRequest{}, schemaResp)
	state := tfsdk.State{Schema: schemaResp.Schema, Raw: tftypes.NewValue(schemaResp.Schema.Type().TerraformType(t.Context()), nil)}
	diags := state.SetAttribute(t.Context(), path.Root("space_id"), types.StringValue("Spaces-1"))
	list, listDiags := types.ListValue(types.StringType, []attr.Value{types.StringValue("WorkerPools-1")})
	diags.Append(listDiags...)
	diags.Append(state.SetAttribute(t.Context(), path.Root("worker_pool_ids"), list)...)
	require.False(t, diags.HasError(), "unable to seed the state: %v", diags)

	resp := &fwresource.ReadResponse{State: state}
	r.Read(t.Context(), fwresource.ReadRequest{State: state}, resp)

	require.False(t, resp.Diagnostics.HasError(), "a space that is gone must not error the read: %v", resp.Diagnostics.Errors())
	require.True(t, resp.State.Raw.IsNull(), "the resource should have been removed from the state")
}

// testAccWorkerPoolFullOrderInOctopus checks, through the API, that the
// space's worker pools begin with the test's pools in the given order and
// that the one pool beyond them - the space's default worker pool, which
// cannot be deleted - is last in the whole order.
func testAccWorkerPoolFullOrderInOctopus(spaceID *string, ids map[string]string, want []string) resource.TestCheckFunc {
	return func(*terraform.State) error {
		items, err := listSortableItems(octoClient, *spaceID, schemas.WorkerPoolSortOrderKind)
		if err != nil {
			return fmt.Errorf("unable to list the worker pools of %s: %w", *spaceID, err)
		}
		testIDs := map[string]string{}
		for suffix, id := range ids {
			testIDs[id] = suffix
		}
		var got []string
		var unmanaged []string
		for _, item := range items {
			if suffix, ok := testIDs[item.ID]; ok {
				got = append(got, suffix)
				continue
			}
			unmanaged = append(unmanaged, item.ID)
		}
		if !slices.Equal(got, want) {
			return fmt.Errorf("the test's worker pools are ordered %v, want %v", got, want)
		}
		if len(unmanaged) != 1 {
			return fmt.Errorf("the space holds %d worker pools beyond the test's, want the space's default pool only", len(unmanaged))
		}
		if items[len(items)-1].ID != unmanaged[0] {
			return fmt.Errorf("the space's default worker pool %s is not last in the order", unmanaged[0])
		}
		return nil
	}
}

// The space's default worker pool is part of the order: it cannot be deleted,
// so it is always in the collection the resource reads and writes. Ordering
// only the configured pools must leave it behind them, and IDs the
// configuration spells in lower case must apply and converge, with the state
// keeping the configured spelling.
func TestAccWorkerPoolSortOrderWithTheDefaultPool(t *testing.T) {
	parallelExclusive(t, "worker_pool_sort_order")
	localName := acctest.RandStringFromCharSet(16, acctest.CharSetAlpha)
	resourceName := "octopusdeploy_worker_pool_sort_order." + localName
	attribute := schemas.WorkerPoolSortOrderKind.Attribute

	var spaceID string
	ids := map[string]string{}
	capture := func(s *terraform.State) error {
		space, ok := s.RootModule().Resources["octopusdeploy_space."+localName]
		if !ok {
			return fmt.Errorf("space not found in state")
		}
		spaceID = space.Primary.ID
		for _, suffix := range []string{"c", "a", "b"} {
			item, ok := s.RootModule().Resources["octopusdeploy_static_worker_pool."+localName+"_"+suffix]
			if !ok {
				return fmt.Errorf("worker pool %s not found in state", suffix)
			}
			ids[suffix] = item.Primary.ID
		}
		return nil
	}

	lower := func(suffix string) string { return strings.ToLower(ids[suffix]) }

	checkLower := func(index int, suffix string) resource.TestCheckFunc {
		return func(s *terraform.State) error {
			rs, ok := s.RootModule().Resources[resourceName]
			if !ok {
				return fmt.Errorf("sort order resource not found in state")
			}
			got := rs.Primary.Attributes[fmt.Sprintf("%s.%d", attribute, index)]
			if want := lower(suffix); got != want {
				return fmt.Errorf("%s.%d = %q, want %q", attribute, index, got, want)
			}
			return nil
		}
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccSortOrderConfig(workerPoolSortOrderTest, localName, []string{"c", "a", "b"}),
				Check: resource.ComposeTestCheckFunc(
					capture,
					testAccWorkerPoolFullOrderInOctopus(&spaceID, ids, []string{"c", "a", "b"}),
				),
			},
			{
				// The same pools, named in lower case. Octopus compares IDs
				// without regard to case and answers its own spelling; the
				// state must keep the configured spelling so the next plan is
				// empty.
				Config: testAccWorkerPoolSortOrderLiteralIDsConfig(localName, []string{"c", "a", "b"}),
				Check: resource.ComposeTestCheckFunc(
					checkLower(0, "c"),
					checkLower(1, "a"),
					checkLower(2, "b"),
					testAccWorkerPoolFullOrderInOctopus(&spaceID, ids, []string{"c", "a", "b"}),
				),
			},
			{
				Config: testAccWorkerPoolSortOrderLiteralIDsConfig(localName, []string{"c", "a", "b"}),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
			},
		},
	})
}

// testAccWorkerPoolSortOrderLiteralIDsConfig is the shared sort order config
// with the pools a, b and c still created, but the sort order resource naming
// them with lower(octopusdeploy_static_worker_pool.<name>.id), so the plan
// holds the IDs in lower case while the server answers its own spelling.
func testAccWorkerPoolSortOrderLiteralIDsConfig(localName string, suffixes []string) string {
	var config strings.Builder
	fmt.Fprintf(&config, `
resource "octopusdeploy_space" "%[1]s" {
  name                  = "%[1]s"
  space_managers_teams  = ["teams-everyone"]
  is_task_queue_stopped = true
}
`, localName)

	for _, suffix := range []string{"a", "b", "c"} {
		fmt.Fprintf(&config, "\nresource %q \"%s_%s\" {%s\n}\n", workerPoolSortOrderTest.itemType, localName, suffix, fmt.Sprintf(workerPoolSortOrderTest.itemBody, localName, suffix))
	}

	references := make([]string, 0, len(suffixes))
	for _, suffix := range suffixes {
		references = append(references, fmt.Sprintf("lower(%s.%s_%s.id)", workerPoolSortOrderTest.itemType, localName, suffix))
	}

	fmt.Fprintf(&config, `
resource "octopusdeploy_worker_pool_sort_order" "%[1]s" {
  space_id = octopusdeploy_space.%[1]s.id
  worker_pool_ids = [%[2]s]
}
`, localName, strings.Join(references, ", "))

	return config.String()
}

// The provider reads the whole collection, not the paged endpoint's first
// page. Twelve pools - more than the paged endpoint answers by default -
// must all be in the order the resource writes; were the read truncated, the
// body would leave pools out and Octopus would refuse it.
func TestAccWorkerPoolSortOrderOrdersACollectionLargerThanTheDefaultPage(t *testing.T) {
	parallelExclusive(t, "worker_pool_sort_order")
	localName := acctest.RandStringFromCharSet(16, acctest.CharSetAlpha)
	const count = 12

	order := make([]int, 0, count)
	for i := count - 1; i >= 0; i-- {
		order = append(order, i)
	}

	var spaceID string
	ids := map[int]string{}
	capture := func(s *terraform.State) error {
		space, ok := s.RootModule().Resources["octopusdeploy_space."+localName]
		if !ok {
			return fmt.Errorf("space not found in state")
		}
		spaceID = space.Primary.ID
		for i := 0; i < count; i++ {
			item, ok := s.RootModule().Resources[fmt.Sprintf("octopusdeploy_static_worker_pool.%s_pool%02d", localName, i)]
			if !ok {
				return fmt.Errorf("worker pool %02d not found in state", i)
			}
			ids[i] = item.Primary.ID
		}
		return nil
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{{
			Config: testAccWorkerPoolSortOrderManyPoolsConfig(localName, count, order),
			Check: resource.ComposeTestCheckFunc(
				capture,
				func(*terraform.State) error {
					items, err := listSortableItems(octoClient, spaceID, schemas.WorkerPoolSortOrderKind)
					if err != nil {
						return fmt.Errorf("unable to list the worker pools of %s: %w", spaceID, err)
					}
					if len(items) != count+1 {
						return fmt.Errorf("the space answers %d worker pools, want the %d configured plus its default pool", len(items), count)
					}
					for pos, i := range order {
						if items[pos].ID != ids[i] {
							return fmt.Errorf("position %d of the order is %s, want pool%02d (%s)", pos, items[pos].ID, i, ids[i])
						}
					}
					return nil
				},
			),
		}},
	})
}

func testAccWorkerPoolSortOrderManyPoolsConfig(localName string, count int, order []int) string {
	var config strings.Builder
	fmt.Fprintf(&config, `
resource "octopusdeploy_space" "%[1]s" {
  name                  = "%[1]s"
  space_managers_teams  = ["teams-everyone"]
  is_task_queue_stopped = true
}
`, localName)

	for i := 0; i < count; i++ {
		poolResource := fmt.Sprintf("%s_pool%02d", localName, i)
		poolName := fmt.Sprintf("%s-pool%02d", localName, i)
		spaceRef := fmt.Sprintf("octopusdeploy_space.%s.id", localName)
		fmt.Fprintf(&config, "\nresource \"octopusdeploy_static_worker_pool\" %q {\n  name     = %q\n  space_id = %s\n}\n", poolResource, poolName, spaceRef)
	}

	references := make([]string, 0, len(order))
	for _, i := range order {
		references = append(references, fmt.Sprintf("octopusdeploy_static_worker_pool.%s_pool%02d.id", localName, i))
	}

	fmt.Fprintf(&config, `
resource "octopusdeploy_worker_pool_sort_order" "%[1]s" {
  space_id = octopusdeploy_space.%[1]s.id
  worker_pool_ids = [%[2]s]
}
`, localName, strings.Join(references, ", "))

	return config.String()
}

// A worker pool's own sort_order attribute is only used when the pool is
// created: Octopus ignores a change to an existing pool, so the sort order
// resource and the pool resource cannot change the order back and forth. A
// pool created with an explicit sort_order ties with the pool at that
// position and joins behind it, which can land it among the configured
// leading pools; measured on 2027.0.13664, a pool created with SortOrder 1
// joins behind the pool at position 1, stably. Naming the landed order
// converges with an empty plan, and removing the pool from the configured
// leading list plans an update that sends it back.
//
// The pool resource ignores later changes to its sort_order: the sort order
// resource's write gives every pool the position number it holds, so the
// stored value of a pool created with an explicit sort_order no longer
// matches the configuration after the first write, and Octopus refuses to
// store a new one. That is the defect the static worker pool's own schema
// describes, and this test works around it rather than repeating it.
func TestAccWorkerPoolSortOrderPoolCreatedWithSortOrderJoinsTheOrder(t *testing.T) {
	parallelExclusive(t, "worker_pool_sort_order")
	localName := acctest.RandStringFromCharSet(16, acctest.CharSetAlpha)
	resourceName := "octopusdeploy_worker_pool_sort_order." + localName
	attribute := schemas.WorkerPoolSortOrderKind.Attribute

	var spaceID string
	ids := map[string]string{}
	captureABC := func(s *terraform.State) error {
		return captureWorkerPools(s, localName, &spaceID, ids, []string{"c", "a", "b"})
	}
	captureABCD := func(s *terraform.State) error {
		return captureWorkerPools(s, localName, &spaceID, ids, []string{"c", "a", "b", "d"})
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccSortOrderConfig(workerPoolSortOrderTest, localName, []string{"c", "a", "b"}),
				Check: resource.ComposeTestCheckFunc(
					captureABC,
					testAccWorkerPoolFullOrderInOctopus(&spaceID, ids, []string{"c", "a", "b"}),
				),
			},
			{
				// A pool created with sort_order = 1 joins the order behind
				// the pool already at position 1, among the configured leading
				// pools. Naming the landed order converges: the write
				// normalises the positions and the next plan is empty.
				Config: testAccWorkerPoolSortOrderConfigWithSortOrderPool(localName, []string{"c", "a", "d", "b"}),
				Check: resource.ComposeTestCheckFunc(
					captureABCD,
					testAccWorkerPoolFullOrderInOctopus(&spaceID, ids, []string{"c", "a", "d", "b"}),
				),
			},
			{
				// Removing the pool from the leading list plans an update and
				// sends it back behind the configured pools.
				Config: testAccWorkerPoolSortOrderConfigWithSortOrderPool(localName, []string{"c", "a", "b"}),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(resourceName, plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrPair(resourceName, attribute+".0", "octopusdeploy_static_worker_pool."+localName+"_c", "id"),
					resource.TestCheckResourceAttrPair(resourceName, attribute+".1", "octopusdeploy_static_worker_pool."+localName+"_a", "id"),
					resource.TestCheckResourceAttrPair(resourceName, attribute+".2", "octopusdeploy_static_worker_pool."+localName+"_b", "id"),
					testAccWorkerPoolFullOrderInOctopus(&spaceID, ids, []string{"c", "a", "b", "d"}),
				),
			},
			{
				Config: testAccWorkerPoolSortOrderConfigWithSortOrderPool(localName, []string{"c", "a", "b"}),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
			},
		},
	})
}

func captureWorkerPools(s *terraform.State, localName string, spaceID *string, ids map[string]string, suffixes []string) error {
	space, ok := s.RootModule().Resources["octopusdeploy_space."+localName]
	if !ok {
		return fmt.Errorf("space not found in state")
	}
	*spaceID = space.Primary.ID
	for _, suffix := range suffixes {
		item, ok := s.RootModule().Resources["octopusdeploy_static_worker_pool."+localName+"_"+suffix]
		if !ok {
			return fmt.Errorf("worker pool %s not found in state", suffix)
		}
		ids[suffix] = item.Primary.ID
	}
	return nil
}

// testAccWorkerPoolSortOrderConfigWithSortOrderPool is the shared sort order
// config with an extra pool d created with an explicit sort_order of 1, so it
// joins the leading order among pools a, b and c.
//
// The pool resource ignores later changes to its sort_order. A worker pool's
// sort_order is only stored when the pool is created: the sort order
// resource's write gives every pool the position number it holds, so the
// stored value of d no longer matches the configuration after the first
// write, and Octopus refuses a new one for an existing pool. Without
// ignore_changes that leaves a permanent diff on d and the refresh plan is
// never empty. The interaction between the two resources is what the test
// pins, not the sort_order attribute of d after the first write.
func testAccWorkerPoolSortOrderConfigWithSortOrderPool(localName string, order []string) string {
	var config strings.Builder
	fmt.Fprintf(&config, `
resource "octopusdeploy_space" "%[1]s" {
  name                  = "%[1]s"
  space_managers_teams  = ["teams-everyone"]
  is_task_queue_stopped = true
}
`, localName)

	for _, suffix := range []string{"a", "b", "c"} {
		fmt.Fprintf(&config, "\nresource %q \"%s_%s\" {%s\n}\n", workerPoolSortOrderTest.itemType, localName, suffix, fmt.Sprintf(workerPoolSortOrderTest.itemBody, localName, suffix))
	}

	fmt.Fprintf(&config, `
resource "octopusdeploy_static_worker_pool" "%[1]s_d" {
  name       = "%[1]s-d"
  space_id   = octopusdeploy_space.%[1]s.id
  sort_order = 1

  lifecycle {
    ignore_changes = [sort_order]
  }
}
`, localName)

	references := make([]string, 0, len(order))
	for _, suffix := range order {
		references = append(references, fmt.Sprintf("%s.%s_%s.id", workerPoolSortOrderTest.itemType, localName, suffix))
	}

	fmt.Fprintf(&config, `
resource "octopusdeploy_worker_pool_sort_order" "%[1]s" {
  space_id = octopusdeploy_space.%[1]s.id
  worker_pool_ids = [%[2]s]
}
`, localName, strings.Join(references, ", "))

	return config.String()
}
