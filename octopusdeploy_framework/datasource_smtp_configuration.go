package octopusdeploy_framework

import (
	"context"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type smtpConfigurationDataSource struct {
	*Config
}

var _ datasource.DataSource = &smtpConfigurationDataSource{}
var _ datasource.DataSourceWithConfigure = &smtpConfigurationDataSource{}

func NewSmtpConfigurationDataSource() datasource.DataSource {
	return &smtpConfigurationDataSource{}
}

func (d *smtpConfigurationDataSource) Metadata(_ context.Context, _ datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = util.GetTypeName(schemas.SmtpConfigurationDataSourceName)
}

func (d *smtpConfigurationDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schemas.SmtpConfigurationSchema{}.GetDatasourceSchema()
}

func (d *smtpConfigurationDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.Config = DataSourceConfiguration(req, resp)
}

// Read reports the one SMTP configuration the instance holds. Octopus answers
// with it whether or not a mail server is configured for it, so a host of null
// is an instance that has no mail server rather than a missing document.
func (d *smtpConfigurationDataSource) Read(ctx context.Context, _ datasource.ReadRequest, resp *datasource.ReadResponse) {
	util.DatasourceReading(ctx, schemas.SmtpConfigurationDataSourceName, struct{}{})

	configuration, err := getSmtpConfiguration(d.Client)
	if err != nil {
		resp.Diagnostics.AddError("unable to load SMTP configuration", err.Error())
		return
	}

	data := schemas.SmtpConfigurationDataSourceModel{
		ID:            types.StringValue(configuration.ID),
		SMTPHost:      smtpStringValueFromAPI(configuration.SMTPHost),
		SMTPPort:      types.Int64Value(int64(configuration.SMTPPort)),
		SendEmailFrom: smtpStringValueFromAPI(configuration.SendEmailFrom),
		EnableSsl:     types.BoolValue(configuration.EnableSsl),
		Timeout:       smtpIntValueFromAPI(configuration.Timeout),
	}

	if configuration.Details != nil {
		data.Credentials = &schemas.SmtpCredentialsDataSourceModel{
			CredentialType:       types.StringValue(configuration.Details.CredentialType),
			Username:             smtpStringValueFromAPI(configuration.Details.SmtpLogin),
			GoogleAudience:       smtpStringValueFromAPI(configuration.Details.GoogleAudience),
			GoogleServiceAccount: smtpStringValueFromAPI(configuration.Details.GoogleServiceAccount),
			AzureAudience:        smtpStringValueFromAPI(configuration.Details.AzureAudience),
			AzureScopes:          smtpStringValueFromAPI(configuration.Details.AzureScopes),
			AzureClientID:        smtpStringValueFromAPI(configuration.Details.AzureClientID),
			AzureTenantID:        smtpStringValueFromAPI(configuration.Details.AzureTenantID),
		}
	}

	util.DatasourceResultCount(ctx, schemas.SmtpConfigurationDataSourceName, 1)

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
