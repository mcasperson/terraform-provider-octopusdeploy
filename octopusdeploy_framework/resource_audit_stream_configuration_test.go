package octopusdeploy_framework

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/require"
)

const (
	testAccAuditStreamSplunkToken          = "S3cret-HEC-token"
	testAccAuditStreamOpenTelemetricSecret = "S3cret-otel-token"
)

// The instance holds one audit stream configuration, so these tests write it,
// change it and let the harness empty it again at the end of each test.
func TestAccAuditStreamConfigurationSplunk(t *testing.T) {
	parallelExclusive(t, "audit_stream_configuration")
	resourceName := "octopusdeploy_audit_stream_configuration.acceptance"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckAuditStreamConfigurationCleared,
		Steps: []resource.TestStep{
			{
				Config: testAccAuditStreamConfigurationSplunkConfig("https://splunk.example.com:8088/services/collector/event", testAccAuditStreamSplunkToken, "Splunk HTTP Event Collector", true),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckAuditStreamConfigurationDestination("splunkEndpoint", "https://splunk.example.com:8088/services/collector/event"),
					resource.TestCheckResourceAttr(resourceName, "splunk.endpoint", "https://splunk.example.com:8088/services/collector/event"),
					resource.TestCheckResourceAttr(resourceName, "splunk.event_collector_token", testAccAuditStreamSplunkToken),
					resource.TestCheckResourceAttr(resourceName, "description", "Splunk HTTP Event Collector"),
					resource.TestCheckResourceAttr(resourceName, "active", "true"),
					// Octopus reports the singleton by a fixed ID rather than
					// one it allocates.
					resource.TestCheckResourceAttr(resourceName, "id", schemas.AuditStreamConfigurationID),
					// The configuration holds one destination, so the other two
					// are reported as absent.
					resource.TestCheckNoResourceAttr(resourceName, "open_telemetry"),
					resource.TestCheckNoResourceAttr(resourceName, "sumo_logic"),
				),
			},
			// The imported state carries everything Octopus reports, which is
			// everything but the token Octopus never returns.
			{
				ResourceName:            resourceName,
				ImportState:             true,
				ImportStateId:           schemas.AuditStreamConfigurationID,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"splunk.event_collector_token"},
			},
			// A configuration that no longer names a description is written
			// without one, because Octopus replaces the whole configuration with
			// every write.
			{
				Config: testAccAuditStreamConfigurationSplunkConfig("https://splunk.example.com:8088/services/collector/event", testAccAuditStreamSplunkToken, "", false),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckAuditStreamConfigurationActive(false),
					resource.TestCheckNoResourceAttr(resourceName, "description"),
					resource.TestCheckResourceAttr(resourceName, "active", "false"),
				),
			},
		},
	})
}

