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
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-framework/path"
	frameworkresource "github.com/hashicorp/terraform-plugin-framework/resource"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/require"
)

func argoCDGatewayAddress(name string) string { return "octopusdeploy_argocd_gateway." + name }

// argoCDGatewayHCL describes one gateway. The attributes are HCL.
func argoCDGatewayHCL(name, clientID string, attributes ...string) string {
	return fmt.Sprintf(`
resource "octopusdeploy_argocd_gateway" "%[1]s" {
  name      = "%[1]s"
  client_id = "%[2]s"
  %[3]s
}
`, name, clientID, strings.Join(attributes, "\n  "))
}

func argoCDGatewayTest(t *testing.T, steps ...resource.TestStep) {
	t.Helper()
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps:                    steps,
	})
}

func argoCDGatewayAction(name string, action plancheck.ResourceActionType) resource.ConfigPlanChecks {
	return resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(argoCDGatewayAddress(name), action)}}
}

// argoCDGatewayInOctopus reads the gateway of a resource and compares its scope with the state.
func argoCDGatewayInOctopus(name string, environments, tenants int) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		attributes := s.RootModule().Resources[argoCDGatewayAddress(name)].Primary.Attributes
		gateway, err := getArgoCDGateway(octoClient, attributes["space_id"], attributes["id"])
		if err != nil {
			return err
		}
		if len(gateway.EnvironmentIDs) != environments || len(gateway.TenantIDs) != tenants {
			return fmt.Errorf("the gateway is limited to %v and %v", gateway.EnvironmentIDs, gateway.TenantIDs)
		}
		return nil
	}
}

func argoCDGatewayTwoSpaces(name string) string {
	return testAccArgoCDGatewayFixtures(name) + fmt.Sprintf(`
resource "octopusdeploy_space" "%[1]s" {
  name                  = "%[1]s"
  space_managers_teams  = ["teams-everyone"]
  is_task_queue_stopped = true
}
`, name)
}

func argoCDGatewayEnvironment(name string) string {
	return fmt.Sprintf("environment_ids = [octopusdeploy_environment.%s_first.id]", name)
}

func argoCDGatewayTenant(name string) string {
	return fmt.Sprintf("tenant_ids = [octopusdeploy_tenant.%s.id]", name)
}

const argoCDGatewayPreserve = "preserve_authentication_token = true"

// Octopus answers its own spelling of an ID. Each of these ended in an inconsistent result, with the gateway left behind.
func TestAccArgoCDGatewayKeepsTheConfiguredSpelling(t *testing.T) {
	t.Parallel()
	name, clientID := testAccArgoCDGatewayResourceID(), uuid.NewString()
	config := func(clientID string) string {
		return testAccArgoCDGatewayFixtures(name) + argoCDGatewayHCL(name, clientID,
			`space_id = "spaces-1"`,
			fmt.Sprintf("environment_ids = [lower(octopusdeploy_environment.%[1]s_first.id), octopusdeploy_environment.%[1]s_first.id]", name),
			fmt.Sprintf("tenant_ids = [lower(octopusdeploy_tenant.%s.id)]", name))
	}
	argoCDGatewayTest(t,
		resource.TestStep{Config: config(strings.ToUpper(clientID)), Check: resource.TestCheckResourceAttr(argoCDGatewayAddress(name), "client_id", strings.ToUpper(clientID))},
		resource.TestStep{Config: config(strings.ToUpper(clientID)), ConfigPlanChecks: argoCDGatewayAction(name, plancheck.ResourceActionNoop)},
		resource.TestStep{Config: config(clientID), ConfigPlanChecks: argoCDGatewayAction(name, plancheck.ResourceActionUpdate)},
	)
}

