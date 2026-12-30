package schemas

import (
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	datasourceSchema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const (
	PlatformHubAzureOidcAccountResourceName   = "platform_hub_azure_oidc_account"
	PlatformHubAzureOidcAccountDatasourceName = "platform_hub_azure_oidc_accounts"
)

type PlatformHubAzureOidcAccountSchema struct{}

var _ EntitySchema = PlatformHubAzureOidcAccountSchema{}

type PlatformHubAzureOidcAccountModel struct {
	Name                       types.String `tfsdk:"name"`
	Description                types.String `tfsdk:"description"`
	SubscriptionID             types.String `tfsdk:"subscription_id"`
	ApplicationID              types.String `tfsdk:"application_id"`
	TenantID                   types.String `tfsdk:"tenant_id"`
	ExecutionSubjectKeys       types.Set    `tfsdk:"execution_subject_keys"`
	HealthSubjectKeys          types.Set    `tfsdk:"health_subject_keys"`
	AccountTestSubjectKeys     types.Set    `tfsdk:"account_test_subject_keys"`
	Audience                   types.String `tfsdk:"audience"`
	AzureEnvironment           types.String `tfsdk:"azure_environment"`
	AuthenticationEndpoint     types.String `tfsdk:"authentication_endpoint"`
	ResourceManagementEndpoint types.String `tfsdk:"resource_management_endpoint"`

	ResourceModel
}

func (a PlatformHubAzureOidcAccountSchema) GetResourceSchema() resourceSchema.Schema {
	return resourceSchema.Schema{
		Description: "Manages a Platform Hub Azure OpenID Connect account in Octopus Deploy. Platform Hub accounts belong to the whole Octopus instance rather than to a space: the name is unique across every space, ignoring case, and the account is the same whichever space the provider is configured for. " +
			"Octopus requires the subscription id, the application id and the tenant id to be GUIDs, and it requires both endpoints whenever an Azure environment is named. " +
			"Octopus trims the surrounding white space from the name, the description, the three ids, the audience, the environment and the two endpoints as it stores them and answers the trimmed value, and stores a text that is a date and time in another form, so the provider refuses such values while planning. " +
			"Octopus stores custom claims with the account, which this resource does not manage; it keeps the custom claims Octopus holds when it updates the account.",
		Attributes: map[string]resourceSchema.Attribute{
			"id": GetIdResourceSchema(),
			"name": util.ResourceString().
				Required().
				Description("The name of this Platform Hub Azure OpenID Connect account. It must be unique across the whole Octopus instance, ignoring case - Platform Hub accounts are not scoped to a space - and a second account with the same name is refused with `This account name has already been used. Please choose a different name.` " +
					"It cannot be blank or `all` in any case, and is limited to 200 characters counted in UTF-16 code units. Octopus removes surrounding white space from it, and stores a text that is a date and time in another form, so such values are refused here.").
				Validators(platformHubAzureOIDCAccountNameValidator{}).
				Build(),
			"description": util.ResourceString().
				Optional().
				Computed().
				Default("").
				Description("A user-friendly description of this Platform Hub Azure OpenID Connect account. Octopus removes surrounding white space from it and refuses more than 10240 characters counted in UTF-16 code units, and stores a text that is a date and time in another form, so such values are refused here. Leaving it out resets the description Octopus holds.").
				Validators(platformHubAzureOIDCAccountDescriptionValidator{}).
				Build(),
			"subscription_id": util.ResourceString().
				Required().
				Description("The Azure subscription id. It must be a GUID in the format `xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx`; Octopus refuses any other value. Octopus removes surrounding white space from it as it stores it, so a padded value is refused here.").
				Validators(platformHubAzureOIDCSubscriptionIDValidator).
				Build(),
			"application_id": util.ResourceString().
				Required().
				Description("The Azure application id (client ID). It must be a GUID in the format `xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx`; Octopus refuses any other value. Octopus removes surrounding white space from it as it stores it, so a padded value is refused here.").
				Validators(platformHubAzureOIDCApplicationIDValidator).
				Build(),
			"tenant_id": util.ResourceString().
				Required().
				Description("The Azure tenant id. It must be a GUID in the format `xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx`; Octopus refuses any other value. Octopus removes surrounding white space from it as it stores it, so a padded value is refused here.").
				Validators(platformHubAzureOIDCTenantIDValidator).
				Build(),
			"execution_subject_keys": util.ResourceSet(types.StringType).
				Optional().
				Validators(noNullElementsValidator{}, newPlatformHubSubjectKeyValidator("execution_subject_keys", platformHubOIDCExecutionSubjectKeys, "`space`, `project`, `environment` and `tenant`")).
				Description("Keys to include in the subject of the token for a deployment or runbook run. Valid keys are `space`, `project`, `project-group`, `environment`, `tenant`, `account`, `runbook` and `type`. Octopus leaves out `tenant` without a tenant and `runbook` for a deployment. Octopus stores any other key, also one in upper case, and leaves it out of the subject, so the plan warns about it. Without a recognised key it uses `space`, `project`, `environment` and `tenant`. The order is not significant.").
				Build(),
			"health_subject_keys": util.ResourceSet(types.StringType).
				Optional().
				Validators(noNullElementsValidator{}, newPlatformHubSubjectKeyValidator("health_subject_keys", platformHubOIDCHealthSubjectKeys, "`space`, `account` and `target`")).
				Description("Keys to include in the subject of the token for a health check. Valid keys are `space`, `account`, `target` and `type`. Octopus leaves out `target` while it discovers targets in the cloud. Octopus stores any other key, also one in upper case, and leaves it out of the subject, so the plan warns about it. Without a recognised key it uses `space`, `account` and `target`. The order is not significant.").
				Build(),
			"account_test_subject_keys": util.ResourceSet(types.StringType).
				Optional().
				Validators(noNullElementsValidator{}, newPlatformHubSubjectKeyValidator("account_test_subject_keys", platformHubOIDCAccountTestKeys, "`space` and `account`")).
				Description("Keys to include in the subject of the token for an account test. Valid keys are `space`, `account` and `type`. Octopus stores any other key, also one in upper case, and leaves it out of the subject, so the plan warns about it. Without a recognised key it uses `space` and `account`. The order is not significant.").
				Build(),
			"audience": util.ResourceString().
				Optional().
				Computed().
				Default("api://AzureADTokenExchange").
				Description("The audience of the token, which must be equal to the audience of the federated credential in Azure. Octopus answers `api://AzureADTokenExchange` whenever the account stores none, which is why omitting the attribute writes that default; Microsoft uses `api://AzureADTokenExchangeUSGov` for Azure US Government and `api://AzureADTokenExchangeChina` for Azure China. Octopus removes surrounding white space from it, and stores a text that is a date and time in another form, so such values are refused here, and a blank value is refused as well - leave the attribute out to use the default.").
				Validators(azureOIDCAudienceValidator).
				Build(),
			"azure_environment": util.ResourceString().
				Optional().
				Description("The Azure environment the account is isolated to: `AzureCloud`, `AzureChinaCloud`, `AzureGermanCloud` or `AzureUSGovernment`. Naming one makes Octopus keep the account as an isolated environment and refuse it without both endpoints, which the server answers with `Active Directory Endpoint Base Uri can't be empty if an isolated Azure Environment was selected` and its twin. Octopus does not check the name, but the plan refuses a blank value, one with surrounding white space, and one that is a date and time. Leave the attribute out to let Octopus use the Azure Cloud endpoints; removing it from the configuration clears the environment Octopus holds.").
				Validators(azureOIDCAzureEnvironmentValidator).
				Build(),
			"authentication_endpoint": util.ResourceString().
				Optional().
				Description("The Active Directory endpoint base URI, such as `https://login.microsoftonline.com/`. Octopus appends the tenant id to it and sends the token to whatever host it names, so a change of it must show in the plan. Octopus removes surrounding white space from it, and stores a text that is a date and time in another form, so such values are refused here, and a blank value is refused as well - leave the attribute out to let Octopus use the default endpoint of the environment.").
				Validators(azureOIDCAuthenticationEndpointValidator).
				Build(),
			"resource_management_endpoint": util.ResourceString().
				Optional().
				Description("The Azure Resource Management endpoint base URI, such as `https://management.azure.com/`. Octopus uses the default endpoint of the environment when the account stores none. Octopus removes surrounding white space from it, and stores a text that is a date and time in another form, so such values are refused here, and a blank value is refused as well - leave the attribute out to let Octopus use the default endpoint of the environment.").
				Validators(azureOIDCResourceManagementEndpointValidator).
				Build(),
		},
	}
}

func (a PlatformHubAzureOidcAccountSchema) GetDatasourceSchema() datasourceSchema.Schema {
	return datasourceSchema.Schema{
		Description: "Use this data source to retrieve information about Platform Hub Azure OpenID Connect accounts in Octopus Deploy.",
		Attributes: map[string]datasourceSchema.Attribute{
			"id":   util.DataSourceString().Computed().Description("The unique ID for this resource.").Build(),
			"name": util.DataSourceString().Optional().Description("The name of the Azure OpenID Connect account to filter by.").Build(),
			"skip": util.DataSourceInt64().Optional().Description("The number of records to skip.").Build(),
			"take": util.DataSourceInt64().Optional().Description("The number of records to take.").Build(),
			"azure_oidc_accounts": datasourceSchema.ListNestedAttribute{
				Computed:    true,
				Optional:    false,
				Description: "Provides information about existing Platform Hub Azure OpenID Connect accounts.",
				NestedObject: datasourceSchema.NestedAttributeObject{
					Attributes: GetPlatformHubAzureOidcAccountDatasourceAttributes(),
				},
			},
		},
	}
}

func GetPlatformHubAzureOidcAccountDatasourceAttributes() map[string]datasourceSchema.Attribute {
	return map[string]datasourceSchema.Attribute{
		"id":                           util.DataSourceString().Computed().Description("The unique ID for this resource.").Build(),
		"name":                         util.DataSourceString().Computed().Description("The name of this Azure OpenID Connect account.").Build(),
		"description":                  util.DataSourceString().Computed().Description("The description of this Azure OpenID Connect account.").Build(),
		"subscription_id":              util.DataSourceString().Computed().Description("The Azure subscription ID.").Build(),
		"application_id":               util.DataSourceString().Computed().Description("The Azure application ID (client ID).").Build(),
		"tenant_id":                    util.DataSourceString().Computed().Description("The Azure tenant ID.").Build(),
		"execution_subject_keys":       util.DataSourceSet(types.StringType).Computed().Description("Keys to include in a deployment or runbook.").Build(),
		"health_subject_keys":          util.DataSourceSet(types.StringType).Computed().Description("Keys to include in a health check.").Build(),
		"account_test_subject_keys":    util.DataSourceSet(types.StringType).Computed().Description("Keys to include in an account test.").Build(),
		"audience":                     util.DataSourceString().Computed().Description("The audience for the Azure OIDC account.").Build(),
		"azure_environment":            util.DataSourceString().Computed().Description("The Azure environment.").Build(),
		"authentication_endpoint":      util.DataSourceString().Computed().Description("The Active Directory endpoint base URI.").Build(),
		"resource_management_endpoint": util.DataSourceString().Computed().Description("The Azure Resource Management endpoint base URI.").Build(),
	}
}