// An OpenTelemetry destination carries a protocol, headers and a secret that the
// endpoint and the header values name with the substitution token Octopus
// expands when it connects.
func TestAccAuditStreamConfigurationOpenTelemetry(t *testing.T) {
	parallelExclusive(t, "audit_stream_configuration")
	resourceName := "octopusdeploy_audit_stream_configuration.acceptance"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckAuditStreamConfigurationCleared,
		Steps: []resource.TestStep{
			{
				Config: testAccAuditStreamConfigurationOpenTelemetryConfig("https://otel.example.com:4318/v1/logs?token="+schemas.AuditStreamOpenTelemetrySecretToken, schemas.AuditStreamOpenTelemetryProtocolGrpc, map[string]string{"Authorization": "Bearer " + schemas.AuditStreamOpenTelemetrySecretToken}, testAccAuditStreamOpenTelemetricSecret, "OpenTelemetry collector"),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckAuditStreamConfigurationDestination("openTelemetryEndpoint", "https://otel.example.com:4318/v1/logs?token="+schemas.AuditStreamOpenTelemetrySecretToken),
					resource.TestCheckResourceAttr(resourceName, "open_telemetry.endpoint", "https://otel.example.com:4318/v1/logs?token="+schemas.AuditStreamOpenTelemetrySecretToken),
					resource.TestCheckResourceAttr(resourceName, "open_telemetry.protocol", schemas.AuditStreamOpenTelemetryProtocolGrpc),
					resource.TestCheckResourceAttr(resourceName, "open_telemetry.headers.Authorization", "Bearer "+schemas.AuditStreamOpenTelemetrySecretToken),
					resource.TestCheckResourceAttr(resourceName, "open_telemetry.secret", testAccAuditStreamOpenTelemetricSecret),
					resource.TestCheckNoResourceAttr(resourceName, "splunk"),
					resource.TestCheckNoResourceAttr(resourceName, "sumo_logic"),
				),
			},
			// The imported state carries the endpoint, the protocol and the
			// headers as Octopus holds them, which is the unexpanded form of the
			// values naming the substitution token, and no secret.
			{
				ResourceName:            resourceName,
				ImportState:             true,
				ImportStateId:           schemas.AuditStreamConfigurationID,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"open_telemetry.secret"},
			},
			// A configuration that names no protocol is written without one,
			// which is how Octopus is told to use the protocol it defaults to.
			{
				Config: testAccAuditStreamConfigurationOpenTelemetryWithoutProtocolConfig("https://otel.example.com:4318/v1/logs"),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckAuditStreamConfigurationDestination("openTelemetryProtocol", schemas.AuditStreamOpenTelemetryProtocolHttpProtobuf),
					resource.TestCheckResourceAttr(resourceName, "open_telemetry.protocol", schemas.AuditStreamOpenTelemetryProtocolHttpProtobuf),
					resource.TestCheckNoResourceAttr(resourceName, "open_telemetry.headers"),
					resource.TestCheckNoResourceAttr(resourceName, "open_telemetry.secret"),
				),
			},
		},
	})
}

// The URL of a Sumo Logic source is a credential, so Octopus writes it, keeps it
// and reports that it holds one without reporting what it is.
func TestAccAuditStreamConfigurationSumoLogic(t *testing.T) {
	parallelExclusive(t, "audit_stream_configuration")
	resourceName := "octopusdeploy_audit_stream_configuration.acceptance"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckAuditStreamConfigurationCleared,
		Steps: []resource.TestStep{
			{
				Config: testAccAuditStreamConfigurationSumoLogicConfig("https://sumologic.example.com/api/v1/collectors/http/1234567890"),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckAuditStreamConfigurationHasDestination("sumoLogicEndpoint"),
					resource.TestCheckResourceAttr(resourceName, "sumo_logic.endpoint", "https://sumologic.example.com/api/v1/collectors/http/1234567890"),
					resource.TestCheckNoResourceAttr(resourceName, "splunk"),
					resource.TestCheckNoResourceAttr(resourceName, "open_telemetry"),
				),
			},
			// The URL Octopus never returns is absent from the imported state, so
			// the first plan after an import writes the URL the configuration
			// names.
			{
				ResourceName:            resourceName,
				ImportState:             true,
				ImportStateId:           schemas.AuditStreamConfigurationID,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"sumo_logic.endpoint"},
			},
		},
	})
}

// Octopus holds one destination per configuration, so naming another replaces it
// and clears everything the replaced destination carried.
func TestAccAuditStreamConfigurationReplacesDestination(t *testing.T) {
	parallelExclusive(t, "audit_stream_configuration")
	resourceName := "octopusdeploy_audit_stream_configuration.acceptance"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckAuditStreamConfigurationCleared,
		Steps: []resource.TestStep{
			{
				Config: testAccAuditStreamConfigurationSplunkConfig("https://splunk.example.com:8088/services/collector/event", testAccAuditStreamSplunkToken, "the first destination", false),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckAuditStreamConfigurationDestination("splunkEndpoint", "https://splunk.example.com:8088/services/collector/event"),
				),
			},
			{
				Config: testAccAuditStreamConfigurationSumoLogicConfig("https://sumologic.example.com/api/v1/collectors/http/2345678901"),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckAuditStreamConfigurationHasDestination("sumoLogicEndpoint"),
					testAccCheckAuditStreamConfigurationHasNotDestination("splunkEndpoint"),
					testAccCheckAuditStreamConfigurationHasNotDestination("openTelemetryEndpoint"),
					resource.TestCheckNoResourceAttr(resourceName, "splunk"),
					resource.TestCheckResourceAttr(resourceName, "sumo_logic.endpoint", "https://sumologic.example.com/api/v1/collectors/http/2345678901"),
					resource.TestCheckNoResourceAttr(resourceName, "description"),
				),
			},
		},
	})
}

