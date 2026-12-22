package schemas

import (
	"fmt"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/mapvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	datasourceSchema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const PlatformHubGcpOpenIDConnectAccountResourceDescription = "Platform Hub GCP OpenID Connect account"

const (
	PlatformHubGcpOpenIDConnectAccountResourceName   = "platform_hub_gcp_openid_connect_account"
	PlatformHubGcpOpenIDConnectAccountDataSourceName = "platform_hub_gcp_openid_connect_accounts"
)

// The account type, token lifetime bounds and custom claim rules are the ones the
// space level account uses: Platform Hub accounts are validated by the same
// account type providers (PlatformHubAccountValidator in Octopus.Core).

type PlatformHubGcpOpenIDConnectAccountModel struct {
	Name                   types.String `tfsdk:"name"`
	Description            types.String `tfsdk:"description"`
	Slug                   types.String `tfsdk:"slug"`
	Audience               types.String `tfsdk:"audience"`
	TokenLifetimeSeconds   types.Int64  `tfsdk:"token_lifetime_seconds"`
	ExecutionSubjectKeys   types.List   `tfsdk:"execution_subject_keys"`
	HealthSubjectKeys      types.List   `tfsdk:"health_subject_keys"`
	AccountTestSubjectKeys types.List   `tfsdk:"account_test_subject_keys"`
	CustomClaims           types.Map    `tfsdk:"custom_claims"`

	ResourceModel
}

type PlatformHubGcpOpenIDConnectAccountsDataSourceModel struct {
	ID          types.String `tfsdk:"id"`
	IDs         types.List   `tfsdk:"ids"`
	Name        types.String `tfsdk:"name"`
	PartialName types.String `tfsdk:"partial_name"`
	Skip        types.Int64  `tfsdk:"skip"`
	Take        types.Int64  `tfsdk:"take"`
	Accounts    types.List   `tfsdk:"platform_hub_gcp_openid_connect_accounts"`
}

type PlatformHubGcpOpenIDConnectAccountSchema struct{}

var _ EntitySchema = PlatformHubGcpOpenIDConnectAccountSchema{}

const subjectKeysDescriptionSuffix = " Octopus accepts any value; the claims it normally uses are `space`, `environment`, `project`, `tenant`, `account` and `type`."

func (s PlatformHubGcpOpenIDConnectAccountSchema) GetResourceSchema() resourceSchema.Schema {
	return resourceSchema.Schema{
		Description: "Manages a " + PlatformHubGcpOpenIDConnectAccountResourceDescription + " in Octopus Deploy. Octopus mints an OpenID Connect token that Google Cloud exchanges for an access token, so no Google Cloud key is stored. Platform Hub accounts belong to the whole Octopus instance rather than to a space, so they have no environment or tenant scoping.",
		Attributes: map[string]resourceSchema.Attribute{
			"id": GetIdResourceSchema(),
			"name": util.ResourceString().
				Required().
				Description("The name of this GCP OpenID Connect account.").
				Validators(stringvalidator.LengthAtLeast(1)).
				Build(),
			"description": util.ResourceString().
				Optional().
				Computed().
				Default("").
				Description("The description of this GCP OpenID Connect account.").
				Build(),
			"slug": util.ResourceString().
				Optional().
				Computed().
				PlanModifiers(stringplanmodifier.UseStateForUnknown()).
				Description("The slug of this GCP OpenID Connect account, which Platform Hub templates use to refer to it. Octopus derives one from the name when none is given, and keeps it when the account is renamed.").
				Build(),
			"audience": util.ResourceString().
				Required().
				Description("The audience the token is minted for, which has to be the audience the Google Cloud workload identity pool accepts from this Octopus instance.").
				Validators(stringvalidator.LengthAtLeast(1)).
				Build(),
			"token_lifetime_seconds": util.ResourceInt64().
				Optional().
				Computed().
				Default(DefaultGcpOpenIDConnectAccountTokenLifetimeSeconds).
				Description(fmt.Sprintf("How long the token Octopus mints stays valid, in seconds, between %d and %d. Defaults to %d.", MinimumGcpOpenIDConnectAccountTokenLifetimeSeconds, MaximumGcpOpenIDConnectAccountTokenLifetimeSeconds, DefaultGcpOpenIDConnectAccountTokenLifetimeSeconds)).
				Validators(int64validator.Between(MinimumGcpOpenIDConnectAccountTokenLifetimeSeconds, MaximumGcpOpenIDConnectAccountTokenLifetimeSeconds)).
				Build(),
			"execution_subject_keys": util.ResourceList(types.StringType).
				Optional().
				Computed().
				DefaultEmpty().
				Description("The claims Octopus puts in the token it mints for a deployment or a runbook run." + subjectKeysDescriptionSuffix).
				Build(),
			"health_subject_keys": util.ResourceList(types.StringType).
				Optional().
				Computed().
				DefaultEmpty().
				Description("The claims Octopus puts in the token it mints when it health checks a target that uses this account." + subjectKeysDescriptionSuffix).
				Build(),
			"account_test_subject_keys": util.ResourceList(types.StringType).
				Optional().
				Computed().
				DefaultEmpty().
				Description("The claims Octopus puts in the token it mints when it tests this account." + subjectKeysDescriptionSuffix).
				Build(),
			"custom_claims": util.ResourceMap(types.StringType).
				Optional().
				Computed().
				DefaultEmpty().
				Description(fmt.Sprintf("Further claims to put in the token Octopus mints, of which at most %d may be given.", MaximumGcpOpenIDConnectAccountCustomClaims)).
				Validators(mapvalidator.SizeAtMost(MaximumGcpOpenIDConnectAccountCustomClaims), &openIDConnectCustomClaimNameValidator{}).
				Build(),
		},
	}
}

func (s PlatformHubGcpOpenIDConnectAccountSchema) GetDatasourceSchema() datasourceSchema.Schema {
	return datasourceSchema.Schema{
		Description: "Provides information about existing " + PlatformHubGcpOpenIDConnectAccountResourceDescription + "s.",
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
			"platform_hub_gcp_openid_connect_accounts": datasourceSchema.ListNestedAttribute{
				Description: "Provides information about existing " + PlatformHubGcpOpenIDConnectAccountResourceDescription + "s.",
				Computed:    true,
				NestedObject: datasourceSchema.NestedAttributeObject{
					Attributes: map[string]datasourceSchema.Attribute{
						"id":                        util.DataSourceString().Computed().Description("The unique ID for this resource.").Build(),
						"name":                      util.DataSourceString().Computed().Description("The name of this GCP OpenID Connect account.").Build(),
						"description":               util.DataSourceString().Computed().Description("The description of this GCP OpenID Connect account.").Build(),
						"slug":                      util.DataSourceString().Computed().Description("The slug of this GCP OpenID Connect account.").Build(),
						"audience":                  util.DataSourceString().Computed().Description("The audience the token is minted for.").Build(),
						"token_lifetime_seconds":    util.DataSourceInt64().Computed().Description("How long the token Octopus mints stays valid, in seconds.").Build(),
						"execution_subject_keys":    util.DataSourceList(types.StringType).Computed().Description("The claims Octopus puts in the token it mints for a deployment or a runbook run.").Build(),
						"health_subject_keys":       util.DataSourceList(types.StringType).Computed().Description("The claims Octopus puts in the token it mints when it health checks a target.").Build(),
						"account_test_subject_keys": util.DataSourceList(types.StringType).Computed().Description("The claims Octopus puts in the token it mints when it tests the account.").Build(),
						"custom_claims": datasourceSchema.MapAttribute{
							Description: "The further claims Octopus puts in the token it mints.",
							ElementType: types.StringType,
							Computed:    true,
						},
					},
				},
			},
		},
	}
}

// PlatformHubGcpOpenIDConnectAccountObjectType is the attribute type of one
// element of the list the data source returns.
func PlatformHubGcpOpenIDConnectAccountObjectType() map[string]attr.Type {
	return map[string]attr.Type{
		"id":                        types.StringType,
		"name":                      types.StringType,
		"description":               types.StringType,
		"slug":                      types.StringType,
		"audience":                  types.StringType,
		"token_lifetime_seconds":    types.Int64Type,
		"execution_subject_keys":    types.ListType{ElemType: types.StringType},
		"health_subject_keys":       types.ListType{ElemType: types.StringType},
		"account_test_subject_keys": types.ListType{ElemType: types.StringType},
		"custom_claims":             types.MapType{ElemType: types.StringType},
	}
}
