package schemas

import (
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const ChannelResourceDescription = "channel"

type ChannelSchema struct{}

type ChannelModel struct {
	Description                      types.String `tfsdk:"description"`
	EphemeralEnvironmentNameTemplate types.String `tfsdk:"ephemeral_environment_name_template"`
	GitReferenceRules                types.List   `tfsdk:"git_reference_rules"`
	GitResourceRules                 types.List   `tfsdk:"git_resource_rules"`
	IsDefault                        types.Bool   `tfsdk:"is_default"`
	LifecycleId                      types.String `tfsdk:"lifecycle_id"`
	Name                             types.String `tfsdk:"name"`
	ParentEnvironmentID              types.String `tfsdk:"parent_environment_id"`
	ProjectId                        types.String `tfsdk:"project_id"`
	CustomFieldDefinitions           types.List   `tfsdk:"custom_field_definitions"`
	Rule                             types.List   `tfsdk:"rule"`
	SpaceId                          types.String `tfsdk:"space_id"`
	TenantTags                       types.Set    `tfsdk:"tenant_tags"`
	Type                             types.String `tfsdk:"type"`

	ResourceModel
}

func (c ChannelSchema) GetResourceSchema() resourceSchema.Schema {
	return resourceSchema.Schema{
		Description: util.GetResourceSchemaDescription(ChannelResourceDescription),
		Attributes: map[string]resourceSchema.Attribute{
			"id":          GetIdResourceSchema(),
			"description": GetDescriptionResourceSchema(ChannelResourceDescription),
			"ephemeral_environment_name_template": resourceSchema.StringAttribute{
				Description: "The name template for ephemeral environments created from this channel. Only meaningful when `type` is `\"EphemeralEnvironment\"`: Octopus discards it on a `\"Lifecycle\"` channel, so a configuration that names it there ends with `Provider produced inconsistent result after apply … .ephemeral_environment_name_template: … but now null`.",
				Optional:    true,
			},
			"git_reference_rules": resourceSchema.ListAttribute{
				Description: "A list of Git reference rules that constrain which Git refs can be deployed through this channel. Rejected unless the project is version controlled: `Setting Git reference rules is only supported for version controlled projects`.",
				Optional:    true,
				ElementType: types.StringType,
			},
			"git_resource_rules": resourceSchema.ListNestedAttribute{
				Description: "A list of Git resource rules associated with this channel.",
				Optional:    true,
				NestedObject: resourceSchema.NestedAttributeObject{
					Attributes: map[string]resourceSchema.Attribute{
						"id": resourceSchema.StringAttribute{
							Description: "The ID associated with this Git resource rule.",
							Computed:    true,
							Optional:    true,
							PlanModifiers: []planmodifier.String{
								stringplanmodifier.UseStateForUnknown(),
							},
						},
						"rules": resourceSchema.ListAttribute{
							Description: "Git ref rules to apply to the selected Git dependency actions.",
							Optional:    true,
							ElementType: types.StringType,
						},
						"git_dependency_actions": resourceSchema.ListNestedAttribute{
							Description: "A list of Git dependency actions that these Git ref rules apply to.",
							Optional:    true,
							NestedObject: resourceSchema.NestedAttributeObject{
								Attributes: map[string]resourceSchema.Attribute{
									"deployment_action_slug": resourceSchema.StringAttribute{
										Description: "The slug of the deployment action that the Git dependency belongs to.",
										Required:    true,
									},
									"git_dependency_name": resourceSchema.StringAttribute{
										Description: "The name of the Git dependency that these rules apply to. Specify an empty string when the deployment action has a single Git dependency.",
										Required:    true,
									},
								},
							},
						},
					},
				},
			},
			"is_default": resourceSchema.BoolAttribute{
				Description: "Indicates whether this is the default channel for the associated project. Setting it to `true` demotes whichever channel of the project held the flag, and Octopus refuses to delete a channel while it holds it (`You cannot delete the default channel.`), which fails `terraform destroy`. Clearing the flag does not hand it back, so the project can be left with no default channel.",
				Optional:    true,
			},
			"lifecycle_id": resourceSchema.StringAttribute{
				Description: "The lifecycle ID associated with this channel. Must be a lifecycle of the space; Octopus answers `Lifecycle '…' could not be found.` otherwise. Must not be set when `type` is `\"EphemeralEnvironment\"` (`A lifecycle must not be provided for an Ephemeral Environment channel.`).",
				Optional:    true,
			},
			"name": GetNameResourceSchema(true),
			"parent_environment_id": resourceSchema.StringAttribute{
				Description: "The parent environment ID for ephemeral environments. Required when `type` is `\"EphemeralEnvironment\"`, and must name a parent environment - which this provider can read with `octopusdeploy_parent_environments` but not create (`POST /api/{space}/parentEnvironments`). An ordinary environment ID is answered with a bare 404. A project holds at most one ephemeral channel.",
				Optional:    true,
			},
			"project_id": resourceSchema.StringAttribute{
				Description: "The project ID associated with this channel. Every rule must name a step of this project's deployment process, so create the process steps before the channel.",
				Required:    true,
			},
			"custom_field_definitions": resourceSchema.ListNestedAttribute{
				Description: "A list of custom field definitions for this channel. Maximum of 10.",
				Optional:    true,
				Validators: []validator.List{
					listvalidator.SizeAtMost(10),
				},
				NestedObject: resourceSchema.NestedAttributeObject{
					Attributes: map[string]resourceSchema.Attribute{
						"field_name": resourceSchema.StringAttribute{
							Required:    true,
							Description: "The name of the custom field.",
						},
						"description": resourceSchema.StringAttribute{
							Required:    true,
							Description: "The description of the custom field.",
						},
					},
				},
			},
			"space_id": GetSpaceIdResourceSchema(ChannelResourceDescription),
			"tenant_tags": resourceSchema.SetAttribute{
				Description: "A set of tenant tags associated with this channel. Each entry must be the canonical name of a tag the space holds (`<tag set name>/<tag name>`); anything else is refused (`'…' is not a valid tag. Tags must be in the form 'TagSetName/TagName'`, or `Unable to find matching tag from canonical tag name '…'`). The lookup ignores case but Octopus answers the tag set's own spelling, so spell it as the tag set does.",
				Optional:    true,
				ElementType: types.StringType,
			},
			"type": resourceSchema.StringAttribute{
				Description: "The type of channel. Valid values are `\"Lifecycle\"` or `\"EphemeralEnvironment\"`. Defaults to `\"Lifecycle\"`. An ephemeral channel needs `parent_environment_id`, must not name a `lifecycle_id`, and is limited to one per project (`Ephemeral environment channels are limited to one per project.`).",
				Optional:    true,
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
		},
		Blocks: map[string]resourceSchema.Block{
			"rule": resourceSchema.ListNestedBlock{
				Description: "A list of rules associated with this channel. Each rule restricts one package step, and must give either a `version_range` or a `tag` (`Version rules must specify either a version-range or a pre-release tag`). A step may appear in only one rule per channel (`A deployment step can only be defined in one rule per channel`), except where the rules name different `package_reference`s of a step that has named package references.",
				NestedObject: resourceSchema.NestedBlockObject{
					Attributes: map[string]resourceSchema.Attribute{
						"id": resourceSchema.StringAttribute{
							Description: "The ID associated with this channel rule. Generated by Octopus and kept stable across updates.",
							Computed:    true,
							Optional:    true,
							PlanModifiers: []planmodifier.String{
								stringplanmodifier.UseStateForUnknown(),
							},
						},
						"tag": resourceSchema.StringAttribute{
							Description: "A pre-release tag, as an alternative to `version_range`. A rule must give one of the two.",
							Optional:    true,
						},
						"version_range": resourceSchema.StringAttribute{
							Description: "A NuGet version range over the releases of the named package, as an alternative to `tag`. `[1.0.0,2.0.0)` and `[1.0,2.0]` are accepted and stored as written, as is a bare version such as `1.0.0`; anything else is refused (`Version specification syntax was invalid`).",
							Optional:    true,
						},
					},
					Blocks: map[string]resourceSchema.Block{
						"action_package": resourceSchema.ListNestedBlock{
							Description: "The package step this rule applies to. A rule must name at least one, and it must exist in the project's deployment process (`Channel version rule references step '…' which does not exist in the deployment process.`).",
							NestedObject: resourceSchema.NestedBlockObject{
								Attributes: map[string]resourceSchema.Attribute{
									"deployment_action": resourceSchema.StringAttribute{
										Description: "The name of the deployment step, or the ID of its action - Octopus resolves either and answers the step name. The match is case sensitive, and a step the process does not have is refused.",
										Optional:    true,
									},
									"package_reference": resourceSchema.StringAttribute{
										Description: "The name of the package reference within the step. Only steps that allow more than one package have named references; `Octopus.TentaclePackage` and the other primary-package-only step types do not. A reference the step does not have is dropped by Octopus and answered as null, which ends the apply with `Provider produced inconsistent result after apply … .package_reference: … but now null`, so leave this out unless the step really names the reference.",
										Optional:    true,
									},
								},
							},
						},
					},
				},
			},
		},
	}
}
