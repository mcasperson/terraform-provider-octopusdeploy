package schemas

import (
	"context"
	"fmt"
	"strings"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/mapvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	datasourceSchema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const GcpOpenIDConnectAccountResourceDescription = "GCP OpenID Connect account"

const (
	GcpOpenIDConnectAccountResourceName   = "gcp_openid_connect_account"
	GcpOpenIDConnectAccountDataSourceName = "gcp_openid_connect_accounts"
)

// GcpOpenIDConnectAccountType is the AccountType the accounts endpoints expect
// when one of these accounts is written and report when it is read. Every
// account type shares the accounts collection, so this is what separates these
// accounts from the others the collection returns.
const GcpOpenIDConnectAccountType = "GoogleCloudOidcAccount"

// The token lifetime Octopus applies when none is sent, and the bounds it
// accepts, which it reports as "Token lifetime must be a number between 600 and
// 43200 seconds."
const (
	DefaultGcpOpenIDConnectAccountTokenLifetimeSeconds = int64(3600)
	MinimumGcpOpenIDConnectAccountTokenLifetimeSeconds = int64(600)
	MaximumGcpOpenIDConnectAccountTokenLifetimeSeconds = int64(43200)
)

// MaximumGcpOpenIDConnectAccountCustomClaims is the number of custom claims the
// server accepts, which it reports as "Custom claims must be 10 or fewer."
const MaximumGcpOpenIDConnectAccountCustomClaims = 10

// OpenIDConnectClaimNamespace is the claim namespace Octopus owns. The server
// refuses a custom claim written into it, and into the reserved names below,
// with a 500 rather than a validation message, so both are refused here.
const OpenIDConnectClaimNamespace = "https://octopus.com"

// reservedOpenIDConnectClaimNames are the claims the token Octopus mints carries
// itself, which a custom claim may not overwrite.
var reservedOpenIDConnectClaimNames = []string{"iss", "sub", "aud", "exp", "nbf", "iat", "jti"}

// ValidateOpenIDConnectCustomClaimName gives the reason a custom claim name
// cannot be sent to Octopus, or an empty string when it can.
func ValidateOpenIDConnectCustomClaimName(name string) string {
	if strings.HasPrefix(strings.ToLower(name), strings.ToLower(OpenIDConnectClaimNamespace)) {
		return fmt.Sprintf("custom claims cannot use the %s namespace that Octopus reserves for itself", OpenIDConnectClaimNamespace)
	}

	for _, reserved := range reservedOpenIDConnectClaimNames {
		if name == reserved {
			return fmt.Sprintf("custom claims cannot use the reserved claim name %s", reserved)
		}
	}

	return ""
}

type openIDConnectCustomClaimNameValidator struct{}

func (v openIDConnectCustomClaimNameValidator) Description(_ context.Context) string {
	return "custom claim names must avoid the claim names and the namespace Octopus reserves for itself"
}

func (v openIDConnectCustomClaimNameValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v openIDConnectCustomClaimNameValidator) ValidateMap(_ context.Context, req validator.MapRequest, resp *validator.MapResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	for name := range req.ConfigValue.Elements() {
		if reason := ValidateOpenIDConnectCustomClaimName(name); reason != "" {
			resp.Diagnostics.AddAttributeError(req.Path.AtMapKey(name), "invalid custom claim", reason)
		}
	}
}

type GcpOpenIDConnectAccountResourceModel struct {
	AccountTestSubjectKeys          types.List   `tfsdk:"account_test_subject_keys"`
	Audience                        types.String `tfsdk:"audience"`
	CustomClaims                    types.Map    `tfsdk:"custom_claims"`
	ExecutionSubjectKeys            types.List   `tfsdk:"execution_subject_keys"`
	Description                     types.String `tfsdk:"description"`
	Environments                    types.List   `tfsdk:"environments"`
	HealthSubjectKeys               types.List   `tfsdk:"health_subject_keys"`
	Name                            types.String `tfsdk:"name"`
	Slug                            types.String `tfsdk:"slug"`
	SpaceID                         types.String `tfsdk:"space_id"`
	TenantTags                      types.List   `tfsdk:"tenant_tags"`
	Tenants                         types.List   `tfsdk:"tenants"`
	TenantedDeploymentParticipation types.String `tfsdk:"tenanted_deployment_participation"`
	TokenLifetimeSeconds            types.Int64  `tfsdk:"token_lifetime_seconds"`

	ResourceModel
}

type GcpOpenIDConnectAccountsDataSourceModel struct {
	ID                       types.String `tfsdk:"id"`
	IDs                      types.List   `tfsdk:"ids"`
	GcpOpenIDConnectAccounts types.List   `tfsdk:"gcp_openid_connect_accounts"`
	Name                     types.String `tfsdk:"name"`
	PartialName              types.String `tfsdk:"partial_name"`
	Skip                     types.Int64  `tfsdk:"skip"`
	SpaceID                  types.String `tfsdk:"space_id"`
	Take                     types.Int64  `tfsdk:"take"`
}

type GcpOpenIDConnectAccountSchema struct{}

var _ EntitySchema = GcpOpenIDConnectAccountSchema{}

func (s GcpOpenIDConnectAccountSchema) GetResourceSchema() resourceSchema.Schema {
	return resourceSchema.Schema{
		Description: util.GetResourceSchemaDescription(GcpOpenIDConnectAccountResourceDescription) + " The account lets Octopus reach Google Cloud without storing a Google Cloud key: Octopus mints an OpenID Connect token, which Google Cloud exchanges for an access token on the federated workload's behalf.",
		Attributes: map[string]resourceSchema.Attribute{
			"account_test_subject_keys": util.ResourceList(types.StringType).
				Optional().
				Computed().
				DefaultEmpty().
				Description("The claims Octopus puts in the token it mints when it tests this account, which Google Cloud maps onto the workload it authorises. Octopus accepts any value; the claims it normally uses are `space`, `environment`, `project`, `tenant`, `account` and `type`.").
				Build(),
			"audience": util.ResourceString().
				Required().
				Description("The audience the token is minted for, which has to be the audience the Google Cloud workload identity pool accepts from this Octopus instance. Octopus refuses an account without one.").
				Validators(stringvalidator.LengthAtLeast(1)).
				Build(),
			"custom_claims": util.ResourceMap(types.StringType).
				Optional().
				Computed().
				DefaultEmpty().
				Description(fmt.Sprintf("Further claims to put in the token Octopus mints, of which at most %d may be given.", MaximumGcpOpenIDConnectAccountCustomClaims)).
				Validators(mapvalidator.SizeAtMost(MaximumGcpOpenIDConnectAccountCustomClaims), &openIDConnectCustomClaimNameValidator{}).
				Build(),
			"execution_subject_keys": util.ResourceList(types.StringType).
				Optional().
				Computed().
				DefaultEmpty().
				Description("The claims Octopus puts in the token it mints for a deployment or a runbook run, which Google Cloud maps onto the workload it authorises. Octopus accepts any value; the claims it normally uses are `space`, `environment`, `project`, `tenant`, `account` and `type`.").
				Build(),
			"description": util.ResourceString().
				Optional().
				Computed().
				Default("").
				Description("The description of this " + GcpOpenIDConnectAccountResourceDescription + ".").
				Build(),
			"environments": util.ResourceList(types.StringType).
				Optional().
				Computed().
				DefaultEmpty().
				Description("A list of environment IDs that this " + GcpOpenIDConnectAccountResourceDescription + " may be used by.").
				Build(),
			"health_subject_keys": util.ResourceList(types.StringType).
				Optional().
				Computed().
				DefaultEmpty().
				Description("The claims Octopus puts in the token it mints when it health checks a target that uses this account, which Google Cloud maps onto the workload it authorises. Octopus accepts any value; the claims it normally uses are `space`, `environment`, `project`, `tenant`, `account` and `type`.").
				Build(),
			"id": GetIdResourceSchema(),
			"name": util.ResourceString().
				Required().
				Description("The name of this " + GcpOpenIDConnectAccountResourceDescription + ". Octopus trims the surrounding whitespace from it and compares it with the names of the other accounts without regard to case.").
				Validators(stringvalidator.LengthAtLeast(1)).
				Build(),
			"slug": util.ResourceString().
				Computed().
				Description("The slug Octopus generates from the name when this " + GcpOpenIDConnectAccountResourceDescription + " is created. Octopus leaves it untouched when the account is renamed, so it is read only.").
				Build(),
			"space_id": util.ResourceString().
				Optional().
				Computed().
				PlanModifiers(stringplanmodifier.RequiresReplace(), stringplanmodifier.UseStateForUnknown()).
				Description("The space ID associated with this " + GcpOpenIDConnectAccountResourceDescription + ". Octopus has no endpoint to move an account between spaces, so changing this replaces the account.").
				Build(),
			"tenant_tags": util.ResourceList(types.StringType).
				Optional().
				Computed().
				DefaultEmpty().
				Description("A list of tenant tags associated with this " + GcpOpenIDConnectAccountResourceDescription + ".").
				Build(),
			"tenants": util.ResourceList(types.StringType).
				Optional().
				Computed().
				DefaultEmpty().
				Description("A list of tenant IDs associated with this " + GcpOpenIDConnectAccountResourceDescription + ".").
				Build(),
			"tenanted_deployment_participation": util.ResourceString().
				Optional().
				Computed().
				Default("Untenanted").
				Description("The tenanted deployment mode of the resource. Valid account types are `Untenanted`, `TenantedOrUntenanted`, or `Tenanted`.").
				Validators(stringvalidator.OneOf("Untenanted", "TenantedOrUntenanted", "Tenanted")).
				Build(),
			"token_lifetime_seconds": util.ResourceInt64().
				Optional().
				Computed().
				Default(DefaultGcpOpenIDConnectAccountTokenLifetimeSeconds).
				Description(fmt.Sprintf("How long the token Octopus mints stays valid, in seconds, which Octopus accepts between %d and %d and defaults to %d. Octopus stores and reports it as a string but accepts and returns it here as a number.", MinimumGcpOpenIDConnectAccountTokenLifetimeSeconds, MaximumGcpOpenIDConnectAccountTokenLifetimeSeconds, DefaultGcpOpenIDConnectAccountTokenLifetimeSeconds)).
				Validators(int64validator.Between(MinimumGcpOpenIDConnectAccountTokenLifetimeSeconds, MaximumGcpOpenIDConnectAccountTokenLifetimeSeconds)).
				Build(),
		},
	}
}

func (s GcpOpenIDConnectAccountSchema) GetDatasourceSchema() datasourceSchema.Schema {
	return datasourceSchema.Schema{
		Description: util.GetDataSourceDescription(GcpOpenIDConnectAccountResourceDescription + "s"),
		Attributes: map[string]datasourceSchema.Attribute{
			"id":  GetIdDatasourceSchema(true),
			"ids": GetQueryIDsDatasourceSchema(),
			"name": datasourceSchema.StringAttribute{
				Description: "A filter to search by the whole name of an account. The provider applies this itself, matching the name exactly as Octopus stores it, because the endpoint answers with the accounts whose name matches without regard to case.",
				Optional:    true,
			},
			"partial_name": datasourceSchema.StringAttribute{
				Description: "A filter to search by part of the name of an account, which the provider matches without regard to case.",
				Optional:    true,
			},
			"skip":     GetQuerySkipDatasourceSchema(),
			"space_id": GetSpaceIdDatasourceSchema(GcpOpenIDConnectAccountResourceDescription, false),
			"take":     GetQueryTakeDatasourceSchema(),
			"gcp_openid_connect_accounts": datasourceSchema.ListNestedAttribute{
				Description: "Provides information about existing GCP OpenID Connect accounts.",
				Computed:    true,
				NestedObject: datasourceSchema.NestedAttributeObject{
					Attributes: map[string]datasourceSchema.Attribute{
						"account_test_subject_keys": datasourceSchema.ListAttribute{
							Description: "The claims Octopus puts in the token it mints when it tests the account.",
							ElementType: types.StringType,
							Computed:    true,
						},
						"audience": datasourceSchema.StringAttribute{
							Description: "The audience the token is minted for.",
							Computed:    true,
						},
						"custom_claims": datasourceSchema.MapAttribute{
							Description: "The further claims Octopus puts in the token it mints.",
							ElementType: types.StringType,
							Computed:    true,
						},
						"execution_subject_keys": datasourceSchema.ListAttribute{
							Description: "The claims Octopus puts in the token it mints for a deployment or a runbook run.",
							ElementType: types.StringType,
							Computed:    true,
						},
						"description": datasourceSchema.StringAttribute{
							Description: "The description of this " + GcpOpenIDConnectAccountResourceDescription + ".",
							Computed:    true,
						},
						"environments": datasourceSchema.ListAttribute{
							Description: "A list of environment IDs that this " + GcpOpenIDConnectAccountResourceDescription + " may be used by.",
							ElementType: types.StringType,
							Computed:    true,
						},
						"health_subject_keys": datasourceSchema.ListAttribute{
							Description: "The claims Octopus puts in the token it mints when it health checks a target that uses the account.",
							ElementType: types.StringType,
							Computed:    true,
						},
						"id": datasourceSchema.StringAttribute{
							Description: "The unique ID for this resource.",
							Computed:    true,
						},
						"name": datasourceSchema.StringAttribute{
							Description: "The name of this " + GcpOpenIDConnectAccountResourceDescription + ".",
							Computed:    true,
						},
						"slug": datasourceSchema.StringAttribute{
							Description: "The slug Octopus generated from the name when this " + GcpOpenIDConnectAccountResourceDescription + " was created.",
							Computed:    true,
						},
						"space_id": datasourceSchema.StringAttribute{
							Description: "The space ID associated with this " + GcpOpenIDConnectAccountResourceDescription + ".",
							Computed:    true,
						},
						"tenant_tags": datasourceSchema.ListAttribute{
							Description: "A list of tenant tags associated with this " + GcpOpenIDConnectAccountResourceDescription + ".",
							ElementType: types.StringType,
							Computed:    true,
						},
						"tenants": datasourceSchema.ListAttribute{
							Description: "A list of tenant IDs associated with this " + GcpOpenIDConnectAccountResourceDescription + ".",
							ElementType: types.StringType,
							Computed:    true,
						},
						"tenanted_deployment_participation": datasourceSchema.StringAttribute{
							Description: "The tenanted deployment mode of the resource. Valid account types are `Untenanted`, `TenantedOrUntenanted`, or `Tenanted`.",
							Computed:    true,
						},
						"token_lifetime_seconds": datasourceSchema.Int64Attribute{
							Description: "How long the token Octopus mints stays valid, in seconds.",
							Computed:    true,
						},
					},
				},
			},
		},
	}
}

// GcpOpenIDConnectAccountObjectType is the attribute type of a single element of
// the gcp_openid_connect_accounts list exposed by the data source.
func GcpOpenIDConnectAccountObjectType() map[string]attr.Type {
	return map[string]attr.Type{
		"account_test_subject_keys":         types.ListType{ElemType: types.StringType},
		"audience":                          types.StringType,
		"custom_claims":                     types.MapType{ElemType: types.StringType},
		"execution_subject_keys":            types.ListType{ElemType: types.StringType},
		"description":                       types.StringType,
		"environments":                      types.ListType{ElemType: types.StringType},
		"health_subject_keys":               types.ListType{ElemType: types.StringType},
		"id":                                types.StringType,
		"name":                              types.StringType,
		"slug":                              types.StringType,
		"space_id":                          types.StringType,
		"tenant_tags":                       types.ListType{ElemType: types.StringType},
		"tenants":                           types.ListType{ElemType: types.StringType},
		"tenanted_deployment_participation": types.StringType,
		"token_lifetime_seconds":            types.Int64Type,
	}
}