// Changing the endpoint of a destination rewrites the whole configuration, and a
// credential Octopus never reports is re-applied from the state it keeps.
func TestAccAuditStreamConfigurationUpdateDestination(t *testing.T) {
	parallelExclusive(t, "audit_stream_configuration")
	resourceName := "octopusdeploy_audit_stream_configuration.acceptance"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckAuditStreamConfigurationCleared,
		Steps: []resource.TestStep{
			{
				Config: testAccAuditStreamConfigurationSplunkConfig("https://first.example.com:8088/services/collector/event", testAccAuditStreamSplunkToken, "the first endpoint", false),
			},
			{
				Config: testAccAuditStreamConfigurationSplunkConfig("https://second.example.com:8088/services/collector/event", testAccAuditStreamSplunkToken, "the second endpoint", true),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckAuditStreamConfigurationDestination("splunkEndpoint", "https://second.example.com:8088/services/collector/event"),
					testAccCheckAuditStreamConfigurationActive(true),
					resource.TestCheckResourceAttr(resourceName, "splunk.endpoint", "https://second.example.com:8088/services/collector/event"),
					resource.TestCheckResourceAttr(resourceName, "splunk.event_collector_token", testAccAuditStreamSplunkToken),
					resource.TestCheckResourceAttr(resourceName, "description", "the second endpoint"),
					resource.TestCheckResourceAttr(resourceName, "active", "true"),
				),
			},
		},
	})
}

func TestAccAuditStreamConfigurationValidatesAttributes(t *testing.T) {
	parallelExclusive(t, "audit_stream_configuration")
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			// A configuration naming no destination is the absence of one, which
			// this resource reports rather than manages.
			{
				Config:      testAccAuditStreamConfigurationWithoutDestinationConfig(),
				ExpectError: regexp.MustCompile(`(?i)Exactly\s+one\s+of\s+these\s+attributes\s+must\s+be\s+configured`),
			},
			// Octopus holds one destination, so a configuration naming two is
			// refused before any of them is written.
			{
				Config:      testAccAuditStreamConfigurationTwoDestinationsConfig(),
				ExpectError: regexp.MustCompile(`(?i)Exactly\s+one\s+of\s+these\s+attributes\s+must\s+be\s+configured`),
			},
			// The OpenTelemetry sink of an audit stream speaks two protocols and
			// Octopus refuses the name of any other.
			{
				Config:      testAccAuditStreamConfigurationOpenTelemetryProtocolConfig("HttpJson"),
				ExpectError: regexp.MustCompile(`(?i)value\s+must\s+be\s+one\s+of`),
			},
			// Octopus reports the destination of a configuration that names no
			// header as an empty set of them, which is the same to this resource
			// as no headers at all.
			{
				Config:      testAccAuditStreamConfigurationWithoutHeadersConfig(),
				ExpectError: regexp.MustCompile(`(?i)headers\s+map\s+must\s+contain\s+at\s+least\s+1\s+elements`),
			},
			// A secret that no value names is one Octopus would never send, and a
			// substitution token that no secret backs expands to nothing.
			{
				Config:      testAccAuditStreamConfigurationOpenTelemetrySecretConfig("https://otel.example.com:4318/v1/logs", "no token names this secret"),
				ExpectError: regexp.MustCompile(`(?i)not\s+used\s+in\s+the\s+endpoint\s+URL\s+or\s+the\s+header\s+values`),
			},
			{
				Config:      testAccAuditStreamConfigurationOpenTelemetrySecretConfig("https://otel.example.com:4318/v1/logs?token="+schemas.AuditStreamOpenTelemetrySecretToken, ""),
				ExpectError: regexp.MustCompile(`(?i)the\s+endpoint\s+URL\s+or\s+the\s+header\s+values\s+have\s+the\s+secret\s+substitution\s+token`),
			},
			// Octopus reads the destination from the endpoint property and then
			// refuses a URL that is not HTTP or HTTPS.
			{
				Config:      testAccAuditStreamConfigurationSplunkEndpointConfig("not a url"),
				ExpectError: regexp.MustCompile(`(?i)is\s+not\s+a\s+valid\s+HTTP\(S\)\s+URL`),
			},
		},
	})
}

