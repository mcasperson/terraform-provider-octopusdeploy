package octopusdeploy_framework

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/client"
	"github.com/hashicorp/terraform-plugin-framework/path"
	frameworkResource "github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/stretchr/testify/require"
)

func authorizationServerConfig(name string, body string) string {
	return fmt.Sprintf("resource \"octopusdeploy_authorization_server_configuration\" %q {\n%s\n}\n", name, body)
}

// The accepted and refused hosts are what Octopus answered for each of them.
func TestAuthorizationServerRedirectHosts(t *testing.T) {
	validators := configurationSectionByName(t, "authorization_server_configuration").Field("allowed_redirect_uri_idn_hosts").Validators
	require.NotEmpty(t, validators)
	check := func(value types.String) validator.StringResponse {
		var response validator.StringResponse
		for _, v := range validators {
			v.ValidateString(context.Background(), validator.StringRequest{Path: path.Root("test"), ConfigValue: value}, &response)
		}
		return response
	}

	label := strings.Repeat("a", 63)
	for _, host := range []string{"claude.ai", "intranet", "a_b.example.com", "a_.com", "a.b_", "a--b.com", "xn--bcher-kva.example", "localhost.example.com", "2024-01-01", "1a", "0x",
		"08.1", "256.1.1.1", "1.2.3.4.5", "1.2.65536", "4294967296", label + ".com", strings.Join([]string{label, label, label, label[:61]}, ".")} {
		require.Empty(t, check(types.StringValue(host)).Diagnostics, "%q", host)
	}
	for _, host := range []string{"", " ", "claude.ai\n", " claude.ai", "claude.ai.", "a..b", ".", "-a.com", "a-.com", "_a.com", "a._b.com", "ab--c.com", "https://claude.ai", "claude.ai:443", "claude.ai/", "u@claude.ai",
		"*.claude.ai", "a.com,b.com", "Claude.ai", "localhost", "LOCALHOST", "10.0.0.1", "127.1", "2130706433", "0x7f.1", "01", "1.2.65535", "::1", "[::1]", "b\u00fccher.example", "claude\u200b.ai", "\u212aelvin.example",
		label + "a.com", strings.Join([]string{label, label, label, label[:62]}, ".")} {
		require.True(t, check(types.StringValue(host)).Diagnostics.HasError(), "%q", host)
	}

	// Octopus stores it, and then refuses every redirect to it.
	require.Equal(t, 1, check(types.StringValue("app.localhost")).Diagnostics.WarningsCount())
	require.False(t, check(types.StringValue("app.localhost")).Diagnostics.HasError())
	require.Empty(t, check(types.StringUnknown()).Diagnostics)
}

// The list does nothing while the allowlist is off, and a plan that only names the list had no changes.
func TestAuthorizationServerConfigurationWarnsWhenTheListIsNotEnforced(t *testing.T) {
	const omitted, unknown = "omitted", "unknown"
	for name, test := range map[string]struct {
		hosts      any
		configured any
		state      any
		octopus    bool
		claimed    bool
		reads      int32
		warnings   int
	}{
		"both named, off":                 {hosts: []tftypes.Value{}, configured: false, state: omitted, warnings: 1},
		"both named, on":                  {hosts: []tftypes.Value{}, configured: true, state: false},
		"not known yet":                   {hosts: []tftypes.Value{}, configured: unknown, state: omitted},
		"hosts not known yet":             {hosts: tftypes.UnknownValue, configured: false, state: omitted, warnings: 1},
		"new, off in Octopus":             {hosts: []tftypes.Value{}, configured: omitted, state: omitted, reads: 1, warnings: 1},
		"new, on in Octopus":              {hosts: []tftypes.Value{}, configured: omitted, state: omitted, octopus: true, reads: 1},
		"switched off in Octopus":         {hosts: []tftypes.Value{}, configured: omitted, state: false, warnings: 1},
		"another resource switches it on": {hosts: []tftypes.Value{}, configured: omitted, state: false, claimed: true},
		"hosts not named":                 {hosts: nil, configured: false, state: omitted},
	} {
		t.Run(name, func(t *testing.T) {
			var reads atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if strings.HasSuffix(r.URL.Path, "/configuration/authorization-server/values") {
					reads.Add(1)
					_ = json.NewEncoder(w).Encode(map[string]any{"IsRedirectUriAllowlistEnabled": test.octopus, "AllowLoopbackRedirectUris": true, "AllowedRedirectUriIdnHosts": []string{}})
					return
				}
				_, _ = w.Write([]byte(`{"Application":"Octopus Deploy","Version":"2027.1.1","Id":"Spaces-1","Items":[],"Links":{}}`))
			}))
			t.Cleanup(server.Close)
			address, err := url.Parse(server.URL)
			require.NoError(t, err)
			octopus, err := client.NewClient(nil, address, "API-FAKE", "Spaces-1")
			require.NoError(t, err)

			section := configurationSectionByName(t, "authorization_server_configuration")
			configured := &configurationSectionResource{Config: &Config{Client: octopus}, section: section}
			if test.claimed {
				require.NoError(t, configured.claimConfigurationSettings(map[string]tftypes.Value{"is_redirect_uri_allowlist_enabled": tftypes.NewValue(tftypes.Bool, true)}))
			}

			schema := section.GetResourceSchema()
			objectType := schema.Type().TerraformType(context.Background()).(tftypes.Object)
			object := func(enabled any) tftypes.Value {
				if enabled == omitted {
					enabled = nil
				} else if enabled == unknown {
					enabled = tftypes.UnknownValue
				}
				return tftypes.NewValue(objectType, map[string]tftypes.Value{
					"id":                                tftypes.NewValue(tftypes.String, "authorization-server"),
					"is_redirect_uri_allowlist_enabled": tftypes.NewValue(tftypes.Bool, enabled),
					"allow_loopback_redirect_uris":      tftypes.NewValue(tftypes.Bool, nil),
					"allowed_redirect_uri_idn_hosts":    tftypes.NewValue(tftypes.List{ElementType: tftypes.String}, test.hosts),
				})
			}
			state := tftypes.NewValue(objectType, nil)
			planned := test.configured
			if test.state != omitted {
				state = object(test.state)
			}
			if test.configured == omitted {
				planned = test.state
				if test.state == omitted {
					planned = unknown
				}
			}

			request := frameworkResource.ModifyPlanRequest{
				Config: tfsdk.Config{Schema: schema, Raw: object(test.configured)},
				Plan:   tfsdk.Plan{Schema: schema, Raw: object(planned)},
				State:  tfsdk.State{Schema: schema, Raw: state},
			}
			response := frameworkResource.ModifyPlanResponse{Plan: request.Plan}
			configured.ModifyPlan(context.Background(), request, &response)

			require.False(t, response.Diagnostics.HasError(), "%v", response.Diagnostics)
			require.Equal(t, test.warnings, response.Diagnostics.WarningsCount(), "%v", response.Diagnostics)
			require.Equal(t, test.reads, reads.Load())
		})
	}
}

