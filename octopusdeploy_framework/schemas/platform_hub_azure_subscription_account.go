package schemas

import (
	"regexp"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	datasourceSchema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/path"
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
				Description("The name of this Azure Subscription account.").
				Validators(stringvalidator.LengthAtLeast(1)).
				Build(),
			"description": util.ResourceString().
				Optional().
				Computed().
				Default("").
				Description("The description of this Azure Subscription account.").
				Build(),
			"slug": util.ResourceString().
				Optional().
				Computed().
				PlanModifiers(stringplanmodifier.UseStateForUnknown()).
				Description("The slug of this Azure Subscription account, which Platform Hub templates use to refer to it. Octopus derives one from the name when none is given, and keeps it when the account is renamed.").
				Build(),
			"subscription_id": util.ResourceString().
				Required().
				Description("The Azure subscription ID, a GUID in the format `xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx`.").
				Validators(stringvalidator.RegexMatches(azureSubscriptionIDPattern, "must be a GUID in the format xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx")).
				Build(),
			"certificate": util.ResourceString().
				Required().
				Sensitive().
				Description("The management certificate, as a base64 encoded PFX file that includes the private key and has no password. Octopus never returns it. Unlike a space account, a Platform Hub account cannot be created without one: Octopus fails to generate a certificate for it.").
				Validators(stringvalidator.LengthAtLeast(1)).
				Build(),
			"certificate_thumbprint": util.ResourceString().
				Computed().
				Description("The thumbprint of the management certificate, which Octopus computes from the certificate.").
				Build(),
			"azure_environment": util.ResourceString().
				Optional().
				Computed().
				Default("").
				Description("The isolated Azure environment, such as `AzureChinaCloud`, `AzureGermanCloud` or `AzureUSGovernment`. Leave it unset for the public Azure cloud. When it is set, Octopus requires `management_endpoint` and `storage_endpoint_suffix` as well.").
				Validators(stringvalidator.AlsoRequires(path.MatchRoot("management_endpoint"), path.MatchRoot("storage_endpoint_suffix"))).
				Build(),
			"management_endpoint": util.ResourceString().
				Optional().
				Computed().
				Default("").
				Description("The service management endpoint base URI of the isolated Azure environment.").
				Build(),
			"storage_endpoint_suffix": util.ResourceString().
				Optional().
				Computed().
				Default("").
				Description("The storage endpoint suffix of the isolated Azure environment.").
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