// Turning on preserve_authentication_token replaced the gateway, which replaced the token it is there to keep. So did a
// change of the tenants while it was on.
func TestAccArgoCDGatewayPreservesTheTokenOfItsClient(t *testing.T) {
	t.Parallel()
	name, clientID := testAccArgoCDGatewayResourceID(), uuid.NewString()
	address, id, token := argoCDGatewayAddress(name), "", ""
	config := func(attributes ...string) string {
		return testAccArgoCDGatewayFixtures(name) + argoCDGatewayHCL(name, clientID, attributes...)
	}
	argoCDGatewayTest(t,
		resource.TestStep{
			Config: config(argoCDGatewayEnvironment(name)),
			Check:  resource.ComposeTestCheckFunc(testAccArgoCDGatewayCaptureID(address, &id), testAccArgoCDGatewayCaptureToken(address, &token)),
		},
		resource.TestStep{
			Config:           config(argoCDGatewayEnvironment(name), argoCDGatewayPreserve),
			ConfigPlanChecks: argoCDGatewayAction(name, plancheck.ResourceActionUpdate),
			Check:            resource.ComposeTestCheckFunc(testAccArgoCDGatewayIDUnchanged(address, &id), testAccArgoCDGatewayTokenUnchanged(address, &token)),
		},
		resource.TestStep{
			// The environments are left out, and have to survive the new registration.
			Config:           config(argoCDGatewayTenant(name), argoCDGatewayPreserve),
			ConfigPlanChecks: argoCDGatewayAction(name, plancheck.ResourceActionUpdate),
			Check: resource.ComposeTestCheckFunc(
				testAccArgoCDGatewayIDReplaced(address, &id),
				testAccArgoCDGatewayTokenUnchanged(address, &token),
				argoCDGatewayInOctopus(name, 1, 1),
			),
		},
		resource.TestStep{
			Config:           config(argoCDGatewayTenant(name), argoCDGatewayPreserve),
			ConfigPlanChecks: argoCDGatewayAction(name, plancheck.ResourceActionNoop),
		},
		resource.TestStep{
			Config:           config("tenant_ids = []", argoCDGatewayPreserve),
			ConfigPlanChecks: argoCDGatewayAction(name, plancheck.ResourceActionUpdate),
			Check:            resource.ComposeTestCheckFunc(testAccArgoCDGatewayTokenUnchanged(address, &token), argoCDGatewayInOctopus(name, 1, 0)),
		},
	)
}

// A registration that Octopus refuses must leave the old gateway in Octopus and in the state.
func TestAccArgoCDGatewayRefusedRegistrationKeepsTheGateway(t *testing.T) {
	t.Parallel()
	name, clientID := testAccArgoCDGatewayResourceID(), uuid.NewString()
	config := func(attributes ...string) string {
		return testAccArgoCDGatewayFixtures(name) + argoCDGatewayHCL(name, clientID, append(attributes, argoCDGatewayPreserve)...)
	}
	id := ""
	argoCDGatewayTest(t,
		resource.TestStep{Config: config(argoCDGatewayEnvironment(name)), Check: testAccArgoCDGatewayCaptureID(argoCDGatewayAddress(name), &id)},
		resource.TestStep{Config: config(argoCDGatewayEnvironment(name), `tenant_ids = ["Tenants-999999"]`), ExpectError: regexp.MustCompile(`'Tenants-999999'\s+was\s+not\s+found`)},
		resource.TestStep{
			Config:           config(argoCDGatewayEnvironment(name)),
			ConfigPlanChecks: argoCDGatewayAction(name, plancheck.ResourceActionNoop),
			Check:            resource.ComposeTestCheckFunc(testAccArgoCDGatewayIDUnchanged(argoCDGatewayAddress(name), &id), argoCDGatewayInOctopus(name, 1, 0)),
		},
	)
}

// A replacement forgot environments that the configuration does not name. Octopus lets a gateway without environments
// deploy to all of them.
func TestAccArgoCDGatewayReplacementDoesNotLoseTheScope(t *testing.T) {
	t.Parallel()
	name, clientID := testAccArgoCDGatewayResourceID(), uuid.NewString()
	config := func(clientID string, attributes ...string) string {
		return testAccArgoCDGatewayFixtures(name) + argoCDGatewayHCL(name, clientID, attributes...)
	}
	refused := regexp.MustCompile(`would\s+lose\s+the\s+scope`)
	argoCDGatewayTest(t,
		resource.TestStep{Config: config(clientID, argoCDGatewayEnvironment(name))},
		resource.TestStep{Config: config(uuid.NewString()), ExpectError: refused},
		resource.TestStep{Config: config(clientID, argoCDGatewayTenant(name)), ExpectError: refused},
		resource.TestStep{
			Config:           config(uuid.NewString(), "environment_ids = []"),
			ConfigPlanChecks: argoCDGatewayAction(name, plancheck.ResourceActionReplace),
			Check:            argoCDGatewayInOctopus(name, 0, 0),
		},
	)
}

