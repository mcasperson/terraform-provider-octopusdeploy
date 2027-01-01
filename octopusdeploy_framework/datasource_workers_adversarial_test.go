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

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/machines"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/newclient"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/workers"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/require"
)

// workersInt32Max is the largest take and skip the Octopus server accepts; anything
// past it is refused with "is not a valid value for Int32".
const workersInt32Max = 2147483647

const workersDataSourceAddress = "data.octopusdeploy_workers.test"

// workersFixture is an isolated space whose workers are created straight through
// the API. Creating them as Terraform resources would take minutes for a few
// dozen workers, and the data source under test reads whatever the API answers,
// not what created it. The space's cleanup deletes every worker and the pool.
type workersFixture struct {
	space  *TestSpace
	client newclient.Client
	poolID string
}

func newWorkersFixture(t *testing.T) *workersFixture {
	t.Helper()
	space := NewTestSpace(t)
	f := &workersFixture{space: space, client: newclient.NewClient(space.Client.HttpSession())}
	f.poolID = f.createPool(t)
	return f
}

func (f *workersFixture) createPool(t *testing.T) string {
	t.Helper()
	created, err := newclient.Post[workersPoolDocument](f.space.Client.HttpSession(),
		"/api/"+f.space.ID+"/workerpools",
		map[string]any{
			"Name":           "AdvPool" + acctest.RandStringFromCharSet(8, acctest.CharSetAlpha),
			"WorkerPoolType": "StaticWorkerPool",
		})
	require.NoError(t, err)
	return created.Id
}

type workersPoolDocument struct {
	Id string `json:"Id"`
}

func (f *workersFixture) addListeningWorker(t *testing.T, name string, isDisabled bool) *machines.Worker {
	t.Helper()
	return f.addWorker(t, name, isDisabled, machines.NewListeningTentacleEndpoint(workersTestURL(t, name), workersTestThumbprint()))
}

func (f *workersFixture) addPollingWorker(t *testing.T, name string) *machines.Worker {
	t.Helper()
	// A polling Tentacle listens on a poll:// URI of its own making, not on https.
	uri, err := url.Parse("poll://" + strings.ToLower(acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)) + "/")
	require.NoError(t, err)
	return f.addWorker(t, name, false, machines.NewPollingTentacleEndpoint(uri, workersTestThumbprint()))
}

func (f *workersFixture) addWorker(t *testing.T, name string, isDisabled bool, endpoint machines.IEndpoint) *machines.Worker {
	t.Helper()
	worker := machines.NewWorker(name, endpoint)
	worker.SpaceID = f.space.ID
	worker.WorkerPoolIDs = []string{f.poolID}
	worker.IsDisabled = isDisabled
	created, err := workers.Add(f.client, worker)
	require.NoError(t, err)
	return created
}

func workersTestURL(t *testing.T, name string) *url.URL {
	t.Helper()
	parsed, err := url.Parse("https://" + strings.ToLower(name) + ".test/")
	require.NoError(t, err)
	return parsed
}

// workersTestThumbprint is a thumbprint the server accepts: letters A to F and numbers only.
func workersTestThumbprint() string {
	return acctest.RandStringFromCharSet(16, "0123456789ABCDEF")
}

// workersConfig is the HCL of the data source under test. The provider is pinned
// to the fixture's space as well, so a data source without a space_id reads the
// same space.
func (f *workersFixture) workersConfig(attributes ...string) string {
	return fmt.Sprintf(`
provider "octopusdeploy" {
  space_id = %q
}

data "octopusdeploy_workers" "test" {
  space_id = %q
  %s
}
`, f.space.ID, f.space.ID, strings.Join(attributes, "\n  "))
}

// workersConfigWithoutSpace leaves the space_id of the data source unset, so the
// read falls back to the space the provider is pinned to.
func (f *workersFixture) workersConfigWithoutSpace(attributes ...string) string {
	return fmt.Sprintf(`
provider "octopusdeploy" {
  space_id = %q
}

data "octopusdeploy_workers" "test" {
  %s
}
`, f.space.ID, strings.Join(attributes, "\n  "))
}

