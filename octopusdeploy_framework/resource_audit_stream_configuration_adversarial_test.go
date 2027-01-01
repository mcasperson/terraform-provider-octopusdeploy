package octopusdeploy_framework

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"testing"
	"time"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	frameworkresource "github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/require"
)

const auditStreamTestEndpoint = "https://splunk.example.com:8088"

func auditStreamConfig(name string, body string) string {
	return fmt.Sprintf("resource \"octopusdeploy_audit_stream_configuration\" %q {\n%s\n}\n", name, body)
}

func auditStreamSplunk(endpoint string, token string) string {
	if token == "" {
		return fmt.Sprintf("active = true\nsplunk = { endpoint = %q }", endpoint)
	}
	return fmt.Sprintf("active = true\nsplunk = {\nendpoint = %q\nevent_collector_token = %q\n}", endpoint, token)
}

func testAuditStream(t *testing.T, steps ...resource.TestStep) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckAuditStreamConfigurationCleared,
		Steps:                    steps,
	})
}

// The destroy of the old address ran after the create of the new one, and stopped the stream in every apply.
func TestAccAuditStreamSurvivesARename(t *testing.T) {
	parallelExclusive(t, "audit_stream_configuration")
	streams := resource.ComposeTestCheckFunc(
		testAccCheckAuditStreamConfigurationHasDestination("splunkEndpoint"),
		testAccCheckAuditStreamConfigurationActive(true),
	)
	body := auditStreamSplunk(auditStreamTestEndpoint, "token")
	testAuditStream(t,
		resource.TestStep{Config: auditStreamConfig("before", body), Check: streams},
		resource.TestStep{Config: auditStreamConfig("after", body), Check: streams},
	)
}

func TestAccAuditStreamInTwoResourcesIsRefused(t *testing.T) {
	parallelExclusive(t, "audit_stream_configuration")
	first := auditStreamConfig("first", auditStreamSplunk(auditStreamTestEndpoint, "token"))
	testAuditStream(t, resource.TestStep{
		Config:      first + auditStreamConfig("second", auditStreamSplunk("https://other.example.com", "token")),
		ExpectError: regexp.MustCompile(`has\s+already\s+written\s+the\s+settings`),
	})
}

// Removing active planned nothing, and a change in Octopus was not shown.
func TestAccAuditStreamDefaultsAreManaged(t *testing.T) {
	parallelExclusive(t, "audit_stream_configuration")
	name := "octopusdeploy_audit_stream_configuration.test"
	leftOut := auditStreamConfig("test", fmt.Sprintf("open_telemetry = { endpoint = %q }", auditStreamTestEndpoint))
	inactive := resource.ComposeTestCheckFunc(
		testAccCheckAuditStreamConfigurationActive(false),
		resource.TestCheckResourceAttr(name, "open_telemetry.protocol", "HttpProtobuf"),
	)
	update := resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(name, plancheck.ResourceActionUpdate)}}
	testAuditStream(t,
		resource.TestStep{Config: auditStreamConfig("test", fmt.Sprintf("active = true\nopen_telemetry = {\nendpoint = %q\nprotocol = \"Grpc\"\n}", auditStreamTestEndpoint))},
		resource.TestStep{Config: leftOut, ConfigPlanChecks: update, Check: inactive},
		resource.TestStep{
			PreConfig: func() {
				endpoint, grpc := auditStreamTestEndpoint, "Grpc"
				_, err := modifyAuditStreamConfiguration(octoClient, &auditStreamConfiguration{
					Active: true, Stream: &auditStreamTarget{OpenTelemetryEndpoint: &endpoint, OpenTelemetryProtocol: &grpc},
				})
				require.NoError(t, err)
			},
			Config: leftOut, ConfigPlanChecks: update, Check: inactive,
		},
	)
}

func TestAccAuditStreamImportNeedsTheRightID(t *testing.T) {
	parallelExclusive(t, "audit_stream_configuration")
	testAuditStream(t,
		resource.TestStep{Config: auditStreamConfig("test", auditStreamSplunk(auditStreamTestEndpoint, "token"))},
		resource.TestStep{
			ResourceName: "octopusdeploy_audit_stream_configuration.test", ImportState: true, ImportStateId: "Spaces-1",
			ExpectError: regexp.MustCompile(`Import\s+it\s+with\s+the\s+ID`),
		},
	)
}

