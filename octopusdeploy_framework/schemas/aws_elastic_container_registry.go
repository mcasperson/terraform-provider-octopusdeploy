package schemas

import (
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	datasourceSchema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/listplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const awsElasticContainerRegistryFeedDescription = "aws elastic container registry"

type AwsElasticContainerRegistrySchema struct{}

var _ EntitySchema = AwsElasticContainerRegistrySchema{}

func (a AwsElasticContainerRegistrySchema) GetDatasourceSchema() datasourceSchema.Schema {
	return datasourceSchema.Schema{}
}

func (a AwsElasticContainerRegistrySchema) GetResourceSchema() resourceSchema.Schema {
	return resourceSchema.Schema{
		Description: "This resource manages an AWS Elastic Container Registry in Octopus Deploy. It authenticates either with " +
			"`access_key` and `secret_key` or with `oidc_authentication`. A feed that uses the credentials of the worker " +
			"(`UseMachineCredentials` in the API) is not supported: the plan shows the configured credentials as a change, " +
			"and applying it makes the feed use them.",
		Attributes: map[string]resourceSchema.Attribute{
			"access_key": resourceSchema.StringAttribute{
				Optional: true,
				Description: "The AWS access key to use when authenticating against Amazon Web Services. It needs a " +
					"`secret_key`. Surrounding white space is removed.",
				Validators: []validator.String{
					stringvalidator.RegexMatches(amazonWebServicesNotBlank, "must not be blank"),
				},
			},
			"id":   GetIdResourceSchema(),
			"name": GetNameResourceSchema(true),
			"package_acquisition_location_options": resourceSchema.ListAttribute{
				Computed:    true,
				Optional:    true,
				ElementType: types.StringType,
				Description: "Where Octopus acquires the images of this feed. Octopus fixes this to `ExecutionTarget` and " +
					"`NotAcquired`, because a container image cannot be staged on the server, and any other value is " +
					"refused. Leave this out.",
				Validators: []validator.List{
					fixedAcquisitionLocationsValidator{feed: "an Elastic Container Registry", locations: []string{"ExecutionTarget", "NotAcquired"}},
				},
				PlanModifiers: []planmodifier.List{
					listplanmodifier.UseNonNullStateForUnknown(),
				},
			},
			"region": resourceSchema.StringAttribute{
				Required: true,
				Description: "The AWS region where the registry resides, such as `us-east-1`. Only letters, digits and " +
					"hyphens are accepted. It is not checked against a list of AWS regions, so a misspelled region is " +
					"stored and only fails when the feed is used.",
				Validators: []validator.String{
					stringvalidator.RegexMatches(ecrRegion, "must be the name of an AWS region, such as us-east-1, without white space"),
				},
			},
			"secret_key": resourceSchema.StringAttribute{
				Optional:  true,
				Sensitive: true,
				Description: "The AWS secret key to use when authenticating against Amazon Web Services. A configuration " +
					"with an `access_key` has to set this too. Octopus never returns it, so a key that was changed in " +
					"Octopus is not shown in a plan, but one that was removed is. The first apply after an import writes " +
					"this value. With `ignore_changes`, an update keeps the key Octopus holds, as long as `access_key` " +
					"stays the same. Octopus stores the key exactly as it is written, so a line break at the end, as " +
					"`file()` returns it, makes the key useless; the plan warns about surrounding white space. Without an " +
					"`access_key` this is not sent to Octopus.",
				Validators: []validator.String{surroundingWhiteSpaceWarning{}},
			},
			"space_id": GetFeedSpaceIdResourceSchema(awsElasticContainerRegistryFeedDescription),
			"oidc_authentication": resourceSchema.SingleNestedAttribute{
				Optional: true,
				Description: "Authenticate with the OpenID Connect token Octopus issues, which assumes the role named by " +
					"`role_arn`. **Octopus ignores this block when `access_key` is set**, and the plan warns about it.",
				Attributes: map[string]resourceSchema.Attribute{
					"session_duration": resourceSchema.StringAttribute{
						Description: "Assumed role session duration in seconds, written as a string. Defaults to `3600`. AWS " +
							"accepts 900 to 43200, up to the maximum of the role; Octopus stores any value, and the plan " +
							"warns about one that AWS refuses. Only downloads on a deployment target or worker use it. " +
							"Octopus itself always asks for 3600 seconds.",
						Optional: true,
						Computed: true,
						Default:  stringdefault.StaticString("3600"),
						Validators: []validator.String{
							stringvalidator.RegexMatches(amazonWebServicesNotBlank, "must not be blank"),
							ecrSessionDurationWarning,
						},
					},
					"audience": resourceSchema.StringAttribute{
						Description: "The audience of the token. When this is left out or empty, Octopus uses its own host name.",
						Optional:    true,
						Computed:    true,
						Default:     stringdefault.StaticString(""),
					},
					"role_arn": resourceSchema.StringAttribute{
						Description: "The Amazon Resource Name (ARN) of the role to assume, in the form " +
							"`arn:aws:iam::{accountId}:role/{roleName}`. Octopus does not check it, and the plan warns about " +
							"a value in another form.",
						Required: true,
						Validators: []validator.String{
							stringvalidator.RegexMatches(amazonWebServicesNotBlank, "must not be blank"),
							ecrRoleArnWarning,
						},
					},
					"subject_keys": resourceSchema.ListAttribute{
						Optional:    true,
						Computed:    true,
						ElementType: types.StringType,
						Description: "What the subject of the token names: `space`, `feed` or both, in lower case. Octopus ignores " +
							"any other key, and uses both when the list is empty or has no valid key. The plan warns about " +
							"keys that are ignored. The order is not significant for the token.",
						Validators: []validator.List{noNullListElementsValidator{}, feedSubjectKeysWarning{trust: "the trust policy of the role"}},
						Default:    emptyStringListDefault(),
					},
				},
			},
		},
	}
}

type AwsElasticContainerRegistryFeedTypeResourceModel struct {
	AccessKey                         types.String                        `tfsdk:"access_key"`
	Name                              types.String                        `tfsdk:"name"`
	PackageAcquisitionLocationOptions types.List                          `tfsdk:"package_acquisition_location_options"`
	Region                            types.String                        `tfsdk:"region"`
	SecretKey                         types.String                        `tfsdk:"secret_key"`
	SpaceID                           types.String                        `tfsdk:"space_id"`
	OidcAuthentication                *EcrOidcAuthenticationResourceModel `tfsdk:"oidc_authentication"`

	ResourceModel
}

type EcrOidcAuthenticationResourceModel struct {
	SessionDuration types.String `tfsdk:"session_duration"`
	Audience        types.String `tfsdk:"audience"`
	RoleArn         types.String `tfsdk:"role_arn"`
	SubjectKey      types.List   `tfsdk:"subject_keys"`
}