func TestAccAuthorizationServerConfigurationAdversarial(t *testing.T) {
	parallelExclusive(t, "authorization_server_configuration")
	TestAccPreCheck(t)
	section := configurationSectionByName(t, "authorization_server_configuration")
	before, err := readConfigurationSection(octoClient, section)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, writeConfigurationSection(octoClient, section, before)) })
	set := func(enabled bool, hosts ...string) func() {
		return func() {
			require.NoError(t, writeConfigurationSection(octoClient, section, map[string]any{
				"IsRedirectUriAllowlistEnabled": enabled, "AllowLoopbackRedirectUris": true, "AllowedRedirectUriIdnHosts": hosts,
			}))
		}
	}
	refused := func(hosts string, message string) resource.TestStep {
		return resource.TestStep{
			Config: authorizationServerConfig("test", "allowed_redirect_uri_idn_hosts = "+hosts), PlanOnly: true,
			ExpectError: regexp.MustCompile(strings.ReplaceAll(regexp.QuoteMeta(message), " ", `\s+`)),
		}
	}

	resource.Test(t, resource.TestCase{ProtoV6ProviderFactories: ProtoV6ProviderFactories(), Steps: []resource.TestStep{
		refused(`["https://tools.example.com"]`, "must be a host name in lower case"),
		refused(`["*.example.com"]`, "must be a host name in lower case"),
		refused(`["10.0.0.1"]`, "does not support IP addresses"),
		refused(`["localhost"]`, "allow_loopback_redirect_uris controls"),
		refused(`["a.example.com", "a.example.com"]`, "duplicate values"),
		{
			// One resource switches the list on while another one writes it.
			PreConfig: set(false, "old.example.com"),
			Config: authorizationServerConfig("switch", "is_redirect_uri_allowlist_enabled = true") +
				authorizationServerConfig("test", `allowed_redirect_uri_idn_hosts = ["b.example.com", "a.example.com"]`),
			Check: testConfigurationSectionAPI(section, map[string]string{"IsRedirectUriAllowlistEnabled": "true", "AllowedRedirectUriIdnHosts": "[b.example.com,a.example.com]"}),
		},
		{
			// A host that somebody adds, and a list that somebody switches off, are put back.
			PreConfig: set(false, "b.example.com", "a.example.com", "evil.example.com"),
			Config: authorizationServerConfig("switch", "is_redirect_uri_allowlist_enabled = true") +
				authorizationServerConfig("test", `allowed_redirect_uri_idn_hosts = ["b.example.com", "a.example.com"]`),
			ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
				plancheck.ExpectResourceAction("octopusdeploy_authorization_server_configuration.switch", plancheck.ResourceActionUpdate),
				plancheck.ExpectResourceAction("octopusdeploy_authorization_server_configuration.test", plancheck.ResourceActionUpdate),
			}},
			Check: testConfigurationSectionAPI(section, map[string]string{"IsRedirectUriAllowlistEnabled": "true", "AllowedRedirectUriIdnHosts": "[b.example.com,a.example.com]"}),
		},
	}})
}
