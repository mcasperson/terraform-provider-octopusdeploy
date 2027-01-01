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
	"strconv"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/stretchr/testify/require"
)

// newAnswerEditingProxy forwards to Octopus, and lets the test change what a collection route answers.
func newAnswerEditingProxy(t *testing.T, route, collection string, edit func(item map[string]any)) string {
	t.Helper()
	target, err := url.Parse(os.Getenv("OCTOPUS_URL"))
	require.NoError(t, err)

	forward := httputil.NewSingleHostReverseProxy(target)
	director := forward.Director
	forward.Director = func(r *http.Request) {
		director(r)
		r.Header.Del("Accept-Encoding")
	}
	forward.ModifyResponse = func(response *http.Response) error {
		if response.Request.Method != http.MethodGet || !strings.HasSuffix(response.Request.URL.Path, route) {
			return nil
		}
		var answer map[string]any
		if err := json.NewDecoder(response.Body).Decode(&answer); err != nil {
			return err
		}
		items, _ := answer[collection].([]any)
		for _, item := range items {
			edit(item.(map[string]any))
		}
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

// Issue #245: a value that is missing from an answer crashed the provider in the middle of a plan.
func TestAccDataSourcesReadAnswersWithMissingValues(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(16, acctest.CharSetAlpha)

	worker := fmt.Sprintf(`
data "octopusdeploy_machine_policies" "default" {
  partial_name = "Default Machine Policy"
  take         = 1
}

resource "octopusdeploy_static_worker_pool" "test" {
  name = %[1]q
}

resource "octopusdeploy_listening_tentacle_worker" "test" {
  name              = %[1]q
  machine_policy_id = data.octopusdeploy_machine_policies.default.machine_policies[0].id
  worker_pool_ids   = [octopusdeploy_static_worker_pool.test.id]
  uri               = "https://localhost:10933/"
  thumbprint        = "96203ED84246201C26A2F4360D7CBC36AC1D232D"
}

data "octopusdeploy_workers" "test" {
  partial_name = octopusdeploy_listening_tentacle_worker.test.name
  depends_on   = [octopusdeploy_listening_tentacle_worker.test]
}`, name)
	freeze := func(paging string) string {
		return fmt.Sprintf(`
resource "octopusdeploy_deployment_freeze" "test" {
  name  = %[1]q
  start = "2035-06-25T00:00:00+10:00"
  end   = "2035-06-27T00:00:00+10:00"
}

data "octopusdeploy_deployment_freezes" "test" {
  partial_name = octopusdeploy_deployment_freeze.test.name
  depends_on   = [octopusdeploy_deployment_freeze.test]
  %[2]s
}`, name, paging)
	}
	const workers = "data.octopusdeploy_workers.test"
	const freezes = "data.octopusdeploy_deployment_freezes.test"

	for testName, test := range map[string]struct {
		config, route, collection string
		edit                      func(item map[string]any)
		checks                    []resource.TestCheckFunc
	}{
		"worker of an unknown kind": {
			worker, "/workers", "Items",
			func(item map[string]any) { item["Endpoint"].(map[string]any)["CommunicationStyle"] = "Unheard" },
			[]resource.TestCheckFunc{
				resource.TestCheckResourceAttr(workers, "workers.0.name", name),
				resource.TestCheckNoResourceAttr(workers, "workers.0.communication_style"),
			},
		},
		"unchanged worker": {
			worker, "/workers", "Items",
			func(map[string]any) {},
			[]resource.TestCheckFunc{
				resource.TestCheckResourceAttr(workers, "workers.0.uri", "https://localhost:10933/"),
				resource.TestCheckResourceAttr(workers, "workers.0.communication_style", "TentaclePassive"),
			},
		},
		"deployment freeze without a period": {
			freeze("take = 10"), "/deploymentfreezes", "DeploymentFreezes",
			func(item map[string]any) { item["Start"], item["End"] = nil, nil },
			[]resource.TestCheckFunc{
				resource.TestCheckResourceAttr(freezes, "deployment_freezes.0.name", name),
				resource.TestCheckNoResourceAttr(freezes, "deployment_freezes.0.start"),
				resource.TestCheckNoResourceAttr(freezes, "deployment_freezes.0.end"),
			},
		},
		"unchanged deployment freeze, without paging": {
			freeze(""), "/deploymentfreezes", "DeploymentFreezes",
			func(map[string]any) {},
			[]resource.TestCheckFunc{
				resource.TestCheckResourceAttrSet(freezes, "deployment_freezes.0.start"),
				resource.TestCheckResourceAttrSet(freezes, "deployment_freezes.0.end"),
			},
		},
	} {
		t.Run(testName, func(t *testing.T) {
			address := newAnswerEditingProxy(t, test.route, test.collection, test.edit)
			resource.Test(t, resource.TestCase{
				PreCheck:                 func() { TestAccPreCheck(t) },
				ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
				Steps: []resource.TestStep{{
					Config: fmt.Sprintf("provider \"octopusdeploy\" {\n  address = %q\n}\n", address) + test.config,
					Check:  resource.ComposeTestCheckFunc(test.checks...),
				}},
			})
		})
	}
}

// Issue #166, which led to #245: the select options are the attribute that was missing.
func TestAccVariablePromptWithoutSelectOptions(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(16, acctest.CharSetAlpha)
	config := func(displaySettings string) string {
		return fmt.Sprintf(`
resource "octopusdeploy_library_variable_set" "test" {
  name = %[1]q
}

resource "octopusdeploy_variable" "test" {
  owner_id = octopusdeploy_library_variable_set.test.id
  name     = %[1]q
  type     = "String"
  value    = "x"
  prompt {
    label = "Choose"
    %[2]s
  }
}

data "octopusdeploy_variables" "test" {
  owner_id   = octopusdeploy_library_variable_set.test.id
  name       = %[1]q
  depends_on = [octopusdeploy_variable.test]
  scope      = [{}]
}`, name, displaySettings)
	}
	const variable = "octopusdeploy_variable.test"
	const options = "prompt.0.display_settings.0.select_option.#"
	noChange := resource.ConfigPlanChecks{PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()}}
	step := func(displaySettings string, checks ...resource.TestCheckFunc) resource.TestStep {
		return resource.TestStep{Config: config(displaySettings), ConfigPlanChecks: noChange, Check: resource.ComposeTestCheckFunc(checks...)}
	}
	const withOption = `display_settings {
      control_type = "Select"
      select_option {
        value        = "a"
        display_name = "A"
      }
    }`

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			step(`display_settings { control_type = "Select" }`, resource.TestCheckResourceAttr(variable, options, "0"),
				resource.TestCheckResourceAttr("data.octopusdeploy_variables.test", "prompt.0.display_settings.0.control_type", "Select")),
			step(withOption, resource.TestCheckResourceAttr(variable, options, "1")),
			step(`display_settings { control_type = "Select" }`, resource.TestCheckResourceAttr(variable, options, "0")),
			step(`display_settings { control_type = "Checkbox" }`, resource.TestCheckResourceAttr(variable, options, "0")),
			step(``, resource.TestCheckResourceAttr(variable, "prompt.0.display_settings.#", "0")),
		},
	})
}