// auditStreamCollector is a Splunk collector that keeps the Authorization headers it receives.
func auditStreamCollector(t *testing.T) (string, func(expected string) resource.TestCheckFunc) {
	received := make(chan string, 1000)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case received <- r.Header.Get("Authorization"):
		default:
		}
		_, _ = w.Write([]byte(`{"text":"Success","code":0}`))
	}))
	t.Cleanup(server.Close)

	return server.URL, func(expected string) resource.TestCheckFunc {
		return func(*terraform.State) error {
			select {
			case authorization := <-received:
				if authorization != expected {
					return fmt.Errorf("the collector received %q instead of %q", authorization, expected)
				}
				return nil
			case <-time.After(30 * time.Second):
				return fmt.Errorf("the collector received nothing")
			}
		}
	}
}

// Octopus kept the token when the configuration named none, and sent it to the new server.
func TestAccAuditStreamTokenDoesNotFollowTheEndpoint(t *testing.T) {
	parallelExclusive(t, "audit_stream_configuration")
	if os.Getenv("TF_ACC_LOCAL") == "" {
		t.Skip("Octopus has to reach a server on this machine")
	}
	first, firstReceived := auditStreamCollector(t)
	second, secondReceived := auditStreamCollector(t)
	third, thirdReceived := auditStreamCollector(t)

	testAuditStream(t,
		resource.TestStep{Config: auditStreamConfig("test", auditStreamSplunk(first, "token")), Check: firstReceived("Splunk token")},
		resource.TestStep{Config: auditStreamConfig("test", auditStreamSplunk(second, "")), Check: secondReceived("Splunk")},
		resource.TestStep{
			// Neither the configuration nor the state knows this token.
			PreConfig: func() {
				endpoint, token := second, "unknown"
				_, err := modifyAuditStreamConfiguration(octoClient, &auditStreamConfiguration{
					Active: true, Stream: &auditStreamTarget{SplunkEndpoint: &endpoint, SplunkEventCollectorToken: &auditStreamSecret{HasValue: true, NewValue: &token}},
				})
				require.NoError(t, err)
			},
			Config: auditStreamConfig("test", auditStreamSplunk(third, "")), Check: thirdReceived("Splunk"),
		},
	)
}

// Octopus accepts most of these and then stops streaming, or stores another value.
func TestAccAuditStreamRefusesWhatStopsTheStream(t *testing.T) {
	parallelExclusive(t, "audit_stream_configuration")
	openTelemetry := func(body string) string {
		return auditStreamConfig("test", fmt.Sprintf("open_telemetry = {\nendpoint = %q\n%s\n}", auditStreamTestEndpoint, body))
	}
	steps := []resource.TestStep{}
	for _, refused := range []struct{ config, message string }{
		{openTelemetry(`headers = { "Content-Type" = "a" }`), `describes\s+the\s+content`},
		{openTelemetry(`headers = { "a b" = "a" }`), `not\s+allowed\s+in\s+a\s+header\s+name`},
		{openTelemetry(`headers = { "$id" = "a" }`), `start\s+with\s+\$`},
		{openTelemetry(`headers = { a = null }`), `is\s+null`},
		{openTelemetry(`headers = { a = "a\nb" }`), `line\s+break`},
		{openTelemetry(`headers = { a = "é" }`), `not\s+ASCII`},
		{openTelemetry(`headers = { a = "2024-01-01T00:00:00Z" }`), `like\s+a\s+date`},
		{openTelemetry(`headers = { Authorization = "user:password" }`), `scheme`},
		{openTelemetry("protocol = \"Grpc\"\nheaders = { a-bin = \"a\" }"), `binary\s+value`},
		{openTelemetry("headers = { a = \"#{Secret}\" }\nsecret = \"a\\n\""), `line\s+break`},
		{openTelemetry(`secret = ""`), `is\s+blank`},
		{auditStreamConfig("test", auditStreamSplunk(auditStreamTestEndpoint, "token\n")), `line\s+break`},
		{auditStreamConfig("test", auditStreamSplunk(auditStreamTestEndpoint, " ")), `is\s+blank`},
		{auditStreamConfig("test", auditStreamSplunk(auditStreamTestEndpoint+" ", "token")), `white\s+space`},
		{auditStreamConfig("test", auditStreamSplunk("https://user:password@example.com", "token")), `user\s+name\s+or\s+password`},
		{auditStreamConfig("test", `sumo_logic = { endpoint = "" }`), `is\s+empty`},
	} {
		steps = append(steps, resource.TestStep{Config: refused.config, PlanOnly: true, ExpectError: regexp.MustCompile(refused.message)})
	}
	testAuditStream(t, append(steps, resource.TestStep{
		Config: openTelemetry("headers = { Authorization = \"Bearer #{Secret}\" }\nsecret = \"a\""),
		Check:  testAccCheckAuditStreamConfigurationHasDestination("openTelemetryEndpoint"),
	})...)
}

