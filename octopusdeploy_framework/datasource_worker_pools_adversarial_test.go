package octopusdeploy_framework

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/newclient"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/require"
)

// workerPoolsInt32Max is the largest take and skip the Octopus server accepts; anything
// past it is refused with "is not a valid value for Int32".
const workerPoolsInt32Max = 2147483647

const workerPoolsDataSourceAddress = "data.octopusdeploy_worker_pools.test"

// workerPoolsFixture is an isolated space whose worker pools are created straight
// through the API. The data source under test reads whatever the API answers, not
// what created it. A new space always holds one Default Worker Pool of its own, so
// a fixture with n added pools answers n + 1.
type workerPoolsFixture struct {
	space *TestSpace
}

func newWorkerPoolsFixture(t *testing.T) *workerPoolsFixture {
	t.Helper()
	return &workerPoolsFixture{space: NewTestSpace(t)}
}

func (f *workerPoolsFixture) addPool(t *testing.T, name string) string {
	t.Helper()
	return f.addPoolWithDescription(t, name, "")
}

func (f *workerPoolsFixture) addPoolWithDescription(t *testing.T, name, description string) string {
	t.Helper()
	created, err := newclient.Post[workerPoolsPoolDocument](f.space.Client.HttpSession(),
		"/api/"+f.space.ID+"/workerpools",
		map[string]any{
			"Name":           name,
			"Description":    description,
			"WorkerPoolType": "StaticWorkerPool",
		})
	require.NoError(t, err)
	return created.Id
}

type workerPoolsPoolDocument struct {
	Id string `json:"Id"`
}

// addPools creates count pools named <prefix>01 to <prefix>count and answers their names.
func (f *workerPoolsFixture) addPools(t *testing.T, count int, prefix string) []string {
	t.Helper()
	names := make([]string, 0, count)
	for i := 1; i <= count; i++ {
		name := fmt.Sprintf("%s%02d", prefix, i)
		f.addPool(t, name)
		names = append(names, name)
	}
	return names
}

// config is the HCL of the data source under test. The provider is pinned to the
// fixture's space as well, so a data source without a space_id reads the same space.
func (f *workerPoolsFixture) config(attributes ...string) string {
	return fmt.Sprintf(`
provider "octopusdeploy" {
  space_id = %q
}

data "octopusdeploy_worker_pools" "test" {
  space_id = %q
  %s
}
`, f.space.ID, f.space.ID, strings.Join(attributes, "\n  "))
}

// checkWorkerPoolNames asserts that the data source answered exactly the given
// pools. The server's order is not part of the contract the data source documents,
// so the check compares the set of names.
func checkWorkerPoolNames(address string, names ...string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		dataSource, ok := s.RootModule().Resources[address]
		if !ok {
			return fmt.Errorf("data source %s is not in the state", address)
		}
		answered := answeredWorkerPoolNames(dataSource)
		expected := append([]string{}, names...)
		sort.Strings(answered)
		sort.Strings(expected)
		if strings.Join(answered, ",") != strings.Join(expected, ",") {
			return fmt.Errorf("the data source answered %v, want %v", answered, expected)
		}
		return nil
	}
}

func answeredWorkerPoolNames(dataSource *terraform.ResourceState) []string {
	names := []string{}
	for key, value := range dataSource.Primary.Attributes {
		if strings.HasPrefix(key, "worker_pools.") && strings.HasSuffix(key, ".name") {
			names = append(names, value)
		}
	}
	return names
}

// The server answers the worker pools collection with 10 items when the query does
// not ask for more, so a data source that passes an empty query through drops
// every pool past the first page without a word. partial_name has the same defect:
// the server narrows the collection but still answers only its first page.
func TestAccDataSourceWorkerPoolsReturnsEveryPoolPastTheDefaultPage(t *testing.T) {
	t.Parallel()
	f := newWorkerPoolsFixture(t)
	added := f.addPools(t, 12, "AdvProbePool")
	names := append([]string{"Default Worker Pool"}, added...)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: f.config(),
				Check:  checkWorkerPoolNames(workerPoolsDataSourceAddress, names...),
			},
			{
				// An author who pages gets the page they asked for.
				Config: f.config("take = 5"),
				Check:  resource.TestCheckResourceAttr(workerPoolsDataSourceAddress, "worker_pools.#", "5"),
			},
			{
				Config: f.config("skip = 12"),
				Check:  resource.TestCheckResourceAttr(workerPoolsDataSourceAddress, "worker_pools.#", "1"),
			},
			{
				// partial_name narrows on the server, which still answers 10 at a
				// time unless the query asks for the whole collection.
				Config: f.config(`partial_name = "AdvProbePool"`),
				Check:  checkWorkerPoolNames(workerPoolsDataSourceAddress, added...),
			},
		},
	})
}

