package schemas

import (
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	datasourceSchema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const (
	PlatformHubAzureServicePrincipalAccountResourceName   = "platform_hub_azure_service_principal_account"
	PlatformHubAzureServicePrincipalAccountDatasourceName = "platform_hub_azure_service_principal_accounts"
)

type PlatformHubAzureServicePrincipalAccountSchema struct{}

var _ EntitySchema = PlatformHubAzureServicePrincipalAccountSchema{}

type PlatformHubAzureServicePrincipalAccountModel struct {
	Name                       types.String `tfsdk:"name"`
	Description                types.String `tfsdk:"description"`
	SubscriptionID             types.String `tfsdk:"subscription_id"`
	TenantID                   types.String `tfsdk:"tenant_id"`
	ApplicationID              types.String `tfsdk:"application_id"`
	Password                   types.String `tfsdk:"password"`
	AzureEnvironment           types.String `tfsdk:"azure_environment"`
	AuthenticationEndpoint     types.String `tfsdk:"authentication_endpoint"`
	ResourceManagementEndpoint types.String `tfsdk:"resource_management_endpoint"`

	ResourceModel
}

func (a PlatformHubAzureServicePrincipalAccountSchema) GetResourceSchema() resourceSchema.Schema {
	return resourceSchema.Schema{
		Description: "Manages a Platform Hub Azure Service Principal account in Octopus Deploy. Platform Hub accounts belong to the whole Octopus instance rather than to a space: the name is unique across every space, ignoring case, and the account is the same whichever space the provider is configured for. " +
			"Octopus requires the subscription id, the application id and the tenant id to be GUIDs, and it requires both endpoints whenever an Azure environment is named. " +
			"Octopus trims the surrounding white space from the name, the description, the three ids, the environment and the two endpoints as it stores them and answers the trimmed value, and stores a text that is a date and time in another form, so the provider refuses such values while planning. " +
			"The password is required on every write and Octopus never returns it, so a password changed in Octopus out of band is invisible to the plan; the provider stores the password exactly as it is written, without trimming it.",
		Attributes: map[string]resourceSchema.Attribute{
			"id": GetIdResourceSchema(),
			"name": util.ResourceString().
				Required().
				Description("The name of this Platform Hub Azure Service Principal account. It must be unique across the whole Octopus instance, ignoring case - Platform Hub accounts are not scoped to a space - and a second account with the same name is refused with `This account name has already been used. Please choose a different name.` " +
					"It cannot be blank or `all` in any case, and is limited to 200 characters counted in UTF-16 code units. Octopus removes surrounding white space from it, and stores a text that is a date and time in another form, so such values are refused here.").
				Validators(platformHubAzureServicePrincipalAccountNameValidator{}).
				Build(),
			"description": util.ResourceString().
				Optional().
				Computed().
				Default("").
				Description("A user-friendly description of this Platform Hub Azure Service Principal account. Octopus removes surrounding white space from it and refuses more than 10240 characters counted in UTF-16 code units, and stores a text that is a date and time in another form, so such values are refused here. Leaving it out resets the description Octopus holds.").
				Validators(platformHubAzureServicePrincipalAccountDescriptionValidator{}).
				Build(),
			"subscription_id": util.ResourceString().
				Required().
				Description("The Azure subscription id. It must be a GUID in the format `xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx`; Octopus refuses any other value. Octopus removes surrounding white space from it as it stores it, so a padded value is refused here.").
				Validators(platformHubAzureServicePrincipalSubscriptionIDValidator).
				Build(),
			"tenant_id": util.ResourceString().
				Required().
				Description("The Azure tenant id. It must be a GUID in the format `xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx`; Octopus refuses any other value. Octopus removes surrounding white space from it as it stores it, so a padded value is refused here.").
				Validators(platformHubAzureServicePrincipalTenantIDValidator).
				Build(),
			"application_id": util.ResourceString().
				Required().
				Description("The Azure application id (client ID). It must be a GUID in the format `xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx`; Octopus refuses any other value. Octopus removes surrounding white space from it as it stores it, so a padded value is refused here.").
				Validators(platformHubAzureServicePrincipalApplicationIDValidator).
				Build(),
			"password": util.ResourceString().
				Required().
				Sensitive().
				Description("The password (client secret) of the Azure service principal. Octopus requires a password on every write and accepts a blank one, which makes every Azure sign-in with the account fail, so a blank password is refused here; a password with surrounding white space is warned about, because Octopus stores it exactly as written and a line break at the end - as `file()` returns it - makes the credential useless. " +
					"Octopus stores a text that is a date and time in another form, which is refused here. Octopus never returns the password, so a password changed in Octopus out of band is invisible to the plan, and an import cannot read it.").
				Validators(platformHubAzureServicePrincipalPasswordValidator{}).
				Build(),
			"azure_environment": util.ResourceString().
				Optional().
				Description("The Azure environment the account is isolated to: `AzureCloud`, `AzureChinaCloud`, `AzureGermanCloud` or `AzureUSGovernment`. Naming one makes Octopus keep the account as an isolated environment and refuse it without both endpoints, which the server answers with `Active Directory Endpoint Base Uri can't be empty if an isolated Azure Environment was selected` and its twin. Octopus does not check the name, but the plan refuses a blank value, one with surrounding white space, and one that is a date and time. Leave the attribute out to let Octopus use the Azure Cloud endpoints; removing it from the configuration clears the environment Octopus holds.").
				Validators(azureServicePrincipalAzureEnvironmentValidator).
				Build(),
			"authentication_endpoint": util.ResourceString().
				Optional().
				Description("The Active Directory endpoint base URI, such as `https://login.microsoftonline.com/`. Octopus appends the tenant id to it and sends the token to whatever host it names, so a change of it must show in the plan. Octopus removes surrounding white space from it, and stores a text that is a date and time in another form, so such values are refused here, and a blank value is refused as well - leave the attribute out to let Octopus use the default endpoint of the environment.").
				Validators(azureServicePrincipalAuthenticationEndpointValidator).
				Build(),
			"resource_management_endpoint": util.ResourceString().
				Optional().
				Description("The Azure Resource Management endpoint base URI, such as `https://management.azure.com/`. Octopus uses the default endpoint of the environment when the account stores none. Octopus removes surrounding white space from it, and stores a text that is a date and time in another form, so such values are refused here, and a blank value is refused as well - leave the attribute out to let Octopus use the default endpoint of the environment.").
				Validators(azureServicePrincipalResourceManagementEndpointValidator).
				Build(),
		},
	}
}

func (a PlatformHubAzureServicePrincipalAccountSchema) GetDatasourceSchema() datasourceSchema.Schema {
	return datasourceSchema.Schema{
		Description: "Use this data source to retrieve information about Platform Hub Azure Service Principal accounts in Octopus Deploy.",
		Attributes: map[string]datasourceSchema.Attribute{
			"id":   util.DataSourceString().Computed().Description("The unique ID for this resource.").Build(),
			"name": util.DataSourceString().Optional().Description("The name of the Azure Service Principal account to filter by.").Build(),
			"skip": util.DataSourceInt64().Optional().Description("The number of records to skip.").Build(),
			"take": util.DataSourceInt64().Optional().Description("The number of records to take.").Build(),
			"azure_service_principal_accounts": datasourceSchema.ListNestedAttribute{
				Computed:    true,
				Optional:    false,
				Description: "Provides information about existing Platform Hub Azure Service Principal accounts.",
				NestedObject: datasourceSchema.NestedAttributeObject{
					Attributes: GetPlatformHubAzureServicePrincipalAccountDatasourceAttributes(),
				},
			},
		},
	}
}

func GetPlatformHubAzureServicePrincipalAccountDatasourceAttributes() map[string]datasourceSchema.Attribute {
	return map[string]datasourceSchema.Attribute{
		"id":                           util.DataSourceString().Computed().Description("The unique ID for this resource.").Build(),
		"name":                         util.DataSourceString().Computed().Description("The name of this Azure Service Principal account.").Build(),
		"description":                  util.DataSourceString().Computed().Description("The description of this Azure Service Principal account.").Build(),
		"subscription_id":              util.DataSourceString().Computed().Description("The Azure subscription ID.").Build(),
		"tenant_id":                    util.DataSourceString().Computed().Description("The Azure tenant ID.").Build(),
		"application_id":               util.DataSourceString().Computed().Description("The Azure application ID (client ID).").Build(),
		"azure_environment":            util.DataSourceString().Computed().Description("The Azure environment.").Build(),
		"authentication_endpoint":      util.DataSourceString().Computed().Description("The Active Directory endpoint base URI.").Build(),
		"resource_management_endpoint": util.DataSourceString().Computed().Description("The Azure Resource Management endpoint base URI.").Build(),
	}
}
