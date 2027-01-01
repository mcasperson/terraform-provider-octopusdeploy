package schemas

import (
	"context"
	"fmt"
	"strings"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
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
				Description: "The name template for the environments that Octopus creates from this channel. Octopus creates an environment for each release when a template is set, and does not when it is left out. Only for a channel of type `EphemeralEnvironment`.",
				Optional:    true,
			},
			"git_reference_rules": resourceSchema.ListAttribute{
				Description: "The Git references that releases of this channel may be created from, as patterns such as `refs/heads/main` or `refs/tags/v*`. A release passes when one of them matches. Octopus compares them with the full name of the reference, so `main` never matches. `*` does not match a `/`, `**` does. Without rules every reference is allowed. Only for version controlled projects.",
				Optional:    true,
				ElementType: types.StringType,
				Validators:  []validator.List{noNullListElementsValidator{}, listvalidator.ValueStringsAre(gitReferencePatternValidator{})},
			},
			"git_resource_rules": resourceSchema.ListNestedAttribute{
				Description: "The Git references that steps of the project may take their files from. A Git dependency without a rule may use every reference. Octopus does not check that the step and the dependency exist, and a rule for one that does not exist never applies. The provider warns about that when the deployment process is stored in Octopus.",
				Optional:    true,
				NestedObject: resourceSchema.NestedAttributeObject{
					Attributes: map[string]resourceSchema.Attribute{
						"id": resourceSchema.StringAttribute{
							Description: "The ID associated with this Git resource rule.",
							Computed:    true,
							Optional:    true,
							PlanModifiers: []planmodifier.String{
								stringplanmodifier.UseNonNullStateForUnknown(),
							},
						},
						"rules": resourceSchema.ListAttribute{
							Description: "The allowed references, as patterns such as `refs/heads/main`. See `git_reference_rules`. At least one is needed.",
							Required:    true,
							ElementType: types.StringType,
							Validators:  []validator.List{listvalidator.SizeAtLeast(1), noNullListElementsValidator{}, listvalidator.ValueStringsAre(gitReferencePatternValidator{})},
						},
						"git_dependency_actions": resourceSchema.ListNestedAttribute{
							Description: "The Git dependencies that these rules apply to. At least one is needed.",
							Required:    true,
							Validators:  []validator.List{listvalidator.SizeAtLeast(1)},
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
				Description: "Whether this is the default channel of the project, which gets the releases that name no channel. `true` takes this over from the channel that had it, so set it for only one channel of a project. When it is left out, the provider does not change it. `false` on the default channel leaves the project without one, and Octopus then uses the first channel by name. Octopus refuses to delete the default channel. When only one other channel is left in the project, a destroy makes that one the default first.",
				Optional:    true,
				Computed:    true,
				PlanModifiers: []planmodifier.Bool{
					boolplanmodifier.UseNonNullStateForUnknown(),
				},
			},
			"lifecycle_id": resourceSchema.StringAttribute{
				Description: "The ID of the lifecycle that the releases of this channel follow. Without one they follow the lifecycle of the project. Not for a channel of type `EphemeralEnvironment`.",
				Optional:    true,
			},
			"name": resourceSchema.StringAttribute{
				Description: "The name of the channel, up to 200 characters. It must be unique in the project and cannot be `all`.",
				Required:    true,
				Validators:  []validator.String{stringvalidator.UTF8LengthAtMost(200), buildInformationTextValidator{"must not be blank or `all`", channelNameProblem}},
			},
			"parent_environment_id": resourceSchema.StringAttribute{
				Description: "The ID of the parent environment. Required for a channel of type `EphemeralEnvironment`, and only allowed there. The provider can read parent environments with `octopusdeploy_parent_environments`, but not create them.",
				Optional:    true,
			},
			"project_id": resourceSchema.StringAttribute{
				Description: "The ID of the project that the channel belongs to. Changing it replaces the channel. Every rule must name a step of the deployment process of this project, so create the steps before the channel.",
				Required:    true,
				Validators:  []validator.String{stringvalidator.LengthAtLeast(1)},
				PlanModifiers: []planmodifier.String{
					replaceUnlessEqualFold("Replaces the channel when the project changes."),
				},
			},
			"custom_field_definitions": resourceSchema.ListNestedAttribute{
				Description: "The custom fields that a release of this channel must have, at most 10.",
				Optional:    true,
				Validators: []validator.List{
					listvalidator.SizeAtMost(10),
				},
				NestedObject: resourceSchema.NestedAttributeObject{
					Attributes: map[string]resourceSchema.Attribute{
						"field_name": resourceSchema.StringAttribute{
							Required:    true,
							Description: "The name of the custom field. It must be unique in the channel, ignoring case.",
							Validators:  []validator.String{buildInformationTextValidator{"must not be blank", blankProblem}},
						},
						"description": resourceSchema.StringAttribute{
							Required:    true,
							Description: "The description of the custom field.",
						},
					},
				},
			},
			"space_id": resourceSchema.StringAttribute{
				Description:   "The ID of the space that holds the channel, such as `Spaces-1`. Defaults to the space of the provider. Changing it replaces the channel.",
				Optional:      true,
				Computed:      true,
				Validators:    []validator.String{buildInformationTextValidator{"must be a space ID", spaceIDProblem}},
				PlanModifiers: []planmodifier.String{spaceIDPlanModifier{}},
			},
			"tenant_tags": resourceSchema.SetAttribute{
				Description: "The tenant tags that limit the channel, as `<tag set name>/<tag name>`. Only tenants with these tags can get its releases. Without tags every tenant can. The tags must exist.",
				Optional:    true,
				ElementType: types.StringType,
				Validators:  []validator.Set{noNullElementsValidator{}, setvalidator.ValueStringsAre(buildInformationTextValidator{"must not be blank", blankProblem})},
			},
			"type": resourceSchema.StringAttribute{
				Description: "The type of the channel, `Lifecycle` (the default) or `EphemeralEnvironment`. Changing it replaces the channel. A project can have only one channel of type `EphemeralEnvironment`. It needs a `parent_environment_id` and has no `lifecycle_id`.",
				Optional:    true,
				Computed:    true,
				Validators:  []validator.String{stringvalidator.OneOfCaseInsensitive("Lifecycle", "EphemeralEnvironment")},
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseNonNullStateForUnknown(),
					replaceUnlessEqualFold("Replaces the channel when the type changes."),
				},
			},
		},
		Blocks: map[string]resourceSchema.Block{
			"rule": resourceSchema.ListNestedBlock{
				Description: "Limits the versions of a package that releases of this channel may contain. A package without a rule may have any version. A rule needs a `version_range`, a `tag` or the `versioning_strategy` `MostRecentlyPublished`, and a version has to pass all that are set. Each package can be in only one rule. Octopus removes a rule when its step is deleted. When Terraform replaces a step, the channel has no rule for it until the next apply, so run a plan after replacing a step.",
				NestedObject: resourceSchema.NestedBlockObject{
					Attributes: map[string]resourceSchema.Attribute{
						"id": resourceSchema.StringAttribute{
							Description: "The ID of the rule. Octopus generates it.",
							Computed:    true,
							Optional:    true,
							PlanModifiers: []planmodifier.String{
								stringplanmodifier.UseNonNullStateForUnknown(),
							},
						},
						"tag": resourceSchema.StringAttribute{
							Description: "A regular expression for the pre-release part of the version. It matches anywhere in that part, so `beta` also allows `alphabeta`. Use `^beta$` for exactly `beta`, and `^$` for versions without a pre-release part. Build metadata is part of the text, as in `beta+123`.",
							Optional:    true,
						},
						"version_range": resourceSchema.StringAttribute{
							Description: "A range of versions in NuGet syntax, or Maven syntax for a package from a Maven feed. `[1.0,2.0)` allows 1.x, but also `2.0.0-beta`, because that comes before 2.0.0. Add `tag = \"^$\"` to refuse pre-releases. `1.0` means 1.0 **or later**. Use `[1.0]` for exactly this version.",
							Optional:    true,
						},
						"version_tag_regex": resourceSchema.StringAttribute{
							Description: "A regular expression for the whole version, such as `^release-`. It matches anywhere in the version. It cannot be the only condition, unless `versioning_strategy` is `MostRecentlyPublished`. Needs a version of Octopus that supports it.",
							Optional:    true,
						},
						"versioning_strategy": resourceSchema.StringAttribute{
							Description: "How Octopus finds the latest version: `SemVer`, which is also what it does without a value, or `MostRecentlyPublished` for the date of publication. Needs a version of Octopus that supports it.",
							Optional:    true,
							Validators:  []validator.String{stringvalidator.OneOfCaseInsensitive("SemVer", ChannelRuleMostRecentlyPublished)},
						},
					},
					Blocks: map[string]resourceSchema.Block{
						"action_package": resourceSchema.ListNestedBlock{
							Description: "The packages that the rule applies to. At least one is needed.",
							NestedObject: resourceSchema.NestedBlockObject{
								Attributes: map[string]resourceSchema.Attribute{
									"deployment_action": resourceSchema.StringAttribute{
										Description: "The name of the step, in the same case. Octopus refuses a step that the deployment process does not have. It does not check this for version controlled projects, where a rule for a step that does not exist never applies.",
										Optional:    true,
									},
									"package_reference": resourceSchema.StringAttribute{
										Description: "The name of the package reference in the step, which is its key in `packages`. Leave it out for the `primary_package`. The provider refuses a reference that the step does not have, because such a rule never applies. Octopus refuses to rename a reference that a rule uses, so remove the rule first, in an apply of its own.",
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

// ChannelRuleMostRecentlyPublished is the versioning strategy that needs neither a range nor a tag.
const ChannelRuleMostRecentlyPublished = "MostRecentlyPublished"

func channelNameProblem(value string) string {
	if strings.EqualFold(strings.TrimSpace(value), "all") {
		return "Octopus does not accept `all` as a name"
	}
	return blankProblem(value)
}

func blankProblem(value string) string {
	if strings.TrimSpace(value) == "" {
		return "it must not be blank"
	}
	return ""
}

// replaceUnlessEqualFold replaces the resource when the value changes in more than its case, which Octopus ignores.
func replaceUnlessEqualFold(description string) planmodifier.String {
	return stringplanmodifier.RequiresReplaceIf(
		func(_ context.Context, req planmodifier.StringRequest, resp *stringplanmodifier.RequiresReplaceIfFuncResponse) {
			resp.RequiresReplace = req.PlanValue.IsUnknown() || !strings.EqualFold(req.PlanValue.ValueString(), req.StateValue.ValueString())
		}, description, description)
}

// gitReferencePatternValidator warns about a pattern that can never match, because Octopus compares it with the full name
// of a reference. Such a rule blocks every release.
type gitReferencePatternValidator struct{}

func (gitReferencePatternValidator) Description(context.Context) string {
	return "must match the full name of a Git reference, such as refs/heads/main"
}

func (v gitReferencePatternValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (gitReferencePatternValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	value := req.ConfigValue.ValueString()
	switch {
	case strings.TrimSpace(value) == "":
		resp.Diagnostics.AddAttributeError(req.Path, "Blank Git reference", "Octopus refuses a blank pattern. Remove it, or use `refs/**` to allow every reference.")
	case !strings.HasPrefix(value, "refs/") && !strings.ContainsAny(value, "*?[{"):
		resp.Diagnostics.AddAttributeWarning(req.Path, "The Git reference never matches",
			fmt.Sprintf("Octopus compares %q with the full name of a reference, such as refs/heads/main or refs/tags/v1, so it matches none.", value))
	}
}