// name is matched in memory, after the page arrived, and case-sensitively. A pool
// past the server's first page of 10 could never be found, and neither could a
// name in another case, although Octopus itself answers a case-insensitive name.
func TestAccDataSourceWorkerPoolsNameFilterFindsPoolsPastTheDefaultPage(t *testing.T) {
	t.Parallel()
	f := newWorkerPoolsFixture(t)
	f.addPools(t, 12, "AdvNamePool")

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				// AdvNamePool11 is the 12th pool of the space: past the first page.
				Config: f.config(`name = "AdvNamePool11"`),
				Check:  checkWorkerPoolNames(workerPoolsDataSourceAddress, "AdvNamePool11"),
			},
			{
				Config: f.config(`name = "ADVNAMEPOOL11"`),
				Check:  checkWorkerPoolNames(workerPoolsDataSourceAddress, "AdvNamePool11"),
			},
			{
				// The server filters on name, so a page of matches is a page of
				// matches even when fewer than take pools carry the name.
				Config: f.config(`name  = "AdvNamePool11"`, "take = 5"),
				Check:  checkWorkerPoolNames(workerPoolsDataSourceAddress, "AdvNamePool11"),
			},
			{
				// The match is exact, not a prefix: Octopus answers nothing for it.
				Config: f.config(`name = "AdvNamePool0"`),
				Check:  resource.TestCheckResourceAttr(workerPoolsDataSourceAddress, "worker_pools.#", "0"),
			},
			{
				Config: f.config(`name = "Default Worker Pool"`),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(workerPoolsDataSourceAddress, "worker_pools.#", "1"),
					resource.TestCheckResourceAttr(workerPoolsDataSourceAddress, "worker_pools.0.is_default", "true"),
				),
			},
		},
	})
}

// Octopus matches an ID without regard to case and answers a repeated ID once.
// These steps lock that behaviour around the query rewrite.
func TestAccDataSourceWorkerPoolsIdsFilter(t *testing.T) {
	t.Parallel()
	f := newWorkerPoolsFixture(t)
	id := f.addPool(t, "AdvIdsPool")

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: f.config(fmt.Sprintf(`ids = [%q]`, id)),
				Check:  checkWorkerPoolNames(workerPoolsDataSourceAddress, "AdvIdsPool"),
			},
			{
				Config: f.config(fmt.Sprintf(`ids = [%q]`, strings.ToLower(id))),
				Check:  checkWorkerPoolNames(workerPoolsDataSourceAddress, "AdvIdsPool"),
			},
			{
				Config: f.config(fmt.Sprintf(`ids = [%q, %q]`, id, id)),
				Check:  checkWorkerPoolNames(workerPoolsDataSourceAddress, "AdvIdsPool"),
			},
			{
				Config: f.config(`ids = ["WorkerPools-999999"]`),
				Check:  resource.TestCheckResourceAttr(workerPoolsDataSourceAddress, "worker_pools.#", "0"),
			},
		},
	})
}

// The server refuses a negative skip or take, and one past Int32.MaxValue, but
// only once the query reaches it. The data source used to fail the plan with a
// server error instead of refusing it with a message naming the attribute.
func TestAccDataSourceWorkerPoolsRefusesInvalidPaging(t *testing.T) {
	t.Parallel()
	for testName, attribute := range map[string]string{
		"negative skip":                "skip = -1",
		"negative take":                "take = -1",
		"take past the server maximum": fmt.Sprintf("take = %d", workerPoolsInt32Max+1),
		"skip past the server maximum": fmt.Sprintf("skip = %d", workerPoolsInt32Max+1),
	} {
		t.Run(testName, func(t *testing.T) {
			resource.Test(t, resource.TestCase{
				PreCheck:                 func() { TestAccPreCheck(t) },
				ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
				Steps: []resource.TestStep{{
					Config: fmt.Sprintf(`
data "octopusdeploy_worker_pools" "test" {
  space_id = "Spaces-1"
  %s
}
`, attribute),
					PlanOnly:    true,
					ExpectError: regexp.MustCompile(`in\s+the\s+range`),
				}},
			})
		})
	}
}