func TestAuditStreamConfigurationPath(t *testing.T) {
	require.Equal(t, "/api/audit-stream", auditStreamConfigurationPath())
}

func TestAuditStreamConfigurationRequest(t *testing.T) {
	// A configuration with a Splunk destination names the properties of that
	// destination alone, because Octopus reads the first destination it finds in
	// a request as the one the request asks for.
	model := &schemas.AuditStreamConfigurationResourceModel{
		Active:      types.BoolValue(true),
		Description: types.StringValue("streamed audit events"),
		Splunk: &schemas.SplunkStreamResourceModel{
			Endpoint:            types.StringValue("https://splunk.example.com:8088/services/collector/event"),
			EventCollectorToken: types.StringValue("a token"),
		},
	}

	request := auditStreamConfigurationRequest(model)

	require.True(t, request.Active)
	require.Equal(t, "streamed audit events", *request.Description)
	require.NotNil(t, request.Stream.SplunkEndpoint)
	require.Equal(t, "https://splunk.example.com:8088/services/collector/event", *request.Stream.SplunkEndpoint)
	require.NotNil(t, request.Stream.SplunkEventCollectorToken)
	require.True(t, request.Stream.SplunkEventCollectorToken.HasValue)
	require.Equal(t, "a token", *request.Stream.SplunkEventCollectorToken.NewValue)
	require.Nil(t, request.Stream.OpenTelemetryEndpoint)
	require.Nil(t, request.Stream.SumoLogicEndpoint)

	// Octopus keeps the token of a destination it already holds whenever a request
	// names no new one, and a request that names the endpoint but leaves the
	// token property out fails inside Octopus, so a configuration that names no
	// token asks for none by naming the property without a new value.
	model.Splunk.EventCollectorToken = types.StringNull()
	request = auditStreamConfigurationRequest(model)
	require.NotNil(t, request.Stream.SplunkEventCollectorToken)
	require.False(t, request.Stream.SplunkEventCollectorToken.HasValue)
	require.Nil(t, request.Stream.SplunkEventCollectorToken.NewValue)

	// An OpenTelemetry destination sends its endpoint, its protocol, its headers
	// and its secret.
	model = &schemas.AuditStreamConfigurationResourceModel{
		Active: types.BoolValue(false),
		OpenTelemetry: &schemas.OpenTelemetryStreamResourceModel{
			Endpoint: types.StringValue("https://otel.example.com:4318/v1/logs?token=#{Secret}"),
			Protocol: types.StringValue(schemas.AuditStreamOpenTelemetryProtocolGrpc),
			Headers: types.MapValueMust(
				types.StringType,
				map[string]attr.Value{"Authorization": types.StringValue("Bearer #{Secret}")},
			),
			Secret: types.StringValue("a secret"),
		},
	}

	request = auditStreamConfigurationRequest(model)
	require.False(t, request.Active)
	require.Nil(t, request.Description)
	require.Equal(t, "https://otel.example.com:4318/v1/logs?token=#{Secret}", *request.Stream.OpenTelemetryEndpoint)
	require.Equal(t, schemas.AuditStreamOpenTelemetryProtocolGrpc, *request.Stream.OpenTelemetryProtocol)
	require.Equal(t, map[string]string{"Authorization": "Bearer #{Secret}"}, request.Stream.OpenTelemetryHeaders)
	require.True(t, request.Stream.OpenTelemetrySecret.HasValue)
	require.Equal(t, "a secret", *request.Stream.OpenTelemetrySecret.NewValue)
	require.Nil(t, request.Stream.SplunkEndpoint)

	// A protocol that is not configured is sent as no protocol, which is how
	// Octopus is told to use the one it defaults to, and a configuration with no
	// headers and no secret sends neither.
	model.OpenTelemetry.Protocol = types.StringNull()
	model.OpenTelemetry.Headers = types.MapNull(types.StringType)
	model.OpenTelemetry.Secret = types.StringNull()
	request = auditStreamConfigurationRequest(model)
	require.Nil(t, request.Stream.OpenTelemetryProtocol)
	require.Nil(t, request.Stream.OpenTelemetryHeaders)
	require.Nil(t, request.Stream.OpenTelemetrySecret)

	// A Sumo Logic destination names its URL as a credential, because Octopus
	// holds it as one.
	model = &schemas.AuditStreamConfigurationResourceModel{
		Active: types.BoolValue(true),
		SumoLogic: &schemas.SumoLogicStreamResourceModel{
			Endpoint: types.StringValue("https://sumologic.example.com/api/v1/collectors/http/1"),
		},
	}

	request = auditStreamConfigurationRequest(model)
	require.NotNil(t, request.Stream.SumoLogicEndpoint)
	require.True(t, request.Stream.SumoLogicEndpoint.HasValue)
	require.Equal(t, "https://sumologic.example.com/api/v1/collectors/http/1", *request.Stream.SumoLogicEndpoint.NewValue)
	require.Nil(t, request.Stream.SplunkEndpoint)
	require.Nil(t, request.Stream.OpenTelemetryEndpoint)

	// A configuration cleared by deleting this resource names no destination at
	// all, which is how Octopus is told to hold none.
	request = auditStreamConfigurationRequest(&schemas.AuditStreamConfigurationResourceModel{})
	require.Nil(t, request.Stream)
	require.False(t, request.Active)
	require.Nil(t, request.Description)
}