// checkWorkerNames asserts that the data source answered exactly the given
// workers. The server's order is not part of its contract, so the check compares
// the set of names.
func checkWorkerNames(address string, names ...string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		dataSource, ok := s.RootModule().Resources[address]
		if !ok {
			return fmt.Errorf("data source %s is not in the state", address)
		}
		answered := answeredWorkerNames(dataSource)
		expected := append([]string{}, names...)
		sort.Strings(answered)
		sort.Strings(expected)
		if strings.Join(answered, ",") != strings.Join(expected, ",") {
			return fmt.Errorf("the data source answered %v, want %v", answered, expected)
		}
		return nil
	}
}

func answeredWorkerNames(dataSource *terraform.ResourceState) []string {
	names := []string{}
	for key, value := range dataSource.Primary.Attributes {
		if strings.HasPrefix(key, "workers.") && strings.HasSuffix(key, ".name") {
			names = append(names, value)
		}
	}
	return names
}

// The server answers the workers collection with 30 items when the query does not
// ask for more, so a data source that passes an empty query through drops every
// worker past the first page without a word.
func TestAccDataSourceWorkersReturnsEveryWorkerPastTheDefaultPage(t *testing.T) {
	t.Parallel()
	f := newWorkersFixture(t)
	const count = 35
	names := make([]string, 0, count)
	for i := 0; i < count; i++ {
		name := fmt.Sprintf("AdvWorker%02d", i)
		f.addListeningWorker(t, name, false)
		names = append(names, name)
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: f.workersConfig(),
				Check:  checkWorkerNames(workersDataSourceAddress, names...),
			},
			{
				// An author who pages gets the page they asked for.
				Config: f.workersConfig("take = 5"),
				Check:  resource.TestCheckResourceAttr(workersDataSourceAddress, "workers.#", "5"),
			},
			{
				Config: f.workersConfig("skip = 33"),
				Check:  resource.TestCheckResourceAttr(workersDataSourceAddress, "workers.#", "2"),
			},
		},
	})
}

// is_disabled = false reached the server as no filter at all: the client library's
// WorkersQuery holds IsDisabled as a bool that its query expansion omits when it
// is false, and Octopus reads a missing isDisabled as "workers in either state".
func TestAccDataSourceWorkersAppliesTheIsDisabledFilter(t *testing.T) {
	t.Parallel()
	f := newWorkersFixture(t)
	f.addListeningWorker(t, "AdvEnabledA", false)
	f.addListeningWorker(t, "AdvEnabledB", false)
	f.addListeningWorker(t, "AdvDisabledC", true)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: f.workersConfig("is_disabled = false"),
				Check:  checkWorkerNames(workersDataSourceAddress, "AdvEnabledA", "AdvEnabledB"),
			},
			{
				Config: f.workersConfig("is_disabled = true"),
				Check:  checkWorkerNames(workersDataSourceAddress, "AdvDisabledC"),
			},
			{
				Config: f.workersConfig(),
				Check:  checkWorkerNames(workersDataSourceAddress, "AdvEnabledA", "AdvEnabledB", "AdvDisabledC"),
			},
		},
	})
}

// The server refuses a negative skip or take, and one past Int32.MaxValue, but
// only once the query reaches it. The data source used to fail the apply with a
// server error instead of refusing the plan with a message naming the attribute.
func TestAccDataSourceWorkersRefusesInvalidPaging(t *testing.T) {
	t.Parallel()
	for testName, attribute := range map[string]string{
		"negative skip":                "skip = -1",
		"negative take":                "take = -1",
		"take past the server maximum": fmt.Sprintf("take = %d", workersInt32Max+1),
		"skip past the server maximum": fmt.Sprintf("skip = %d", workersInt32Max+1),
	} {
		t.Run(testName, func(t *testing.T) {
			resource.Test(t, resource.TestCase{
				PreCheck:                 func() { TestAccPreCheck(t) },
				ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
				Steps: []resource.TestStep{{
					Config: fmt.Sprintf(`
data "octopusdeploy_workers" "test" {
  space_id = "Spaces-1"
  %s
}
`, attribute),
					PlanOnly:    true,
					ExpectError: regexp.MustCompile(`must\s+be\s+between`),
				}},
			})
		})
	}
}