// An empty or blank element of ids is dropped by the server, and a list of
// nothing but empty elements removes the filter altogether: the data source used
// to answer every worker pool in the space for a configuration that named none.
// A null element never reaches the provider: the SDK refuses it first, with
// "Null values are not allowed for this attribute value", measured on the old code.
func TestAccDataSourceWorkerPoolsRefusesBlankIdElements(t *testing.T) {
	t.Parallel()
	for testName, test := range map[string]struct{ attribute, expect string }{
		"empty id element": {`ids = [""]`, `must\s+not\s+be\s+blank`},
		"blank id element": {`ids = [" "]`, `must\s+not\s+be\s+blank`},
		"one blank of two": {`ids = ["WorkerPools-1", " "]`, `must\s+not\s+be\s+blank`},
	} {
		t.Run(testName, func(t *testing.T) {
			resource.Test(t, resource.TestCase{
				PreCheck:                 func() { TestAccPreCheck(t) },
				ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
				Steps: []resource.TestStep{{
					Config: fmt.Sprintf(`
data "octopusdeploy_worker_pools" "test" {
  space_id = "Spaces-1"
  %s
}
`, test.attribute),
					PlanOnly:    true,
					ExpectError: regexp.MustCompile(test.expect),
				}},
			})
		})
	}
}

// A space_id with a path, a query, a fragment or a dot segment is normalised by
// the server, which then answers the pools of another space while the plan names
// the one the configuration asked for. A space_id in lower case is a space ID
// like any other and keeps working.
func TestAccDataSourceWorkerPoolsRefusesSpaceIdsThatChangeThePath(t *testing.T) {
	t.Parallel()
	for testName, spaceID := range map[string]string{
		"path":        "Spaces-1/workerpools",
		"dot segment": "Spaces-1/../Spaces-1",
		"query":       "Spaces-1?take=1",
		"fragment":    "Spaces-1#x",
		"padded":      " Spaces-1",
		"not a space": "Default",
	} {
		t.Run(testName, func(t *testing.T) {
			resource.Test(t, resource.TestCase{
				PreCheck:                 func() { TestAccPreCheck(t) },
				ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
				Steps: []resource.TestStep{{
					Config: fmt.Sprintf(`
data "octopusdeploy_worker_pools" "test" {
  space_id = %q
}
`, spaceID),
					PlanOnly:    true,
					ExpectError: regexp.MustCompile(`not\s+a\s+space\s+ID`),
				}},
			})
		})
	}

	t.Run("lower case space ID still reads the space", func(t *testing.T) {
		f := newWorkerPoolsFixture(t)
		f.addPool(t, "AdvLowerSpacePool")

		resource.Test(t, resource.TestCase{
			PreCheck:                 func() { TestAccPreCheck(t) },
			ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
			Steps: []resource.TestStep{{
				Config: fmt.Sprintf(`
provider "octopusdeploy" {
  space_id = %q
}

data "octopusdeploy_worker_pools" "test" {
  space_id = %q
}
`, f.space.ID, strings.ToLower(f.space.ID)),
				Check: checkWorkerPoolNames(workerPoolsDataSourceAddress, "Default Worker Pool", "AdvLowerSpacePool"),
			}},
		})
	})
}

// A server that refuses to hand over more than a capped page at a time, and
// offers the rest behind a Page.Next link, must not lose the pools past the cap.
// The data source follows the link instead of trusting the first answer.
func TestAccDataSourceWorkerPoolsFollowsAPageCappingServer(t *testing.T) {
	t.Parallel()
	f := newWorkerPoolsFixture(t)
	const pageCap = 5
	added := f.addPools(t, 12, "AdvCappedPool")
	names := append([]string{"Default Worker Pool"}, added...)

	proxy := newWorkerPoolsPageCappingProxy(t, f.space.ID, pageCap)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{{
			Config: fmt.Sprintf(`
provider "octopusdeploy" {
  address  = %q
  space_id = %q
}

data "octopusdeploy_worker_pools" "test" {
  space_id = %q
}
`, proxy, f.space.ID, f.space.ID),
			Check: checkWorkerPoolNames(workerPoolsDataSourceAddress, names...),
		}},
	})
}