func TestFlattenAuditStreamConfiguration(t *testing.T) {
	// The token Octopus never reports is the one the model it was given holds.
	splunk := &auditStreamConfiguration{
		Active:      true,
		Description: auditStreamPointer("streamed audit events"),
		Stream: &auditStreamTarget{
			SplunkEndpoint:            auditStreamPointer("https://splunk.example.com:8088/services/collector/event"),
			SplunkEventCollectorToken: &auditStreamSecret{HasValue: true},
		},
	}

	model := &schemas.AuditStreamConfigurationResourceModel{
		Splunk: &schemas.SplunkStreamResourceModel{
			EventCollectorToken: types.StringValue("a token"),
		},
	}
	flattenAuditStreamConfiguration(splunk, model)

	require.Equal(t, schemas.AuditStreamConfigurationID, model.ID.ValueString())
	require.True(t, model.Active.ValueBool())
	require.Equal(t, "streamed audit events", model.Description.ValueString())
	require.Nil(t, model.OpenTelemetry)
	require.Nil(t, model.SumoLogic)
	require.Equal(t, "https://splunk.example.com:8088/services/collector/event", model.Splunk.Endpoint.ValueString())
	require.Equal(t, "a token", model.Splunk.EventCollectorToken.ValueString())

	// The secret of an OpenTelemetry destination is kept only while Octopus
	// reports that it holds one, and its headers are kept as it reports them.
	openTelemetry := &auditStreamConfiguration{
		Stream: &auditStreamTarget{
			OpenTelemetryEndpoint: auditStreamPointer("https://otel.example.com:4318/v1/logs?token=#{Secret}"),
			OpenTelemetryProtocol: auditStreamPointer(schemas.AuditStreamOpenTelemetryProtocolHttpProtobuf),
			OpenTelemetryHeaders:  map[string]string{"Authorization": "Bearer #{Secret}"},
			OpenTelemetrySecret:   &auditStreamSecret{HasValue: true},
		},
	}

	model = &schemas.AuditStreamConfigurationResourceModel{
		OpenTelemetry: &schemas.OpenTelemetryStreamResourceModel{
			Secret: types.StringValue("a secret"),
		},
	}
	flattenAuditStreamConfiguration(openTelemetry, model)

	require.Equal(t, schemas.AuditStreamOpenTelemetryProtocolHttpProtobuf, model.OpenTelemetry.Protocol.ValueString())
	require.Equal(t, "a secret", model.OpenTelemetry.Secret.ValueString())
	require.Equal(t, 1, len(model.OpenTelemetry.Headers.Elements()))
	require.Nil(t, model.Splunk)

	// A destination with no header is reported as an empty set of them, which is
	// the same to this resource as no headers at all, and a destination with no
	// secret reports nothing to keep.
	openTelemetry.Stream.OpenTelemetryHeaders = map[string]string{}
	openTelemetry.Stream.OpenTelemetrySecret = &auditStreamSecret{HasValue: false}
	model = &schemas.AuditStreamConfigurationResourceModel{
		OpenTelemetry: &schemas.OpenTelemetryStreamResourceModel{
			Secret: types.StringValue("a secret"),
		},
	}
	flattenAuditStreamConfiguration(openTelemetry, model)
	require.True(t, model.OpenTelemetry.Headers.IsNull())
	require.True(t, model.OpenTelemetry.Secret.IsNull())

	// The URL of a Sumo Logic source is a credential Octopus reports as held
	// without reporting what it is.
	sumoLogic := &auditStreamConfiguration{
		Stream: &auditStreamTarget{
			SumoLogicEndpoint: &auditStreamSecret{HasValue: true},
		},
	}

	model = &schemas.AuditStreamConfigurationResourceModel{
		SumoLogic: &schemas.SumoLogicStreamResourceModel{
			Endpoint: types.StringValue("https://sumologic.example.com/api/v1/collectors/http/1"),
		},
	}
	flattenAuditStreamConfiguration(sumoLogic, model)
	require.Equal(t, "https://sumologic.example.com/api/v1/collectors/http/1", model.SumoLogic.Endpoint.ValueString())
	require.Nil(t, model.Splunk)

	// A configuration whose destination was removed elsewhere has no destination
	// to report, and no description either.
	model = &schemas.AuditStreamConfigurationResourceModel{
		Splunk: &schemas.SplunkStreamResourceModel{},
	}
	flattenAuditStreamConfiguration(&auditStreamConfiguration{}, model)
	require.Nil(t, model.Splunk)
	require.Nil(t, model.SumoLogic)
	require.Nil(t, model.OpenTelemetry)
	require.True(t, model.Description.IsNull())
	require.False(t, model.Active.ValueBool())
}