// Two registrations of one client at the same time both tried to create its credential, and one failed. Two removals at
// the same time left the credential behind.
func TestAccArgoCDGatewaySharedClientInOneApply(t *testing.T) {
	t.Parallel()
	name, clientID := testAccArgoCDGatewayResourceID(), uuid.NewString()
	other := name + "_other"
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy: func(*terraform.State) error {
			// Octopus only answers a token here when it no longer knows the client.
			registration, err := registerArgoCDGateway(octoClient, "Spaces-1", &argoCDGatewayRegistrationRequest{
				Name: name, ClientID: clientID, Environments: []string{}, Tenants: []string{}, PreserveAuthenticationToken: true,
			})
			if err != nil {
				return err
			}
			if err := deleteArgoCDGateway(octoClient, "Spaces-1", registration.Resource.ID); err != nil {
				return err
			}
			if registration.AuthenticationToken == "" {
				return fmt.Errorf("the credential of client %s outlived its gateways", clientID)
			}
			return nil
		},
		Steps: []resource.TestStep{{
			Config: argoCDGatewayTwoSpaces(name) +
				argoCDGatewayHCL(name, clientID, argoCDGatewayPreserve) +
				argoCDGatewayHCL(other, clientID, argoCDGatewayPreserve, fmt.Sprintf("space_id = octopusdeploy_space.%s.id", name)),
			Check: func(s *terraform.State) error {
				tokens := 0
				for _, gateway := range []string{name, other} {
					if s.RootModule().Resources[argoCDGatewayAddress(gateway)].Primary.Attributes["authentication_token"] != "" {
						tokens++
					}
				}
				if tokens != 1 {
					return fmt.Errorf("%d of the two gateways have a token", tokens)
				}
				return nil
			},
		}},
	})
}

// Registering a known client without preserving its token replaces the token, and the state gets the new one.
func TestAccArgoCDGatewayReplacesTheTokenOfAKnownClient(t *testing.T) {
	t.Parallel()
	name, clientID := testAccArgoCDGatewayResourceID(), uuid.NewString()
	other := name + "_other"
	first := argoCDGatewayTwoSpaces(name) + argoCDGatewayHCL(name, clientID)
	argoCDGatewayTest(t,
		resource.TestStep{Config: first},
		resource.TestStep{
			Config: first + argoCDGatewayHCL(other, clientID, fmt.Sprintf("space_id = octopusdeploy_space.%s.id", name)),
			Check:  resource.TestCheckResourceAttrSet(argoCDGatewayAddress(other), "authentication_token"),
		},
		resource.TestStep{
			ResourceName:            argoCDGatewayAddress(other),
			ImportState:             true,
			ImportStateVerify:       true,
			ImportStateVerifyIgnore: []string{"authentication_token", "certificate_thumbprint"},
			ImportStateIdFunc: func(s *terraform.State) (string, error) {
				attributes := s.RootModule().Resources[argoCDGatewayAddress(other)].Primary.Attributes
				return attributes["space_id"] + ":" + attributes["id"], nil
			},
		},
	)
}

func TestAccArgoCDGatewayRefusesInvalidValues(t *testing.T) {
	t.Parallel()
	name := testAccArgoCDGatewayResourceID()
	steps := []resource.TestStep{}
	for _, test := range []struct{ attribute, expected string }{
		{`environment_ids = [null]`, `must not contain null`},
		{`environment_ids = [""]`, `ID of an environment`},
		{`environment_ids = ["production"]`, `ID of an environment`},
		{`tenant_ids = ["Tenants-1", null]`, `must not contain null`},
		{`tenant_ids = ["globex"]`, `ID of a tenant`},
		{`space_id = ""`, `ID of a space`},
		{`space_id = "Spaces-2/../Spaces-1"`, `ID of a space`},
		{`web_ui_uri = ""`, `Invalid URL`},
		{`web_ui_uri = "javascript:alert(document.domain)"`, `Invalid URL`},
		{`web_ui_uri = "https://admin:secret@argocd.example.com"`, `Invalid URL`},
	} {
		steps = append(steps, resource.TestStep{
			Config:      argoCDGatewayHCL(name, uuid.NewString(), test.attribute),
			PlanOnly:    true,
			ExpectError: regexp.MustCompile(strings.ReplaceAll(test.expected, " ", `\s+`)),
		})
	}
	argoCDGatewayTest(t, steps...)
}

