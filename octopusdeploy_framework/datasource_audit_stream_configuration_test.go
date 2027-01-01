package octopusdeploy_framework

import (
	"testing"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/stretchr/testify/require"
)

// The instance holds one audit stream configuration, so the data source reports
// whatever the resource of the same test wrote, and leaves out the credentials
// Octopus never returns.
func TestAccDataSourceAuditStreamConfiguration(t *testing.T) {
	parallelExclusive(t, "audit_stream_configuration")
	resourceName := "octopusdeploy_audit_stream_configuration.acceptance"
	dataSourceName := "data.octopusdeploy_audit_stream_configuration.acceptance"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckAuditStreamConfigurationCleared,
		Steps: []resource.TestStep{
			{
				Config: testAccAuditStreamConfigurationSplunkConfig("https://splunk.example.com:8088/services/collector/event", testAccAuditStreamSplunkToken, "Splunk HTTP Event Collector", false) +
					testAccDataSourceAuditStreamConfigurationConfig(),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(dataSourceName, "id", schemas.AuditStreamConfigurationID),
					resource.TestCheckResourceAttrPair(dataSourceName, "active", resourceName, "active"),
					resource.TestCheckResourceAttrPair(dataSourceName, "description", resourceName, "description"),
					resource.TestCheckResourceAttrPair(dataSourceName, "splunk.endpoint", resourceName, "splunk.endpoint"),
					// The token is a credential Octopus never returns, so neither
					// does the data source.
					resource.TestCheckNoResourceAttr(dataSourceName, "splunk.event_collector_token"),
					// The configuration holds one destination, so the other two are
					// reported as absent.
					resource.TestCheckNoResourceAttr(dataSourceName, "open_telemetry"),
					resource.TestCheckNoResourceAttr(dataSourceName, "sumo_logic"),
				),
			},
			// An OpenTelemetry destination is reported with everything but its
			// secret, which includes the endpoint and the header values in the
			// unexpanded form Octopus holds them in.
			{
				Config: testAccAuditStreamConfigurationOpenTelemetryConfig("https://otel.example.com:4318/v1/logs?token="+schemas.AuditStreamOpenTelemetrySecretToken, schemas.AuditStreamOpenTelemetryProtocolGrpc, map[string]string{"Authorization": "Bearer " + schemas.AuditStreamOpenTelemetrySecretToken}, testAccAuditStreamOpenTelemetricSecret, "OpenTelemetry collector") +
					testAccDataSourceAuditStreamConfigurationConfig(),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrPair(dataSourceName, "open_telemetry.endpoint", resourceName, "open_telemetry.endpoint"),
					resource.TestCheckResourceAttrPair(dataSourceName, "open_telemetry.protocol", resourceName, "open_telemetry.protocol"),
					resource.TestCheckResourceAttrPair(dataSourceName, "open_telemetry.headers.Authorization", resourceName, "open_telemetry.headers.Authorization"),
					resource.TestCheckNoResourceAttr(dataSourceName, "open_telemetry.secret"),
					resource.TestCheckNoResourceAttr(dataSourceName, "splunk"),
				),
			},
		},
	})
}

func TestFlattenAuditStreamConfigurationDataSource(t *testing.T) {
	// A configuration with no destination at all is reported without one, and
	// without a description, and switched off.
	data := flattenAuditStreamConfigurationDataSource(&auditStreamConfiguration{})
	require.Equal(t, schemas.AuditStreamConfigurationID, data.ID.ValueString())
	require.False(t, data.Active.ValueBool())
	require.True(t, data.Description.IsNull())
	require.Nil(t, data.OpenTelemetry)
	require.Nil(t, data.Splunk)
	require.Nil(t, data.SumoLogic)

	// A Splunk destination is reported with its endpoint and without its token.
	data = flattenAuditStreamConfigurationDataSource(&auditStreamConfiguration{
		Active:      true,
		Description: auditStreamPointer("streamed audit events"),
		Stream: &auditStreamTarget{
			SplunkEndpoint:            auditStreamPointer("https://splunk.example.com:8088/services/collector/event"),
			SplunkEventCollectorToken: &auditStreamSecret{HasValue: true},
		},
	})
	require.True(t, data.Active.ValueBool())
	require.Equal(t, "streamed audit events", data.Description.ValueString())
	require.Equal(t, "https://splunk.example.com:8088/services/collector/event", data.Splunk.Endpoint.ValueString())
	require.Nil(t, data.OpenTelemetry)
	require.Nil(t, data.SumoLogic)

	// An OpenTelemetry destination is reported with the protocol and the headers
	// Octopus holds, and a destination with no header is reported without one.
	data = flattenAuditStreamConfigurationDataSource(&auditStreamConfiguration{
		Stream: &auditStreamTarget{
			OpenTelemetryEndpoint: auditStreamPointer("https://otel.example.com:4318/v1/logs?token=#{Secret}"),
			OpenTelemetryProtocol: auditStreamPointer(schemas.AuditStreamOpenTelemetryProtocolGrpc),
			OpenTelemetryHeaders:  map[string]string{"Authorization": "Bearer #{Secret}"},
			OpenTelemetrySecret:   &auditStreamSecret{HasValue: true},
		},
	})
	require.Equal(t, schemas.AuditStreamOpenTelemetryProtocolGrpc, data.OpenTelemetry.Protocol.ValueString())
	require.Equal(t, 1, len(data.OpenTelemetry.Headers.Elements()))
	require.Nil(t, data.Splunk)

	// The URL of a Sumo Logic source is a credential, so it is reported as held
	// without being reported at all.
	data = flattenAuditStreamConfigurationDataSource(&auditStreamConfiguration{
		Stream: &auditStreamTarget{
			SumoLogicEndpoint: &auditStreamSecret{HasValue: true},
		},
	})
	require.NotNil(t, data.SumoLogic)
	require.True(t, data.SumoLogic.Endpoint.IsNull())
	require.Nil(t, data.Splunk)
	require.Nil(t, data.OpenTelemetry)
}

// A configuration with no destination is reported as one that streams nothing,
// which is what an instance without a resource of this type looks like.
func TestAccDataSourceAuditStreamConfigurationWithoutDestination(t *testing.T) {
	parallelExclusive(t, "audit_stream_configuration")
	dataSourceName := "data.octopusdeploy_audit_stream_configuration.acceptance"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				PreConfig: func() {
					if err := clearAuditStreamConfiguration(octoClient); err != nil {
						t.Fatalf("unable to clear the audit stream configuration before reading it: %s", err)
					}
				},
				Config: testAccDataSourceAuditStreamConfigurationAloneConfig(),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(dataSourceName, "id", schemas.AuditStreamConfigurationID),
					resource.TestCheckResourceAttr(dataSourceName, "active", "false"),
					resource.TestCheckNoResourceAttr(dataSourceName, "description"),
					resource.TestCheckNoResourceAttr(dataSourceName, "open_telemetry"),
					resource.TestCheckNoResourceAttr(dataSourceName, "splunk"),
					resource.TestCheckNoResourceAttr(dataSourceName, "sumo_logic"),
				),
			},
		},
	})
}

func testAccDataSourceAuditStreamConfigurationConfig() string {
	return `
data "octopusdeploy_audit_stream_configuration" "acceptance" {
  depends_on = [octopusdeploy_audit_stream_configuration.acceptance]
}
`
}

func testAccDataSourceAuditStreamConfigurationAloneConfig() string {
	return `
data "octopusdeploy_audit_stream_configuration" "acceptance" {
}
`
}