func TestAuditStreamValueIsBlank(t *testing.T) {
	require.True(t, auditStreamValueIsBlank(types.StringNull()))
	require.True(t, auditStreamValueIsBlank(types.StringUnknown()))
	require.True(t, auditStreamValueIsBlank(types.StringValue("")))
	require.False(t, auditStreamValueIsBlank(types.StringValue("a token")))
}

// auditStreamPointer names a value the way Octopus reports a property that holds
// one, which is as a pointer, leaving the nil to report a property that holds
// nothing.
func auditStreamPointer(value string) *string {
	return &value
}

func TestAuditStreamHeadersFromAPI(t *testing.T) {
	require.True(t, auditStreamHeadersFromAPI(nil).IsNull())
	require.True(t, auditStreamHeadersFromAPI(map[string]string{}).IsNull())

	headers := auditStreamHeadersFromAPI(map[string]string{"X-Tenant": "acme"})
	require.Equal(t, 1, len(headers.Elements()))
	require.Equal(t, types.StringValue("acme"), headers.Elements()["X-Tenant"])
}

// The destination Octopus holds is the one its answer names, which is not the
// destination a model of this resource has to name while the instance holds a
// configuration somebody else wrote.
func testAccCheckAuditStreamConfigurationDestination(property string, endpoint string) resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		configuration, err := getAuditStreamConfiguration(octoClient)
		if err != nil {
			return fmt.Errorf("error retrieving audit stream configuration: %s", err)
		}

		value, err := auditStreamReportedProperty(configuration, property)
		if err != nil {
			return err
		}

		if value == nil || *value != endpoint {
			return fmt.Errorf("the audit stream configuration should name %s %s, but names %v", property, endpoint, value)
		}

		return nil
	}
}

