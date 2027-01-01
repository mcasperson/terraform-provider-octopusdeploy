package schemas

import (
	"regexp"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	datasourceSchema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const PlatformHubAzureSubscriptionAccountResourceDescription = "Platform Hub Azure Subscription account"

const (
	PlatformHubAzureSubscriptionAccountResourceName   = "platform_hub_azure_subscription_account"
	PlatformHubAzureSubscriptionAccountDataSourceName = "platform_hub_azure_subscription_accounts"
)

// PlatformHubAzureSubscriptionAccountType is the AccountType Octopus uses for an
// Azure management certificate account (AccountTypes.AzureSubscriptionAccountType
// in Octopus.Server.Extensibility.Sashimi.Azure).
const PlatformHubAzureSubscriptionAccountType = "AzureSubscription"

// azureSubscriptionIDPattern is the format Octopus requires of a subscription ID,
// which it reports as "Subscription ID should be a GUID in the format
// 'xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx'."
var azureSubscriptionIDPattern = regexp.MustCompile(`(?i)^[A-F0-9]{8}(?:-[A-F0-9]{4}){3}-[A-F0-9]{12}$`)

type PlatformHubAzureSubscriptionAccountModel struct {
	Name                  types.String `tfsdk:"name"`
	Description           types.String `tfsdk:"description"`
	Slug                  types.String `tfsdk:"slug"`
	SubscriptionID        types.String `tfsdk:"subscription_id"`
	Certificate           types.String `tfsdk:"certificate"`
	CertificateThumbprint types.String `tfsdk:"certificate_thumbprint"`
	AzureEnvironment      types.String `tfsdk:"azure_environment"`
	ManagementEndpoint    types.String `tfsdk:"management_endpoint"`
	StorageEndpointSuffix types.String `tfsdk:"storage_endpoint_suffix"`

	ResourceModel
}

type PlatformHubAzureSubscriptionAccountsDataSourceModel struct {
	ID          types.String `tfsdk:"id"`
	IDs         types.List   `tfsdk:"ids"`
	Name        types.String `tfsdk:"name"`
	PartialName types.String `tfsdk:"partial_name"`
	Skip        types.Int64  `tfsdk:"skip"`
	Take        types.Int64  `tfsdk:"take"`
	Accounts    types.List   `tfsdk:"platform_hub_azure_subscription_accounts"`
}

type PlatformHubAzureSubscriptionAccountSchema struct{}

var _ EntitySchema = PlatformHubAzureSubscriptionAccountSchema{}

func (s PlatformHubAzureSubscriptionAccountSchema) GetResourceSchema() resourceSchema.Schema {
	return resourceSchema.Schema{
		Description: "Manages a " + PlatformHubAzureSubscriptionAccountResourceDescription + " in Octopus Deploy. The account authenticates to Azure with a management certificate. Platform Hub accounts belong to the whole Octopus instance rather than to a space, so they have no environment or tenant scoping.",
		Attributes: map[string]resourceSchema.Attribute{
			"id": GetIdResourceSchema(),
			"name": util.ResourceString().
				Required().
				Description("The name of this Azure Subscription account. It must be unique across the whole Octopus instance, ignoring case - Platform Hub accounts are not scoped to a space - and a second account with the same name is refused with `This account name has already been used. Please choose a different name.` " +
					"It cannot be blank or `all` in any case, and is limited to 200 characters counted in UTF-16 code units. Octopus removes surrounding white space from it, and stores a text that is a date and time in another form, so such values are refused here.").
				Validators(platformHubAzureSubscriptionAccountNameValidator{}).
				Build(),
			"description": util.ResourceString().
				Optional().
				Computed().
				Default("").
				Description("The description of this Azure Subscription account. Octopus removes surrounding white space from it and refuses more than 10240 characters counted in UTF-16 code units, and stores a text that is a date and time in another form, so such values are refused here. Leaving it out resets the description Octopus holds.").
				Validators(platformHubAzureSubscriptionAccountDescriptionValidator{}).
				Build(),
			"slug": util.ResourceString().
				Optional().
				Computed().
				PlanModifiers(stringplanmodifier.UseNonNullStateForUnknown()).
				Description("The slug of this Azure Subscription account, which Platform Hub templates use to refer to it. Octopus derives one from the name when none is given, and keeps it when the account is renamed. A configured slug must contain only lower-case letters, numbers and dashes between them; slugs are unique across the whole instance.").
				Validators(platformHubAzureSubscriptionAccountSlugValidator{}).
				Build(),
			"subscription_id": util.ResourceString().
				Required().
				Description("The Azure subscription ID. It must be a GUID in the format `xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx`; Octopus refuses any other value. Octopus removes surrounding white space from it as it stores it, so a padded value is refused here.").
				Validators(platformHubAzureSubscriptionAccountSubscriptionIDValidator{}).
				Build(),
			"certificate": util.ResourceString().
				Required().
				Sensitive().
				Description("The management certificate, as a base64 encoded PFX file that includes the private key and has no password. Octopus never returns it. Unlike a space account, a Platform Hub account cannot be created without one: Octopus fails to generate a certificate for it, and the create answers a NullReferenceException for a blank certificate, a 500 for a value that is not base64, a 400 for a PFX without a private key and a 500 for a password-protected PFX, so all of those are refused here. Line breaks inside the base64 are allowed - Octopus ignores white space.").
				Validators(platformHubAzureSubscriptionAccountCertificateValidator{}).
				Build(),
			"certificate_thumbprint": util.ResourceString().
				Computed().
				Description("The thumbprint of the management certificate, which Octopus computes from the certificate.").
				Build(),
			"azure_environment": util.ResourceString().
				Optional().
				Computed().
				Default("").
				Description("The isolated Azure environment, such as `AzureChinaCloud`, `AzureGermanCloud` or `AzureUSGovernment`. Leave it unset or blank for the public Azure cloud. When a named environment is set, Octopus requires `management_endpoint` and `storage_endpoint_suffix` to be set to a non-blank value as well, and refuses the account with a 400 when either is blank; both are refused here while planning. Octopus removes surrounding white space from the value and stores a text that is a date and time in another form, so such values are refused here.").
				Validators(platformHubAzureSubscriptionAccountEnvironmentEndpointsValidator{}, platformHubAzureSubscriptionAccountAzureEnvironmentValidator).
				Build(),
			"management_endpoint": util.ResourceString().
				Optional().
				Computed().
				Default("").
				Description("The service management endpoint base URI of the isolated Azure environment. Octopus removes surrounding white space from it and stores a text that is a date and time in another form, so such values are refused here.").
				Validators(platformHubAzureSubscriptionAccountManagementEndpointValidator).
				Build(),
			"storage_endpoint_suffix": util.ResourceString().
				Optional().
				Computed().
				Default("").
				Description("The storage endpoint suffix of the isolated Azure environment. Octopus removes surrounding white space from it and stores a text that is a date and time in another form, so such values are refused here.").
				Validators(platformHubAzureSubscriptionAccountStorageSuffixValidator).
				Build(),
		},
	}
}

func (s PlatformHubAzureSubscriptionAccountSchema) GetDatasourceSchema() datasourceSchema.Schema {
	return datasourceSchema.Schema{
		Description: "Provides information about existing " + PlatformHubAzureSubscriptionAccountResourceDescription + "s.",
		Attributes: map[string]datasourceSchema.Attribute{
			"id":  GetIdDatasourceSchema(true),
			"ids": GetQueryIDsDatasourceSchema(),
			"name": datasourceSchema.StringAttribute{
				Description: "A filter to search by the whole name of an account, matched exactly as Octopus stores it.",
				Optional:    true,
			},
			"partial_name": datasourceSchema.StringAttribute{
				Description: "A filter to search by part of the name of an account, matched without regard to case.",
				Optional:    true,
			},
			"skip": GetQuerySkipDatasourceSchema(),
			"take": GetQueryTakeDatasourceSchema(),
			"platform_hub_azure_subscription_accounts": datasourceSchema.ListNestedAttribute{
				Description: "Provides information about existing " + PlatformHubAzureSubscriptionAccountResourceDescription + "s. The management certificate is never returned.",
				Computed:    true,
				NestedObject: datasourceSchema.NestedAttributeObject{
					Attributes: map[string]datasourceSchema.Attribute{
						"id":                      util.DataSourceString().Computed().Description("The unique ID for this resource.").Build(),
						"name":                    util.DataSourceString().Computed().Description("The name of this Azure Subscription account.").Build(),
						"description":             util.DataSourceString().Computed().Description("The description of this Azure Subscription account.").Build(),
						"slug":                    util.DataSourceString().Computed().Description("The slug of this Azure Subscription account.").Build(),
						"subscription_id":         util.DataSourceString().Computed().Description("The Azure subscription ID.").Build(),
						"certificate_thumbprint":  util.DataSourceString().Computed().Description("The thumbprint of the management certificate.").Build(),
						"azure_environment":       util.DataSourceString().Computed().Description("The isolated Azure environment, or an empty string for the public Azure cloud.").Build(),
						"management_endpoint":     util.DataSourceString().Computed().Description("The service management endpoint base URI of the isolated Azure environment.").Build(),
						"storage_endpoint_suffix": util.DataSourceString().Computed().Description("The storage endpoint suffix of the isolated Azure environment.").Build(),
					},
				},
			},
		},
	}
}

// PlatformHubAzureSubscriptionAccountObjectType is the attribute type of one
// element of the list the data source returns.
func PlatformHubAzureSubscriptionAccountObjectType() map[string]attr.Type {
	return map[string]attr.Type{
		"id":                      types.StringType,
		"name":                    types.StringType,
		"description":             types.StringType,
		"slug":                    types.StringType,
		"subscription_id":         types.StringType,
		"certificate_thumbprint":  types.StringType,
		"azure_environment":       types.StringType,
		"management_endpoint":     types.StringType,
		"storage_endpoint_suffix": types.StringType,
	}
}
