package schemas

import (
	"context"
	"regexp"
	"strings"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	datasourceSchema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/listplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const ServiceAccountOIDCIdentityResourceName = "service_account_oidc_identity"
const ServiceAccountOIDCIdentityDatasourceName = "service_account_oidc_identity"

// These limits match the validation in Octopus Server.
const (
	claimConditionMaxValues      = 20
	claimConditionMaxValueLength = 256
)

// Octopus already checks these claims when it validates the token, so it rejects them in a claim condition.
var claimConditionReservedClaims = []string{"iss", "sub", "aud", "exp", "nbf", "iat", "jti"}

const claimConditionsDescription = "Extra conditions the token's claims must pass before Octopus exchanges the token for an access token. " +
	"The token must pass every condition. " +
	"When you leave this out, Terraform keeps the conditions that are already on the identity. " +
	"Set it to `[]` to remove every condition."

const claimConditionValuesDescription = "The values the claim can match. The claim passes when it matches any one value. " +
	"Values use the same matching rules as the subject: `*` matches any sequence of characters and `?` matches one character. " +
	"Matching is case sensitive. A value made only of `*` characters is rejected."

type ServiceAccountOIDCIdentitySchema struct{}

// replaceWhenIDChanges replaces the resource unless only the case of the ID differs, which Octopus ignores.
func replaceWhenIDChanges(description string) planmodifier.String {
	return stringplanmodifier.RequiresReplaceIf(
		func(_ context.Context, req planmodifier.StringRequest, resp *stringplanmodifier.RequiresReplaceIfFuncResponse) {
			resp.RequiresReplace = !strings.EqualFold(req.StateValue.ValueString(), req.PlanValue.ValueString())
		}, description, description)
}

var _ EntitySchema = ServiceAccountOIDCIdentitySchema{}

func (d ServiceAccountOIDCIdentitySchema) GetResourceSchema() resourceSchema.Schema {
	return resourceSchema.Schema{
		Attributes: map[string]resourceSchema.Attribute{
			"id": GetIdResourceSchema(),
			"name": resourceSchema.StringAttribute{
				Description: "The name of this resource. Octopus refuses a blank name and one of more than 200 characters.",
				Required:    true,
				Validators: []validator.String{
					stringvalidator.LengthBetween(1, 200),
					stringvalidator.RegexMatches(regexp.MustCompile(`\S`), "must not be blank"),
				},
			},
			"service_account_id": util.ResourceString().
				Description("ID of the service account to associate this identity to. Changing it replaces the identity.").
				Required().
				PlanModifiers(replaceWhenIDChanges("Changing the service account replaces the identity.")).
				Build(),
			"issuer": util.ResourceString().
				Description("URL of the OIDC issuer. It must use HTTPS.").
				Required().
				Validators(oidcIssuerValidator{}).
				Build(),
			"subject": util.ResourceString().
				Description("OIDC subject claims").
				Required().
				Validators(oidcSubjectValidator{}).
				Build(),
			"audience": util.ResourceString().
				Description("OIDC audience").
				Optional().
				Validators(oidcAudienceValidator{}).
				Build(),
			"claim_conditions": resourceSchema.ListNestedAttribute{
				Description: claimConditionsDescription,
				Optional:    true,
				// Computed keeps conditions set outside Terraform, such as in the Octopus UI, when the config leaves this out.
				Computed: true,
				Validators: []validator.List{
					listvalidator.SizeAtMost(20),
					oidcClaimConditionsValidator{},
				},
				PlanModifiers: []planmodifier.List{listplanmodifier.UseNonNullStateForUnknown()},
				NestedObject: resourceSchema.NestedAttributeObject{
					Attributes: map[string]resourceSchema.Attribute{
						"claim": resourceSchema.StringAttribute{
							Description: "The name of the token claim to check.",
							Required:    true,
							Validators: []validator.String{
								oidcClaimValidator{},
							},
						},
						"values": resourceSchema.ListAttribute{
							Description: claimConditionValuesDescription,
							Required:    true,
							ElementType: types.StringType,
							Validators: []validator.List{
								listvalidator.SizeBetween(1, claimConditionMaxValues),
								noNullListElementsValidator{},
								oidcClaimValuesValidator{},
								listvalidator.ValueStringsAre(
									stringvalidator.LengthBetween(1, claimConditionMaxValueLength),
									stringvalidator.RegexMatches(regexp.MustCompile(`[^*]`), "can't be made only of * characters"),
								),
							},
						},
					},
				},
			},
		},
		Description: "This resource manages an OIDC identity for the associated service account, which lets Octopus exchange a matching OIDC token from the issuer for an access token.",
	}
}

func (d ServiceAccountOIDCIdentitySchema) GetDatasourceSchema() datasourceSchema.Schema {
	return datasourceSchema.Schema{
		Attributes: map[string]datasourceSchema.Attribute{
			"id": datasourceSchema.StringAttribute{
				Description: "ID of the identity to read. Octopus rejects a read that does not name one, because a service account can hold more than one identity.",
				Optional:    true,
				Computed:    true,
			},
			"service_account_id": util.DataSourceString().
				Description("ID of the user associated to this identity").
				Required().
				Build(),
			// Response
			"name": util.DataSourceString().
				Description("Name of this identity").
				Computed().
				Build(),
			"issuer": util.DataSourceString().
				Description("OIDC issuer url").
				Computed().
				Build(),
			"subject": util.DataSourceString().
				Description("OIDC subject claims").
				Computed().
				Build(),
			"audience": util.DataSourceString().
				Description("OIDC audience").
				Computed().
				Build(),
			"claim_conditions": datasourceSchema.ListNestedAttribute{
				Description: "Extra conditions the token's claims must pass before Octopus exchanges the token for an access token.",
				Computed:    true,
				NestedObject: datasourceSchema.NestedAttributeObject{
					Attributes: map[string]datasourceSchema.Attribute{
						"claim": datasourceSchema.StringAttribute{
							Description: "The name of the token claim to check.",
							Computed:    true,
						},
						"values": datasourceSchema.ListAttribute{
							Description: "The values the claim can match.",
							Computed:    true,
							ElementType: types.StringType,
						},
					},
				},
			},
		},
	}
}

type OIDCServiceAccountSchemaModel struct {
	ServiceAccountID types.String `tfsdk:"service_account_id"`
	Name             types.String `tfsdk:"name"`
	Issuer           types.String `tfsdk:"issuer"`
	Subject          types.String `tfsdk:"subject"`
	Audience         types.String `tfsdk:"audience"`
	ClaimConditions  types.List   `tfsdk:"claim_conditions"`

	ResourceModel
}

type OIDCClaimConditionModel struct {
	Claim  types.String `tfsdk:"claim"`
	Values types.List   `tfsdk:"values"`
}

func OIDCClaimConditionObjectType() types.ObjectType {
	return types.ObjectType{
		AttrTypes: map[string]attr.Type{
			"claim":  types.StringType,
			"values": types.ListType{ElemType: types.StringType},
		},
	}
}

type OIDCServiceAccountDatasourceSchemaModel struct {
	ID               types.String `tfsdk:"id"`
	ServiceAccountID types.String `tfsdk:"service_account_id"`
	Name             types.String `tfsdk:"name"`
	Issuer           types.String `tfsdk:"issuer"`
	Subject          types.String `tfsdk:"subject"`
	Audience         types.String `tfsdk:"audience"`
	ClaimConditions  types.List   `tfsdk:"claim_conditions"`
}
