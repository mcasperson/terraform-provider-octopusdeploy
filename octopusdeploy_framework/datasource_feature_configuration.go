package octopusdeploy_framework

import (
	"context"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type featureConfigurationDataSource struct {
	*Config
}

var _ datasource.DataSource = &featureConfigurationDataSource{}
var _ datasource.DataSourceWithConfigure = &featureConfigurationDataSource{}

func NewFeatureConfigurationDataSource() datasource.DataSource {
	return &featureConfigurationDataSource{}
}

func (d *featureConfigurationDataSource) Metadata(_ context.Context, _ datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = util.GetTypeName(schemas.FeatureConfigurationDataSourceName)
}

func (d *featureConfigurationDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schemas.FeatureConfigurationSchema{}.GetDatasourceSchema()
}

func (d *featureConfigurationDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.Config = DataSourceConfiguration(req, resp)
}

// Read reports the one feature configuration the instance holds. Octopus answers
// with it whether or not anything has ever been written to it, so the features it
// reports are the ones the instance runs with, however they got there.
func (d *featureConfigurationDataSource) Read(ctx context.Context, _ datasource.ReadRequest, resp *datasource.ReadResponse) {
	util.DatasourceReading(ctx, schemas.FeatureConfigurationDataSourceName, struct{}{})

	configuration, err := getFeatureConfiguration(d.Client)
	if err != nil {
		resp.Diagnostics.AddError("unable to load feature configuration", err.Error())
		return
	}

	data := flattenFeatureConfigurationDataSource(configuration)

	util.DatasourceResultCount(ctx, schemas.FeatureConfigurationDataSourceName, 1)

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

// flattenFeatureConfigurationDataSource copies what Octopus reports of the
// configuration into the model of a data source.
func flattenFeatureConfigurationDataSource(configuration *featureConfiguration) schemas.FeatureConfigurationDataSourceModel {
	return schemas.FeatureConfigurationDataSourceModel{
		ID:                                       types.StringValue(schemas.FeatureConfigurationID),
		BuiltInWorkerEnabled:                     featureConfigurationBoolValueFromAPI(configuration.BuiltInWorkerEnabled),
		CommunityActionTemplatesEnabled:          featureConfigurationBoolValueFromAPI(configuration.CommunityActionTemplatesEnabled),
		CompositeDockerHubRegistryFeedEnabled:    featureConfigurationBoolValueFromAPI(configuration.CompositeDockerHubRegistryFeedEnabled),
		ConfigureFeedsWithLocalOrSmbPathsEnabled: featureConfigurationBoolValueFromAPI(configuration.ConfigureFeedsWithLocalOrSmbPathsEnabled),
		DefaultPowerShellEdition:                 featureConfigurationStringValueFromAPI(configuration.DefaultPowerShellEdition),
		ExperimentalUIFeatureEnabled:             featureConfigurationBoolValueFromAPI(configuration.ExperimentalUIFeatureEnabled),
		GitHubAppEnabled:                         featureConfigurationBoolValueFromAPI(configuration.GitHubAppEnabled),
		HelpSidebarEnabled:                       featureConfigurationBoolValueFromAPI(configuration.HelpSidebarEnabled),
		HelpSidebarSupportLink:                   featureConfigurationStringValueFromAPI(configuration.HelpSidebarSupportLink),
		HelpSidebarSupportLinkLabel:              featureConfigurationStringValueFromAPI(configuration.HelpSidebarSupportLinkLabel),
		KubernetesCloudTargetDiscoveryEnabled:    featureConfigurationBoolValueFromAPI(configuration.KubernetesCloudTargetDiscoveryEnabled),
		ProjectsPageOnboardingEnabled:            featureConfigurationBoolValueFromAPI(configuration.ProjectsPageOnboardingEnabled),
		WebhookTriggerEnabled:                    featureConfigurationBoolValueFromAPI(configuration.WebhookTriggerEnabled),
	}
}