func testAccCheckAuditStreamConfigurationHasDestination(property string) resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		configuration, err := getAuditStreamConfiguration(octoClient)
		if err != nil {
			return fmt.Errorf("error retrieving audit stream configuration: %s", err)
		}

		value, err := auditStreamReportedProperty(configuration, property)
		if err != nil {
			return err
		}

		if value == nil {
			return fmt.Errorf("the audit stream configuration should name %s, but names another destination or none", property)
		}

		return nil
	}
}

func testAccCheckAuditStreamConfigurationHasNotDestination(property string) resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		configuration, err := getAuditStreamConfiguration(octoClient)
		if err != nil {
			return fmt.Errorf("error retrieving audit stream configuration: %s", err)
		}

		value, err := auditStreamReportedProperty(configuration, property)
		if err != nil {
			return err
		}

		if value != nil {
			return fmt.Errorf("the audit stream configuration should name no %s, but names %s", property, *value)
		}

		return nil
	}
}

func testAccCheckAuditStreamConfigurationActive(active bool) resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		configuration, err := getAuditStreamConfiguration(octoClient)
		if err != nil {
			return fmt.Errorf("error retrieving audit stream configuration: %s", err)
		}

		if configuration.Active != active {
			return fmt.Errorf("the audit stream configuration should be active as %t, but is active as %t", active, configuration.Active)
		}

		return nil
	}
}

// auditStreamReportedProperty reads one of the three endpoints Octopus reports,
// answering nil for the destination a configuration does not hold.
func auditStreamReportedProperty(configuration *auditStreamConfiguration, property string) (*string, error) {
	if configuration.Stream == nil {
		return nil, nil
	}

	switch property {
	case "splunkEndpoint":
		return configuration.Stream.SplunkEndpoint, nil
	case "openTelemetryEndpoint":
		return configuration.Stream.OpenTelemetryEndpoint, nil
	case "sumoLogicEndpoint":
		if configuration.Stream.SumoLogicEndpoint == nil {
			return nil, nil
		}

		// Octopus reports the URL of a Sumo Logic source as a credential without
		// reporting what it is, so this answers the fact that one is held.
		held := "held"
		return &held, nil
	case "openTelemetryProtocol":
		return configuration.Stream.OpenTelemetryProtocol, nil
	}

	return nil, fmt.Errorf("the audit stream configuration reports no property named %s", property)
}

// Destroying the resource empties the configuration rather than removing the
// document Octopus keeps for it, so a configuration without a destination is
// what an instance without this resource looks like.
func testAccCheckAuditStreamConfigurationCleared(s *terraform.State) error {
	configuration, err := getAuditStreamConfiguration(octoClient)
	if err != nil {
		return fmt.Errorf("error retrieving audit stream configuration: %s", err)
	}

	if configuration.Stream != nil {
		return fmt.Errorf("the audit stream configuration should have been cleared, but still names a destination")
	}

	if configuration.Active {
		return fmt.Errorf("the audit stream configuration should have been cleared, but is still active")
	}

	if configuration.Description != nil {
		return fmt.Errorf("the audit stream configuration should have been cleared, but still names %s", *configuration.Description)
	}

	return nil
}

