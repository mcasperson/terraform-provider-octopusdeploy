package octopusdeploy_framework

import (
	"context"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type auditStreamConfigurationDataSource struct {
	*Config
}

var _ datasource.DataSource = &auditStreamConfigurationDataSource{}
var _ datasource.DataSourceWithConfigure = &auditStreamConfigurationDataSource{}

func NewAuditStreamConfigurationDataSource() datasource.DataSource {
	return &auditStreamConfigurationDataSource{}
}

func (d *auditStreamConfigurationDataSource) Metadata(_ context.Context, _ datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = util.GetTypeName(schemas.AuditStreamConfigurationDataSourceName)
}

func (d *auditStreamConfigurationDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schemas.AuditStreamConfigurationSchema{}.GetDatasourceSchema()
}

func (d *auditStreamConfigurationDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.Config = DataSourceConfiguration(req, resp)
}

// Read reports the one audit stream configuration the instance holds. Octopus
// answers with it whether or not a destination is configured for it, so a
// configuration whose destination blocks are all null is an instance that streams
// its audit events nowhere.
func (d *auditStreamConfigurationDataSource) Read(ctx context.Context, _ datasource.ReadRequest, resp *datasource.ReadResponse) {
	util.DatasourceReading(ctx, schemas.AuditStreamConfigurationDataSourceName, struct{}{})

	configuration, err := getAuditStreamConfiguration(d.Client)
	if err != nil {
		resp.Diagnostics.AddError("unable to load audit stream configuration", err.Error())
		return
	}

	data := flattenAuditStreamConfigurationDataSource(configuration)

	util.DatasourceResultCount(ctx, schemas.AuditStreamConfigurationDataSourceName, 1)

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

// flattenAuditStreamConfigurationDataSource copies what Octopus reports of the
// configuration into the model of a data source, leaving out the credentials it
// never reports.
func flattenAuditStreamConfigurationDataSource(configuration *auditStreamConfiguration) schemas.AuditStreamConfigurationDataSourceModel {
	data := schemas.AuditStreamConfigurationDataSourceModel{
		ID:          types.StringValue(schemas.AuditStreamConfigurationID),
		Active:      types.BoolValue(configuration.Active),
		Description: auditStreamStringValueFromAPI(configuration.Description),
	}

	if configuration.Stream == nil {
		return data
	}

	switch {
	case configuration.Stream.OpenTelemetryEndpoint != nil:
		data.OpenTelemetry = &schemas.OpenTelemetryStreamDataSourceModel{
			Endpoint: types.StringValue(*configuration.Stream.OpenTelemetryEndpoint),
			Protocol: auditStreamStringValueFromAPI(configuration.Stream.OpenTelemetryProtocol),
			Headers:  auditStreamHeadersFromAPI(configuration.Stream.OpenTelemetryHeaders),
		}

	case configuration.Stream.SplunkEndpoint != nil:
		data.Splunk = &schemas.SplunkStreamDataSourceModel{
			Endpoint: types.StringValue(*configuration.Stream.SplunkEndpoint),
		}

	case configuration.Stream.SumoLogicEndpoint != nil:
		// The URL of a Sumo Logic source is a credential, so Octopus reports that
		// a configuration holds one without reporting what it is.
		data.SumoLogic = &schemas.SumoLogicStreamDataSourceModel{
			Endpoint: types.StringNull(),
		}
	}

	return data
}