// An empty or null element in ids, communication_styles or health_statuses is
// dropped by the server, and a list of nothing but empty elements removes the
// filter altogether: the data source used to answer every worker in the space
// for a configuration that named no worker at all.
func TestAccDataSourceWorkersRefusesEmptyFilterElements(t *testing.T) {
	t.Parallel()
	for testName, test := range map[string]struct{ attribute, expect string }{
		"empty id element":          {`ids = [""]`, `at\s+least\s+1`},
		"null id element":           {"ids = [null]", `must\s+not\s+contain\s+null`},
		"empty communication style": {`communication_styles = [""]`, `at\s+least\s+1`},
		"null communication style":  {"communication_styles = [null]", `must\s+not\s+contain\s+null`},
		"empty health status":       {`health_statuses = [""]`, `at\s+least\s+1`},
		"null health status":        {"health_statuses = [null]", `must\s+not\s+contain\s+null`},
	} {
		t.Run(testName, func(t *testing.T) {
			resource.Test(t, resource.TestCase{
				PreCheck:                 func() { TestAccPreCheck(t) },
				ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
				Steps: []resource.TestStep{{
					Config: fmt.Sprintf(`
data "octopusdeploy_workers" "test" {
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

// name is an exact, case-insensitive match and partial_name a case-insensitive
// substring, and the server treats an asterisk as an ordinary character rather
// than a wildcard. The provider passes both through untouched; this locks that
// behaviour in around the query rewrite.
func TestAccDataSourceWorkersNameAndPartialNameFilters(t *testing.T) {
	t.Parallel()
	f := newWorkersFixture(t)
	f.addListeningWorker(t, "ProbeAlpha", false)
	f.addListeningWorker(t, "probe-beta", true)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: f.workersConfig(`name = "PROBEALPHA"`),
				Check:  checkWorkerNames(workersDataSourceAddress, "ProbeAlpha"),
			},
			{
				Config: f.workersConfig(`partial_name = "ETA"`),
				Check:  checkWorkerNames(workersDataSourceAddress, "probe-beta"),
			},
			{
				Config: f.workersConfig(`partial_name = "obe"`),
				Check:  checkWorkerNames(workersDataSourceAddress, "ProbeAlpha", "probe-beta"),
			},
			{
				Config: f.workersConfig(`name = "*"`),
				Check:  resource.TestCheckResourceAttr(workersDataSourceAddress, "workers.#", "0"),
			},
			{
				Config: f.workersConfig(`partial_name = "*"`),
				Check:  resource.TestCheckResourceAttr(workersDataSourceAddress, "workers.#", "0"),
			},
		},
	})
}

// A disabled worker keeps its endpoint details, and a polling Tentacle is answered
// with its own endpoint shape. The happy-path test covers neither.
func TestAccDataSourceWorkersEndpointDetails(t *testing.T) {
	t.Parallel()
	f := newWorkersFixture(t)
	listening := f.addListeningWorker(t, "AdvDisabledListener", true)
	polling := f.addPollingWorker(t, "AdvPoller")

	listeningEndpoint := listening.Endpoint.(*machines.ListeningTentacleEndpoint)
	pollingEndpoint := polling.Endpoint.(*machines.PollingTentacleEndpoint)

	config := fmt.Sprintf(`
provider "octopusdeploy" {
  space_id = %q
}

data "octopusdeploy_workers" "test" {
  space_id = %q
  name     = "AdvDisabledListener"
}

data "octopusdeploy_workers" "polling" {
  space_id = %q
  name     = "AdvPoller"
}
`, f.space.ID, f.space.ID, f.space.ID)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{{
			Config: config,
			Check: resource.ComposeTestCheckFunc(
				resource.TestCheckResourceAttr("data.octopusdeploy_workers.test", "workers.#", "1"),
				resource.TestCheckResourceAttr("data.octopusdeploy_workers.test", "workers.0.is_disabled", "true"),
				resource.TestCheckResourceAttr("data.octopusdeploy_workers.test", "workers.0.communication_style", "TentaclePassive"),
				resource.TestCheckResourceAttr("data.octopusdeploy_workers.test", "workers.0.uri", listeningEndpoint.URI.String()),
				resource.TestCheckResourceAttr("data.octopusdeploy_workers.test", "workers.0.thumbprint", listeningEndpoint.Thumbprint),
				resource.TestCheckResourceAttr("data.octopusdeploy_workers.polling", "workers.#", "1"),
				resource.TestCheckResourceAttr("data.octopusdeploy_workers.polling", "workers.0.communication_style", schemas.PollingTentacleCommunicationStyle),
				resource.TestCheckResourceAttr("data.octopusdeploy_workers.polling", "workers.0.uri", pollingEndpoint.URI.String()),
				resource.TestCheckResourceAttr("data.octopusdeploy_workers.polling", "workers.0.thumbprint", pollingEndpoint.Thumbprint),
			),
		}},
	})
}

// A space_id that names no space fails the read with the provider's error rather
// than answering nothing, and a data source without a space_id reads the space
// the provider is pinned to.
func TestAccDataSourceWorkersSpaceHandling(t *testing.T) {
	t.Parallel()
	f := newWorkersFixture(t)
	f.addListeningWorker(t, "AdvSpaceWorker", false)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: f.workersConfigWithoutSpace(),
				Check:  checkWorkerNames(workersDataSourceAddress, "AdvSpaceWorker"),
			},
			{
				Config: `
data "octopusdeploy_workers" "test" {
  space_id = "Spaces-999999"
}
`,
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`unable\s+to\s+load\s+workers`),
			},
		},
	})
}

// A server that refuses to hand over more than a capped page at a time, and
// offers the rest behind a Page.Next link, must not lose the workers past the
// cap. The data source follows the link instead of trusting the first answer.
func TestAccDataSourceWorkersFollowsAPageCappingServer(t *testing.T) {
	t.Parallel()
	f := newWorkersFixture(t)
	const count = 35
	const pageCap = 30
	names := make([]string, 0, count)
	for i := 0; i < count; i++ {
		name := fmt.Sprintf("AdvCapped%02d", i)
		f.addListeningWorker(t, name, false)
		names = append(names, name)
	}

	proxy := newPageCappingProxy(t, f.space.ID, pageCap)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{{
			Config: fmt.Sprintf(`
provider "octopusdeploy" {
  address  = %q
  space_id = %q
}

data "octopusdeploy_workers" "test" {
  space_id = %q
}
`, proxy, f.space.ID, f.space.ID),
			Check: checkWorkerNames(workersDataSourceAddress, names...),
		}},
	})
}

// newPageCappingProxy answers the whole-collection query as a server that hands
// over no more than cap items at once: the first answer is cut to cap items and
// points at the next page. Every other answer passes through untouched.
func newPageCappingProxy(t *testing.T, spaceID string, pageCap int) string {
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
		if response.Request.Method != http.MethodGet || !strings.HasSuffix(response.Request.URL.Path, "/workers") {
			return nil
		}
		if response.Request.URL.Query().Get("take") != strconv.Itoa(workersInt32Max) {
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
		answer["NumberOfPages"] = 2
		answer["LastPageNumber"] = 1
		links, _ := answer["Links"].(map[string]any)
		if links == nil {
			links = map[string]any{}
		}
		links["Page.Next"] = fmt.Sprintf("/api/%s/workers?skip=%d&take=%d", spaceID, pageCap, pageCap)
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
