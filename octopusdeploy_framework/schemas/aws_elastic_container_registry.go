package schemas

import (
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	datasourceSchema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/listplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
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
		Description: "This resource manages an AWS Elastic Container Registry in Octopus Deploy.",
		Attributes: map[string]resourceSchema.Attribute{
			"access_key": resourceSchema.StringAttribute{
				Optional: true,
				Description: "The AWS access key to use when authenticating against Amazon Web Services. " +
					"An access key pair has to name both this and `secret_key` - an access key with no secret " +
					"key is refused. Octopus trims this as it stores it, so a padded value ends with " +
					"\"Provider produced inconsistent result after apply\".",
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
				},
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"id":                                   GetIdResourceSchema(),
			"name":                                 GetNameResourceSchema(true),
			"package_acquisition_location_options": GetAwsElasticContainerRegistryPackageAcquisitionLocationOptionsResourceSchema(),
			"region": resourceSchema.StringAttribute{
				Required: true,
				Description: "The AWS region where the registry resides. Octopus only requires that this is not " +
					"empty - it is never checked against a list of AWS regions, so a misspelled region is " +
					"stored and only fails when a step pulls an image.",
			},
			"secret_key": resourceSchema.StringAttribute{
				Optional:  true,
				Sensitive: true,
				Description: "The AWS secret key to use when authenticating against Amazon Web Services. " +
					"Octopus never returns a secret, so an import has to write it back with one apply. Leaving " +
					"this out of a configuration that sets `access_key` clears the stored secret and the apply " +
					"is then refused, so an access-key registry always names it.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"space_id": GetSpaceIdResourceSchema(awsElasticContainerRegistryFeedDescription),
			"oidc_authentication": resourceSchema.SingleNestedAttribute{
				Optional: true,
				Description: "Authenticate with the OpenID Connect token Octopus mints for a deployment or a " +
					"runbook run, which assumes the role named by `role_arn`. Only one mode is used: when " +
					"`access_key` is set Octopus ignores this block entirely, though it stays in Terraform " +
					"state.",
				Attributes: map[string]resourceSchema.Attribute{
					"session_duration": resourceSchema.StringAttribute{
						Description: "Assumed role session duration (in seconds), written as a string. Octopus does " +
							"not validate it - a non-numeric value is stored as it was written - and leaving it " +
							"out leaves the server default of 3600.",
						Optional: true,
						Computed: true,
					},
					"audience": resourceSchema.StringAttribute{
						Description: "Audience to use when authenticating against Amazon Web Services.",
						Optional:    true,
						Computed:    true,
						Default:     stringdefault.StaticString(""),
					},
					"role_arn": resourceSchema.StringAttribute{
						Description: "The Amazon Resource Name (ARN) of the role that the caller is assuming. " +
							"Octopus stores this without checking it, against either AWS or the format " +
							"'arn:aws:iam::{sourceAccountId}:role/{roleName}', so a wrong ARN only fails when a " +
							"step pulls an image.",
						Computed: true,
						Optional: true,
						Default:  stringdefault.StaticString(""),
					},
					"subject_keys": GetAwsElasticContainerRegistryOidcSubjectKeysSchema(),
				},
			},
		},
	}
}

// GetAwsElasticContainerRegistryOidcSubjectKeysSchema declares the subject keys
// of an Elastic Container Registry. The read path always answers a list - never
// null - so the attribute has to be Computed for a configuration that leaves it
// out to plan empty rather than fail with "was null, but now cty.ListValEmpty".
func GetAwsElasticContainerRegistryOidcSubjectKeysSchema() resourceSchema.Attribute {
	return resourceSchema.ListAttribute{
		Optional:    true,
		Computed:    true,
		ElementType: types.StringType,
		Description: "Keys to include in a deployment or runbook. Valid options are `space`, `feed`. " +
			"Octopus does not check the names it is given - an unknown key is stored - and answers them in " +
			"the order they were written.",
		PlanModifiers: []planmodifier.List{
			listplanmodifier.UseStateForUnknown(),
		},
	}
}

// GetAwsElasticContainerRegistryPackageAcquisitionLocationOptionsResourceSchema
// declares where Octopus may acquire images from an Elastic Container Registry.
// The server fixes this pair for this feed type, so unlike other feeds it cannot
// be configured.
func GetAwsElasticContainerRegistryPackageAcquisitionLocationOptionsResourceSchema() resourceSchema.Attribute {
	return resourceSchema.ListAttribute{
		Computed:    true,
		Optional:    true,
		ElementType: types.StringType,
		Description: "Where Octopus acquires the images of this feed. Octopus fixes this for an Elastic " +
			"Container Registry to `ExecutionTarget` and `NotAcquired`, because a container image cannot be " +
			"staged on the server, so any other value ends with \"Provider produced inconsistent result " +
			"after apply … new element 1 has appeared\". Leave this out.",
		PlanModifiers: []planmodifier.List{
			listplanmodifier.UseStateForUnknown(),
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