func TestRemovesAuditStreamToken(t *testing.T) {
	stream := func(endpoint string, token types.String) *schemas.SplunkStreamResourceModel {
		return &schemas.SplunkStreamResourceModel{Endpoint: types.StringValue(endpoint), EventCollectorToken: token}
	}
	none, token := types.StringNull(), types.StringValue("token")

	require.False(t, removesAuditStreamToken(nil, stream("https://a", token)))
	require.False(t, removesAuditStreamToken(stream("https://b", token), stream("https://a", none)))
	require.False(t, removesAuditStreamToken(stream("https://a/path", none), stream("https://a:443", none)))
	require.True(t, removesAuditStreamToken(stream("https://a", none), stream("https://a", token)))
	require.True(t, removesAuditStreamToken(stream("http://a", none), stream("https://a", none)))
	require.True(t, removesAuditStreamToken(stream("https://a", none), nil))
}

// Creating the resource replaced a stream that somebody else had configured, or only removed its token, without a word.
func TestAuditStreamWarnsBeforeItReplacesAnotherStream(t *testing.T) {
	ctx := context.Background()
	const address = "https://splunk.example.com"
	splunk := fmt.Sprintf(`{"SplunkEndpoint":%q,"SplunkEventCollectorToken":{"HasValue":true}}`, address)
	schema := schemas.AuditStreamConfigurationSchema{}.GetResourceSchema()
	empty := tftypes.NewValue(schema.Type().TerraformType(ctx), nil)

	for name, test := range map[string]struct {
		stream   string
		token    types.String
		warnings int
	}{
		"no stream":                     {`null`, types.StringValue("token"), 0},
		"same stream":                   {splunk, types.StringValue("token"), 0},
		"same stream without its token": {splunk, types.StringNull(), 1},
		"another address":               {`{"SplunkEndpoint":"https://other.example.com"}`, types.StringValue("token"), 1},
		"another kind":                  {`{"SumoLogicEndpoint":{"HasValue":true}}`, types.StringValue("token"), 1},
	} {
		t.Run(name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if r.URL.Path == auditStreamConfigurationPath() {
					_, _ = fmt.Fprintf(w, `{"Active":true,"StreamConfigurationResource":%s}`, test.stream)
					return
				}
				_, _ = w.Write([]byte(approvalRuleServerSetup))
			}))
			defer server.Close()
			config := &Config{Address: server.URL, ApiKey: "API-AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"}
			require.Empty(t, config.SetOctopus(ctx).Errors())

			plan := tfsdk.Plan{Schema: schema, Raw: empty}
			require.Empty(t, plan.Set(ctx, &schemas.AuditStreamConfigurationResourceModel{
				Active: types.BoolValue(true),
				Splunk: &schemas.SplunkStreamResourceModel{Endpoint: types.StringValue(address), EventCollectorToken: test.token},
			}))
			response := frameworkresource.ModifyPlanResponse{Plan: plan}
			(&auditStreamConfigurationResource{Config: config}).ModifyPlan(ctx,
				frameworkresource.ModifyPlanRequest{Plan: plan, State: tfsdk.State{Schema: schema, Raw: empty}}, &response)
			require.Empty(t, response.Diagnostics.Errors())
			require.Len(t, response.Diagnostics.Warnings(), test.warnings)
		})
	}
}