// newWorkerPoolsPageCappingProxy answers the whole-collection query as a server
// that hands over no more than cap items at once: the first answer is cut to cap
// items and points at the next page. Every other answer passes through untouched.
func newWorkerPoolsPageCappingProxy(t *testing.T, spaceID string, pageCap int) string {
	t.Helper()
	target, err := url.Parse(os.Getenv("OCTOPUS_URL"))
	require.NoError(t, err)

	forward := httputil.NewSingleHostReverseProxy(target)
	director := forward.Director
	forward.Director = func(r *http.Request) {
		director(r)
		// The proxy does not uncompress, so the upstream must not compress.
		r.Header.Del("Accept-Encoding")
	}
	forward.ModifyResponse = func(response *http.Response) error {
		if response.Request.Method != http.MethodGet || !strings.HasSuffix(response.Request.URL.Path, "/workerpools") {
			return nil
		}
		if response.Request.URL.Query().Get("take") != strconv.Itoa(workerPoolsInt32Max) {
			return nil
		}
		var answer map[string]any
		if err := json.NewDecoder(response.Body).Decode(&answer); err != nil {
			return err
		}
		items, _ := answer["Items"].([]any)
		if len(items) <= pageCap {
			return nil
		}
		answer["Items"] = items[:pageCap]
		answer["NumberOfPages"] = 3
		answer["LastPageNumber"] = 2
		links, _ := answer["Links"].(map[string]any)
		if links == nil {
			links = map[string]any{}
		}
		links["Page.Next"] = fmt.Sprintf("/api/%s/workerpools?skip=%d&take=%d", spaceID, pageCap, pageCap)
		answer["Links"] = links
		body, err := json.Marshal(answer)
		if err != nil {
			return err
		}
		response.Body = io.NopCloser(bytes.NewReader(body))
		response.ContentLength = int64(len(body))
		response.Header.Set("Content-Length", strconv.Itoa(len(body)))
		return nil
	}

	proxy := httptest.NewServer(forward)
	t.Cleanup(proxy.Close)
	return proxy.URL
}

// A data source that names no space_id reads the space the provider is pinned to,
// which is how the published example reads it. The first rewrite of this read
// regressed exactly there: a wrapper client without the provider's space could
// not resolve the empty space_id, and the read answered "SpaceID is not found".
func TestAccDataSourceWorkerPoolsWithoutSpaceIdReadsTheProviderSpace(t *testing.T) {
	t.Parallel()
	f := newWorkerPoolsFixture(t)
	f.addPool(t, "AdvNoSpacePool")

	config := fmt.Sprintf(`
provider "octopusdeploy" {
  space_id = %q
}

data "octopusdeploy_worker_pools" "test" {
}
`, f.space.ID)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{{
			Config: config,
			Check:  checkWorkerPoolNames(workerPoolsDataSourceAddress, "Default Worker Pool", "AdvNoSpacePool"),
		}},
	})
}

// The attributes of a pool reach the state as the server answers them, for a pool
// the configuration created and for the default pool of the space.
func TestAccDataSourceWorkerPoolsAnswersPoolAttributes(t *testing.T) {
	t.Parallel()
	f := newWorkerPoolsFixture(t)
	poolID := f.addPoolWithDescription(t, "AdvAttrPool", "A pool created by the adversarial test")

	config := fmt.Sprintf(`
provider "octopusdeploy" {
  space_id = %q
}

data "octopusdeploy_worker_pools" "test" {
  space_id = %q
  name     = "AdvAttrPool"
}

data "octopusdeploy_worker_pools" "default" {
  space_id = %q
  name     = "Default Worker Pool"
}
`, f.space.ID, f.space.ID, f.space.ID)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{{
			Config: config,
			Check: resource.ComposeTestCheckFunc(
				resource.TestCheckResourceAttr("data.octopusdeploy_worker_pools.test", "worker_pools.#", "1"),
				resource.TestCheckResourceAttr("data.octopusdeploy_worker_pools.test", "worker_pools.0.id", poolID),
				resource.TestCheckResourceAttr("data.octopusdeploy_worker_pools.test", "worker_pools.0.name", "AdvAttrPool"),
				resource.TestCheckResourceAttr("data.octopusdeploy_worker_pools.test", "worker_pools.0.description", "A pool created by the adversarial test"),
				resource.TestCheckResourceAttr("data.octopusdeploy_worker_pools.test", "worker_pools.0.can_add_workers", "true"),
				resource.TestCheckResourceAttr("data.octopusdeploy_worker_pools.test", "worker_pools.0.is_default", "false"),
				resource.TestCheckResourceAttr("data.octopusdeploy_worker_pools.test", "worker_pools.0.worker_pool_type", "StaticWorkerPool"),
				resource.TestCheckResourceAttr("data.octopusdeploy_worker_pools.test", "worker_pools.0.space_id", f.space.ID),
				resource.TestCheckResourceAttrSet("data.octopusdeploy_worker_pools.test", "worker_pools.0.sort_order"),
				resource.TestCheckResourceAttr("data.octopusdeploy_worker_pools.default", "worker_pools.#", "1"),
				resource.TestCheckResourceAttr("data.octopusdeploy_worker_pools.default", "worker_pools.0.is_default", "true"),
			),
		}},
	})
}