func TestWebURLValidatorDoesNotRepeatAPassword(t *testing.T) {
	attribute := schemas.ArgoCDGatewaySchema{}.GetResourceSchema().Attributes["web_ui_uri"].(resourceSchema.StringAttribute)
	for value, valid := range map[string]bool{
		"https://argocd.example.com":                    true,
		"HTTP://argocd.example.com:8080/argo?x=1":       true,
		"https://admin:hunter2@argocd.example.com":      false,
		"https://admin:hunter2@argocd.example.com:port": false,
		"https://":                            false,
		"//argocd.example.com":                false,
		"data:text/html,hunter2":              false,
		" https://hunter2.example.com":        false,
		"https://" + strings.Repeat("a", 505): false,
		"https://" + strings.Repeat("a", 504): true,
	} {
		resp := validator.StringResponse{}
		attribute.Validators[0].ValidateString(context.Background(), validator.StringRequest{Path: path.Root("web_ui_uri"), ConfigValue: types.StringValue(value)}, &resp)
		problems := ""
		for _, problem := range resp.Diagnostics {
			problems += problem.Detail()
		}
		require.Equal(t, valid, problems == "", "%s: %s", value, problems)
		require.NotContains(t, problems, "hunter2")
	}
}

// fakeArgoCDGateways answers the endpoints for gateways that all have a scope of their own.
func fakeArgoCDGateways(t *testing.T, count int, reads *atomic.Int32) *client.Client {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.Contains(r.URL.Path, "/argocdinstances/summaries"):
			summaries := []map[string]any{}
			for i := range count {
				summaries = append(summaries, map[string]any{"Id": fmt.Sprintf("ArgoCDGateways-%d", i), "Name": fmt.Sprint(i)})
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"Resources": summaries})
		case strings.Contains(r.URL.Path, "/argocdgateways/"):
			reads.Add(1)
			id := r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:]
			_ = json.NewEncoder(w).Encode(map[string]any{"Resource": map[string]any{"Id": id, "SpaceId": "Spaces-1", "ClientId": "client-" + id, "EnvironmentIds": []string{}, "TenantIds": []string{}}})
		default:
			_, _ = w.Write([]byte(`{"Application":"Octopus Deploy","Version":"2027.1.1","Id":"Spaces-1","Items":[],"Links":{}}`))
		}
	}))
	t.Cleanup(server.Close)
	address, err := url.Parse(server.URL)
	require.NoError(t, err)
	octopus, err := client.NewClient(nil, address, "API-FAKE", "Spaces-1")
	require.NoError(t, err)
	return octopus
}

// Each of many creates read every gateway of the space, which runs into the rate limit of Octopus.
func TestFindArgoCDGatewayReadsEachGatewayOnce(t *testing.T) {
	reads := atomic.Int32{}
	octopus := fakeArgoCDGateways(t, 10, &reads)
	for range 5 {
		found, err := findArgoCDGatewayByClientID(octopus, "Spaces-1", "unknown")
		require.NoError(t, err)
		require.Nil(t, found)
	}
	found, err := findArgoCDGatewayByClientID(octopus, "Spaces-1", "CLIENT-ArgoCDGateways-7")
	require.NoError(t, err)
	require.Equal(t, "ArgoCDGateways-7", found.ID)
	require.EqualValues(t, 10, reads.Load())
}

// Octopus drops an environment that is deleted, and a gateway without environments can deploy to all of them. The plan
// was empty when the configuration does not name the environments.
func TestReadWarnsAboutAnArgoCDGatewayThatLostItsScope(t *testing.T) {
	ctx, reads := context.Background(), atomic.Int32{}
	gateways := &argoCDGatewayResource{Config: &Config{Client: fakeArgoCDGateways(t, 1, &reads)}}
	schema := schemas.ArgoCDGatewaySchema{}.GetResourceSchema()

	for environments, warnings := range map[string]int{"Environments-1": 1, "": 0} {
		state := tfsdk.State{Schema: schema, Raw: tftypes.NewValue(schema.Type().TerraformType(ctx), nil)}
		require.False(t, state.SetAttribute(ctx, path.Root("id"), "ArgoCDGateways-0").HasError())
		held := []string{}
		if environments != "" {
			held = append(held, environments)
		}
		require.False(t, state.SetAttribute(ctx, path.Root("environment_ids"), held).HasError())

		resp := frameworkresource.ReadResponse{State: state}
		gateways.Read(ctx, frameworkresource.ReadRequest{State: state}, &resp)
		require.False(t, resp.Diagnostics.HasError(), "%v", resp.Diagnostics)
		require.Equal(t, warnings, resp.Diagnostics.WarningsCount())
	}
}
