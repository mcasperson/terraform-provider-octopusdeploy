package schemas

import (
	"fmt"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/mapvalidator"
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

func (s PlatformHubGcpOpenIDConnectAccountSchema) GetResourceSchema() resourceSchema.Schema {
	return resourceSchema.Schema{
		Description: "Manages a " + PlatformHubGcpOpenIDConnectAccountResourceDescription + " in Octopus Deploy. Octopus mints an OpenID Connect token that Google Cloud exchanges for an access token, so no Google Cloud key is stored. Platform Hub accounts belong to the whole Octopus instance rather than to a space, so they have no environment or tenant scoping, and the name is unique across the instance. Octopus removes surrounding white space from the name, the description, the audience and the token lifetime as it stores them, and reads a text that is a date and time in another form, so the plan refuses such values. Every attribute that is left out is reset by the next update, `slug` excepted: an omitted slug keeps the one the account holds.",
		Attributes: map[string]resourceSchema.Attribute{
			"id": GetIdResourceSchema(),
			"name": util.ResourceString().
				Required().
				Description("The name of this GCP OpenID Connect account. It must be unique across the whole Octopus instance, ignoring case - Platform Hub accounts are not scoped to a space - and a second account with the same name is refused with `This account name has already been used. Please choose a different name.` " +
					"It cannot be blank or `all` in any case, and is limited to " + fmt.Sprint(MaximumGcpOpenIDConnectAccountNameLength) + " characters. Octopus removes surrounding white space from it, and reads a text that is a date and time in another form, so such values are refused here.").
				Validators(platformHubGcpOpenIDConnectAccountNameValidator{}).
				Build(),
			"description": util.ResourceString().
				Optional().
				Computed().
				Default("").
				Description("The description of this GCP OpenID Connect account. Octopus removes surrounding white space from it and refuses more than " + fmt.Sprint(MaximumGcpOpenIDConnectAccountDescriptionLength) + " characters, and reads a text that is a date and time in another form, so such values are refused here. Leaving it out resets the description Octopus holds.").
				Validators(platformHubGcpOpenIDConnectAccountDescriptionValidator{}).
				Build(),
			"slug": util.ResourceString().
				Optional().
				Computed().
				PlanModifiers(stringplanmodifier.UseNonNullStateForUnknown()).
				Description("The slug of this GCP OpenID Connect account, which Platform Hub templates use to refer to it. It must contain only lower-case letters and numbers, with dashes between them, and is limited to 210 characters; Octopus refuses anything else, and stores a longer one nowhere but fails with a 500. " +
					"It must be unique across the whole Octopus instance, and a second account with the same one is refused with `An account with this slug already exists. Please choose a different slug.` " +
					"Octopus derives one from the name when the attribute is left out or the account is created without one, and keeps it when the account is renamed, so an empty value is refused here; leave the attribute out to have Octopus choose one.").
				Validators(platformHubGcpOpenIDConnectAccountSlugValidator{}).
				Build(),
			"audience": util.ResourceString().
				Required().
				Description("The audience the token is minted for, which has to be the audience the Google Cloud workload identity pool accepts from this Octopus instance. It cannot be blank; Octopus refuses an account without one with `Audience is required.` " +
					"Octopus removes surrounding white space from it, and reads a text that is a date and time in another form, so such values are refused here.").
				Validators(platformHubGcpOpenIDConnectAccountAudienceValidator{}).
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
				Description("The claims Octopus puts in the token it mints for a deployment or a runbook run, which Google Cloud maps onto the workload it authorises. Valid keys are `space`, `project`, `project-group`, `runbook`, `tenant`, `environment`, `account` and `type`. Octopus stores any other key and leaves it out of the token, so the plan warns about it; it leaves out `tenant` and `runbook` when the deployment has none. Without a valid key it uses `space`, `project`, `environment` and `tenant`. Leaving this out resets the keys Octopus holds.").
				Validators(noNullListElementsValidator{}, listvalidator.ValueStringsAre(ignoredSubjectKeyWarning{used: GcpOpenIDConnectExecutionSubjectKeys, defaults: "`space`, `project`, `environment` and `tenant`", when: "a deployment or a runbook run"})).
				Build(),
			"health_subject_keys": util.ResourceList(types.StringType).
				Optional().
				Computed().
				DefaultEmpty().
				Description("The claims Octopus puts in the token it mints when it health checks a target that uses this account. Valid keys are `space`, `target`, `account` and `type`. Octopus stores any other key and leaves it out of the token, so the plan warns about it. Without a valid key it uses `space`, `account` and `target`. Leaving this out resets the keys Octopus holds.").
				Validators(noNullListElementsValidator{}, listvalidator.ValueStringsAre(ignoredSubjectKeyWarning{used: GcpOpenIDConnectHealthSubjectKeys, defaults: "`space`, `account` and `target`", when: "a health check"})).
				Build(),
			"account_test_subject_keys": util.ResourceList(types.StringType).
				Optional().
				Computed().
				DefaultEmpty().
				Description("The claims Octopus puts in the token it mints when it tests this account. Valid keys are `space`, `account` and `type`. Octopus stores any other key and leaves it out of the token, so the plan warns about it. Without a valid key it uses `space` and `account`. Leaving this out resets the keys Octopus holds.").
				Validators(noNullListElementsValidator{}, listvalidator.ValueStringsAre(ignoredSubjectKeyWarning{used: gcpOpenIDConnectAccountTestSubjectKeys, defaults: "`space` and `account`", when: "an account test"})).
				Build(),
			"custom_claims": util.ResourceMap(types.StringType).
				Optional().
				Computed().
				DefaultEmpty().
				Description(fmt.Sprintf("Further claims to put in the token Octopus mints, of which at most %d may be given. A name cannot be blank, one of the registered names Octopus sets itself (`iss`, `sub`, `aud`, `exp`, `nbf`, `iat` and `jti`), contain %s, or be `$id`, `$ref`, `$type` or `$values`, which Octopus reads as a part of the JSON format of the account - the server answers all of those with an error rather than a validation message. A value that is a date and time, such as `2024-01-01T00:00:00Z`, is refused, because Octopus stores it in another form. Leaving this out resets the claims Octopus holds.", MaximumGcpOpenIDConnectAccountCustomClaims, OpenIDConnectClaimNamespace)).
				Validators(mapvalidator.SizeAtMost(MaximumGcpOpenIDConnectAccountCustomClaims), &openIDConnectCustomClaimValidator{}).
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