func testAccAuditStreamConfigurationSplunkConfig(endpoint string, token string, description string, active bool) string {
	optionalDescription := ""
	if description != "" {
		optionalDescription = fmt.Sprintf("  description = %q\n", description)
	}

	return fmt.Sprintf(`
resource "octopusdeploy_audit_stream_configuration" "acceptance" {
  active = %[2]t
%[3]s
  splunk = {
    endpoint                = %[1]q
    event_collector_token   = %[4]q
  }
}
`, endpoint, active, optionalDescription, token)
}

func testAccAuditStreamConfigurationSplunkEndpointConfig(endpoint string) string {
	return fmt.Sprintf(`
resource "octopusdeploy_audit_stream_configuration" "acceptance" {
  splunk = {
    endpoint = %[1]q
  }
}
`, endpoint)
}

func testAccAuditStreamConfigurationOpenTelemetryConfig(endpoint string, protocol string, headers map[string]string, secret string, description string) string {
	headerValues := ""
	if len(headers) > 0 {
		headerValues = "    headers = {\n"
		for name, value := range headers {
			headerValues += fmt.Sprintf("      %s = %q\n", name, value)
		}
		headerValues += "    }\n"
	}

	return fmt.Sprintf(`
resource "octopusdeploy_audit_stream_configuration" "acceptance" {
  active      = true
  description = %q

  open_telemetry = {
    endpoint = %q
    protocol = %q
%[4]s    secret   = %q
  }
}
`, description, endpoint, protocol, headerValues, secret)
}

func testAccAuditStreamConfigurationOpenTelemetryWithoutProtocolConfig(endpoint string) string {
	return fmt.Sprintf(`
resource "octopusdeploy_audit_stream_configuration" "acceptance" {
  open_telemetry = {
    endpoint = %[1]q
  }
}
`, endpoint)
}

func testAccAuditStreamConfigurationOpenTelemetryProtocolConfig(protocol string) string {
	return fmt.Sprintf(`
resource "octopusdeploy_audit_stream_configuration" "acceptance" {
  open_telemetry = {
    endpoint = "https://otel.example.com:4318/v1/logs"
    protocol = %[1]q
  }
}
`, protocol)
}

func testAccAuditStreamConfigurationWithoutHeadersConfig() string {
	return `
resource "octopusdeploy_audit_stream_configuration" "acceptance" {
  open_telemetry = {
    endpoint = "https://otel.example.com:4318/v1/logs"
    headers  = {}
  }
}
`
}

func testAccAuditStreamConfigurationOpenTelemetrySecretConfig(endpoint string, secret string) string {
	optionalSecret := ""
	if secret != "" {
		optionalSecret = fmt.Sprintf("      secret   = %q\n", secret)
	}

	return fmt.Sprintf(`
resource "octopusdeploy_audit_stream_configuration" "acceptance" {
  open_telemetry = {
    endpoint = %[1]q
%[2]s  }
}
`, endpoint, optionalSecret)
}

func testAccAuditStreamConfigurationSumoLogicConfig(endpoint string) string {
	return fmt.Sprintf(`
resource "octopusdeploy_audit_stream_configuration" "acceptance" {
  sumo_logic = {
    endpoint = %[1]q
  }
}
`, endpoint)
}

func testAccAuditStreamConfigurationWithoutDestinationConfig() string {
	return `
resource "octopusdeploy_audit_stream_configuration" "acceptance" {
  active = false
}
`
}

func testAccAuditStreamConfigurationTwoDestinationsConfig() string {
	return `
resource "octopusdeploy_audit_stream_configuration" "acceptance" {
  splunk = {
    endpoint = "https://splunk.example.com:8088/services/collector/event"
  }

  sumo_logic = {
    endpoint = "https://sumologic.example.com/api/v1/collectors/http/3456789012"
  }
}
`
}
