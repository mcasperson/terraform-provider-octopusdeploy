package schemas

import (
	"context"
	"regexp"
	"time"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	datasourceSchema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const FeatureFlagResourceDescription = "feature flag"

const (
	FeatureFlagResourceName   = "feature_flag"
	FeatureFlagDataSourceName = "feature_flags"
)

// FeatureFlagConditionTypes are the rule condition types the server can
// deserialize. An unrecognised value is a deserialization error rather than a
// domain error, so it is rejected here.
const (
	FeatureFlagConditionTenantIsOneOf           = "tenant-is-one-of"
	FeatureFlagConditionTenantIsNotOneOf        = "tenant-is-not-one-of"
	FeatureFlagConditionTenantHasTag            = "tenant-has-tag"
	FeatureFlagConditionTenantDoesNotHaveTag    = "tenant-does-not-have-tag"
	FeatureFlagConditionContextAttributeIsOneOf = "context-attribute-is-one-of"
	// FeatureFlagConditionContextAttributeIsNotOneOf inverts the match.
	FeatureFlagConditionContextAttributeIsNotOneOf = "context-attribute-is-not-one-of"
	FeatureFlagConditionVersionIsAtLeast           = "version-is-at-least"
	FeatureFlagConditionPercentageByTenant         = "percentage-by-tenant"
	FeatureFlagConditionPercentageByContext        = "percentage-by-context"
)

var FeatureFlagConditionTypes = []string{
	FeatureFlagConditionTenantIsOneOf,
	FeatureFlagConditionTenantIsNotOneOf,
	FeatureFlagConditionTenantHasTag,
	FeatureFlagConditionTenantDoesNotHaveTag,
	FeatureFlagConditionContextAttributeIsOneOf,
	FeatureFlagConditionContextAttributeIsNotOneOf,
	FeatureFlagConditionVersionIsAtLeast,
	FeatureFlagConditionPercentageByTenant,
	FeatureFlagConditionPercentageByContext,
}

// FeatureFlagTriggerTypes are the phase trigger types the server can
// deserialize.
const (
	FeatureFlagTriggerRelativeToPreviousPhase = "relative-to-previous-phase"
	FeatureFlagTriggerAbsoluteDate            = "absolute-date"
)

var FeatureFlagTriggerTypes = []string{
	FeatureFlagTriggerRelativeToPreviousPhase,
	FeatureFlagTriggerAbsoluteDate,
}

// FeatureFlagTriggerDelayUnits are the units accepted by the Unit property of a
// relative-to-previous-phase trigger.
var FeatureFlagTriggerDelayUnits = []string{"Hours", "Days"}

// FeatureFlagPercentageLower, Upper and Step are the bounds Octopus applies to
// the percentage of a percentage-by-tenant or percentage-by-context condition.
const (
	FeatureFlagPercentageLower = 0
	FeatureFlagPercentageUpper = 100
	FeatureFlagPercentageStep  = 10
)

// FeatureFlagSlugPattern is the shape Octopus accepts for a feature flag slug:
// runs of lowercase letters and digits separated by single dashes.
const FeatureFlagSlugPattern = `^[\p{Ll}\p{N}]+(?:-[\p{L}\p{N}]+)*$`

// nonBlankText matches a string holding at least one character that is not
// white space. Octopus refuses the names that hold nothing else, answering
// that the name is required rather than that it is blank.
var nonBlankText = regexp.MustCompile(`\S`)

// FeatureFlagConditionModel is one condition of a feature flag rule. The type
// selects which of the remaining attributes are meaningful; the provider
// rejects a condition that populates an attribute its type does not use. The
// three collections are sets because Octopus keeps them in tables of its own
// and answers them in an order of its own.
type FeatureFlagConditionModel struct {
	Type       types.String `tfsdk:"type"`
	TenantIDs  types.Set    `tfsdk:"tenant_ids"`
	Tags       types.Set    `tfsdk:"tags"`
	Key        types.String `tfsdk:"key"`
	Values     types.Set    `tfsdk:"values"`
	Version    types.String `tfsdk:"version"`
	Percentage types.Int64  `tfsdk:"percentage"`
}

// FeatureFlagRuleModel is one rule of a feature flag phase. A rule matches when
// all of its conditions match.
type FeatureFlagRuleModel struct {
	Name       types.String `tfsdk:"name"`
	Conditions types.List   `tfsdk:"conditions"`
}

// FeatureFlagTriggerModel is one trigger of a feature flag phase, which decides
// when the phase becomes active.
type FeatureFlagTriggerModel struct {
	Type     types.String `tfsdk:"type"`
	EnableAt types.String `tfsdk:"enable_at"`
	Timezone types.String `tfsdk:"timezone"`
	Unit     types.String `tfsdk:"unit"`
	Value    types.Int64  `tfsdk:"value"`
}

// FeatureFlagPhaseModel is one phase of a feature flag within an environment.
// The id, enabled_at and due_at attributes are assigned by Octopus.
type FeatureFlagPhaseModel struct {
	ID        types.String `tfsdk:"id"`
	Name      types.String `tfsdk:"name"`
	IsEnabled types.Bool   `tfsdk:"is_enabled"`
	EnabledAt types.String `tfsdk:"enabled_at"`
	DueAt     types.String `tfsdk:"due_at"`
	Rules     types.List   `tfsdk:"rules"`
	Triggers  types.List   `tfsdk:"triggers"`
}

// FeatureFlagEnvironmentModel is one environment a feature flag is configured
// for, with the rollout phases that environment runs through.
type FeatureFlagEnvironmentModel struct {
	EnvironmentID types.String `tfsdk:"environment_id"`
	IsEnabled     types.Bool   `tfsdk:"is_enabled"`
	Phases        types.List   `tfsdk:"phases"`
}

type FeatureFlagResourceModel struct {
	Created          types.String `tfsdk:"created"`
	DefaultIsEnabled types.Bool   `tfsdk:"default_is_enabled"`
	Description      types.String `tfsdk:"description"`
	Environments     types.List   `tfsdk:"environments"`
	Name             types.String `tfsdk:"name"`
	ProjectID        types.String `tfsdk:"project_id"`
	RolloutGroupID   types.String `tfsdk:"rollout_group_id"`
	Slug             types.String `tfsdk:"slug"`
	SpaceID          types.String `tfsdk:"space_id"`
	Tags             types.Set    `tfsdk:"tags"`

	ResourceModel
}

type FeatureFlagsDataSourceModel struct {
	ID           types.String `tfsdk:"id"`
	IDs          types.List   `tfsdk:"ids"`
	FeatureFlags types.List   `tfsdk:"feature_flags"`
	Name         types.String `tfsdk:"name"`
	PartialName  types.String `tfsdk:"partial_name"`
	ProjectID    types.String `tfsdk:"project_id"`
	Skip         types.Int64  `tfsdk:"skip"`
	SpaceID      types.String `tfsdk:"space_id"`
	Take         types.Int64  `tfsdk:"take"`
}

type FeatureFlagSchema struct{}

var _ EntitySchema = FeatureFlagSchema{}

func (f FeatureFlagSchema) GetResourceSchema() resourceSchema.Schema {
	return resourceSchema.Schema{
		Description: util.GetResourceSchemaDescription(FeatureFlagResourceDescription) +
			" A feature flag belongs to a project and is rolled out to that project's environments through a sequence of phases, each of which targets a subset of tenants, contexts or versions. Only projects that use rule-based feature flags - which is every project created on Octopus 2026.3 and later - can be addressed this way.",
		Attributes: map[string]resourceSchema.Attribute{
			"id": GetIdResourceSchema(),
			"description": resourceSchema.StringAttribute{
				Description: "The description of the feature flag. Octopus keeps at most 1000 characters of it.",
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString(""),
				Validators: []validator.String{
					stringvalidator.LengthAtMost(1000),
				},
			},
			"name": resourceSchema.StringAttribute{
				Description: "The name of the feature flag. Octopus keeps at most 200 characters of it and refuses a name that holds nothing but white space.",
				Required:    true,
				Validators: []validator.String{
					stringvalidator.LengthBetween(1, 200),
					stringvalidator.RegexMatches(nonBlankText, "must hold something other than white space"),
				},
			},
			"space_id": GetSpaceIdResourceSchema(FeatureFlagResourceDescription),
			"created": resourceSchema.StringAttribute{
				Description: "The date and time at which Octopus created the feature flag.",
				Computed:    true,
			},
			"default_is_enabled": resourceSchema.BoolAttribute{
				Description: "Whether the flag is enabled for everything that no phase matches. The create endpoint does not accept this value, so a flag that enables it is created and then updated; Octopus reports it as `false` until that update lands.",
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(false),
			},
			"environments": resourceSchema.ListNestedAttribute{
				Description: "The environments the flag is configured for. Every environment may appear once. An environment with no phases, or with phases none of which is enabled, is on for everyone in it while is_enabled is true - Octopus evaluates such an environment as enabled with nothing to match - so the phases are what narrow a flag down to a cohort.",
				Required:    true,
				NestedObject: resourceSchema.NestedAttributeObject{
					Attributes: map[string]resourceSchema.Attribute{
						"environment_id": resourceSchema.StringAttribute{
							Description: "The ID of the environment this configuration applies to. Octopus accepts static and ephemeral environments only.",
							Required:    true,
						},
						"is_enabled": resourceSchema.BoolAttribute{
							Description: "Whether the flag is enabled in this environment. A disabled environment evaluates to `false` regardless of its phases.",
							Required:    true,
						},
						"phases": resourceSchema.ListNestedAttribute{
							Description: "The rollout phases of the flag in this environment, evaluated in order. Octopus requires at least one rule in every phase, and the enabled phases of an environment must come before its disabled ones. Leaving the phases out, or writing an empty list, configures the environment to be on for everyone while is_enabled is true - the phases are what narrow a flag down to a cohort.",
							Optional:    true,
							Computed:    true,
							NestedObject: resourceSchema.NestedAttributeObject{
								Attributes: map[string]resourceSchema.Attribute{
									"id": resourceSchema.StringAttribute{
										Description: "The ID Octopus assigned to the phase. Re-submitting a phase with its ID keeps its schedule; a phase submitted without one is recreated, which restarts its triggers.",
										Computed:    true,
									},
									"name": resourceSchema.StringAttribute{
										Description: "The name of the phase. Octopus keeps at most 200 characters of it and refuses a name that holds nothing but white space.",
										Required:    true,
										Validators: []validator.String{
											stringvalidator.LengthBetween(1, 200),
											stringvalidator.RegexMatches(nonBlankText, "must hold something other than white space"),
										},
									},
									"is_enabled": resourceSchema.BoolAttribute{
										Description: "Whether the phase is enabled. A disabled phase never matches - unless one of its triggers has already fired: Octopus enables a phase whose trigger has passed when it saves the flag, and the applied flag would no longer match the plan, so the provider refuses a disabled phase whose absolute-date trigger lies in the past before it writes anything. Set this to true once the trigger has fired.",
										Required:    true,
									},
									"enabled_at": resourceSchema.StringAttribute{
										Description: "The date and time at which the phase became active.",
										Computed:    true,
									},
									"due_at": resourceSchema.StringAttribute{
										Description: "The date and time at which an enabled phase whose triggers have not yet fired is due to activate.",
										Computed:    true,
									},
									"rules": resourceSchema.ListNestedAttribute{
										Description: "The rules of the phase. The phase matches when any one of them matches, so a phase needs at least one rule.",
										Optional:    true,
										Computed:    true,
										NestedObject: resourceSchema.NestedAttributeObject{
											Attributes: map[string]resourceSchema.Attribute{
												"name": resourceSchema.StringAttribute{
													Description: "The name of the rule. Octopus keeps at most 200 characters of it and refuses a name that holds nothing but white space.",
													Required:    true,
													Validators: []validator.String{
														stringvalidator.LengthBetween(1, 200),
														stringvalidator.RegexMatches(nonBlankText, "must hold something other than white space"),
													},
												},
												"conditions": resourceSchema.ListNestedAttribute{
													Description: "The conditions of the rule. The rule matches when every condition matches, so a rule needs at least one condition.",
													Required:    true,
													NestedObject: resourceSchema.NestedAttributeObject{
														Attributes: featureFlagConditionResourceAttributes(),
													},
												},
											},
										},
									},
									"triggers": resourceSchema.ListNestedAttribute{
										Description: "The triggers that activate the phase. A phase without triggers activates as soon as the phases before it have run.",
										Optional:    true,
										Computed:    true,
										NestedObject: resourceSchema.NestedAttributeObject{
											Attributes: map[string]resourceSchema.Attribute{
												"type": resourceSchema.StringAttribute{
													Description: "How the trigger decides when the phase activates. Valid values are `relative-to-previous-phase` or `absolute-date`.",
													Required:    true,
													Validators: []validator.String{
														stringvalidator.OneOf(FeatureFlagTriggerTypes...),
													},
												},
												"enable_at": resourceSchema.StringAttribute{
													Description: "The wall-clock date and time at which an `absolute-date` trigger activates the phase, without a UTC marker or offset, for example `2027-06-01T09:30:00`. An `absolute-date` trigger must set this - Octopus reads a missing date as the year 1, which activates the phase at once - and a `relative-to-previous-phase` trigger must not. Octopus keeps the value to millisecond precision; the value in state is the one written here, so a configuration need not spell out the digits itself.",
													Optional:    true,
													Validators: []validator.String{
														stringvalidator.RegexMatches(
															regexp.MustCompile(`^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(\.\d{1,3})?$`),
															"must be an unzoned wall-clock date and time, for example 2027-06-01T09:30:00",
														),
														featureFlagWallClockDateTimeValidator{},
													},
												},
												"timezone": resourceSchema.StringAttribute{
													Description: "The time zone an `absolute-date` trigger interprets `enable_at` in, and a value an `absolute-date` trigger must carry - Octopus refuses one without it. Octopus rewrites the value to its own identifier - `Australia/Sydney` becomes `AUS Eastern Standard Time` - and stores that, so use an identifier from `GET /api/serverstatus/timezones` to keep the configuration identical to the stored value. A `relative-to-previous-phase` trigger must not set this.",
													Optional:    true,
												},
												"unit": resourceSchema.StringAttribute{
													Description: "The unit of a `relative-to-previous-phase` trigger, which must set this - Octopus answers one that omits it with `Hours`, which the plan would hold as a change - and a value an `absolute-date` trigger must not. Valid values are `Hours` or `Days`.",
													Optional:    true,
													Validators: []validator.String{
														stringvalidator.OneOf(FeatureFlagTriggerDelayUnits...),
													},
												},
												"value": resourceSchema.Int64Attribute{
													Description: "The number of `unit`s after the previous phase at which a `relative-to-previous-phase` trigger activates the phase. A `relative-to-previous-phase` trigger must set this to at least 1 - Octopus refuses a delay of zero - and an `absolute-date` trigger must not. The delay must also leave the year 9999, which is the last year a .NET date holds.",
													Optional:    true,
													Validators: []validator.Int64{
														int64validator.AtLeast(0),
														int64validator.AtMost(2147483647),
													},
												},
											},
										},
									},
								},
							},
						},
					},
				},
			},
			"project_id": resourceSchema.StringAttribute{
				Description: "The ID of the project the feature flag belongs to. A flag cannot move between projects, so changing this replaces it.",
				Required:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"rollout_group_id": resourceSchema.StringAttribute{
				Description: "The ID of the rollout group the flag belongs to, in the same project. Flags in one rollout group share a rollout percentage. The group a flag holds is kept while this attribute is left out, so a flag cannot be taken out of its group through this resource; name another group to move it.",
				Optional:    true,
				Computed:    true,
			},
			"slug": resourceSchema.StringAttribute{
				Description: "The slug of the feature flag. Octopus generates one from the name when this is not supplied.",
				Optional:    true,
				Computed:    true,
				Validators: []validator.String{
					stringvalidator.LengthBetween(1, 200),
					stringvalidator.RegexMatches(regexp.MustCompile(FeatureFlagSlugPattern), "must be lowercase letters and numbers separated by single dashes"),
				},
			},
			"tags": util.ResourceSet(types.StringType).
				Description("The tags assigned to the flag, given as canonical tag names such as `Feature Flags/beta-cohort`. The tags must come from a tag set whose scope is `Feature Flag`. Octopus keeps them in a collection of its own and answers them in an order of its own, so the order they are written in here is not significant.").
				Optional().
				Computed().
				Build(),
		},
	}
}

func (f FeatureFlagSchema) GetDatasourceSchema() datasourceSchema.Schema {
	return datasourceSchema.Schema{
		Description: util.GetDataSourceDescription(FeatureFlagResourceDescription + "s of a project. Every flag is returned with the phases, rules and conditions it currently holds, which the collection endpoint does not provide, so each flag on the returned page is read individually"),
		Attributes: map[string]datasourceSchema.Attribute{
			"id":           GetIdDatasourceSchema(true),
			"ids":          GetQueryIDsDatasourceSchema(),
			"name":         GetQueryNameDatasourceSchema(),
			"partial_name": GetQueryPartialNameDatasourceSchema(),
			"skip":         GetQuerySkipDatasourceSchema(),
			"take":         GetQueryTakeDatasourceSchema(),
			"space_id":     GetSpaceIdDatasourceSchema(FeatureFlagResourceDescription, false),
			"project_id": datasourceSchema.StringAttribute{
				Description: "The ID of the project whose feature flags are read. Feature flags are scoped to a project, so this is required.",
				Required:    true,
			},
			"feature_flags": datasourceSchema.ListNestedAttribute{
				Description: "Provides information about the feature flags of a project.",
				Computed:    true,
				NestedObject: datasourceSchema.NestedAttributeObject{
					Attributes: map[string]datasourceSchema.Attribute{
						"id":          GetIdDatasourceSchema(true),
						"description": GetReadonlyDescriptionDatasourceSchema(FeatureFlagResourceDescription),
						"name":        GetReadonlyNameDatasourceSchema(),
						"space_id": datasourceSchema.StringAttribute{
							Description: "The space ID associated with this " + FeatureFlagResourceDescription + ".",
							Computed:    true,
						},
						"created": datasourceSchema.StringAttribute{
							Description: "The date and time at which Octopus created the feature flag.",
							Computed:    true,
						},
						"default_is_enabled": datasourceSchema.BoolAttribute{
							Description: "Whether the flag is enabled for everything that no phase matches.",
							Computed:    true,
						},
						"project_id": datasourceSchema.StringAttribute{
							Description: "The ID of the project the feature flag belongs to.",
							Computed:    true,
						},
						"rollout_group_id": datasourceSchema.StringAttribute{
							Description: "The ID of the rollout group the flag belongs to.",
							Computed:    true,
						},
						"slug": GetSlugDatasourceSchema(FeatureFlagResourceDescription, true),
						"tags": datasourceSchema.ListAttribute{
							Description: "The tags assigned to the flag, as canonical tag names.",
							Computed:    true,
							ElementType: types.StringType,
						},
						"environments": datasourceSchema.ListNestedAttribute{
							Description: "The environments the flag is configured for.",
							Computed:    true,
							NestedObject: datasourceSchema.NestedAttributeObject{
								Attributes: map[string]datasourceSchema.Attribute{
									"environment_id": datasourceSchema.StringAttribute{
										Description: "The ID of the environment this configuration applies to.",
										Computed:    true,
									},
									"is_enabled": datasourceSchema.BoolAttribute{
										Description: "Whether the flag is enabled in this environment.",
										Computed:    true,
									},
									"phases": datasourceSchema.ListNestedAttribute{
										Description: "The rollout phases of the flag in this environment, in evaluation order.",
										Computed:    true,
										NestedObject: datasourceSchema.NestedAttributeObject{
											Attributes: map[string]datasourceSchema.Attribute{
												"id": datasourceSchema.StringAttribute{
													Description: "The ID Octopus assigned to the phase.",
													Computed:    true,
												},
												"name": datasourceSchema.StringAttribute{
													Description: "The name of the phase.",
													Computed:    true,
												},
												"is_enabled": datasourceSchema.BoolAttribute{
													Description: "Whether the phase is enabled.",
													Computed:    true,
												},
												"enabled_at": datasourceSchema.StringAttribute{
													Description: "The date and time at which the phase became active.",
													Computed:    true,
												},
												"due_at": datasourceSchema.StringAttribute{
													Description: "The date and time at which an enabled phase whose triggers have not yet fired is due to activate.",
													Computed:    true,
												},
												"rules": datasourceSchema.ListNestedAttribute{
													Description: "The rules of the phase.",
													Computed:    true,
													NestedObject: datasourceSchema.NestedAttributeObject{
														Attributes: map[string]datasourceSchema.Attribute{
															"name": datasourceSchema.StringAttribute{
																Description: "The name of the rule.",
																Computed:    true,
															},
															"conditions": datasourceSchema.ListNestedAttribute{
																Description: "The conditions of the rule.",
																Computed:    true,
																NestedObject: datasourceSchema.NestedAttributeObject{
																	Attributes: featureFlagConditionDatasourceAttributes(),
																},
															},
														},
													},
												},
												"triggers": datasourceSchema.ListNestedAttribute{
													Description: "The triggers that activate the phase.",
													Computed:    true,
													NestedObject: datasourceSchema.NestedAttributeObject{
														Attributes: map[string]datasourceSchema.Attribute{
															"type": datasourceSchema.StringAttribute{
																Description: "How the trigger decides when the phase activates.",
																Computed:    true,
															},
															"enable_at": datasourceSchema.StringAttribute{
																Description: "The wall-clock date and time at which an `absolute-date` trigger activates the phase.",
																Computed:    true,
															},
															"timezone": datasourceSchema.StringAttribute{
																Description: "The time zone an `absolute-date` trigger interprets `enable_at` in.",
																Computed:    true,
															},
															"unit": datasourceSchema.StringAttribute{
																Description: "The unit of a `relative-to-previous-phase` trigger.",
																Computed:    true,
															},
															"value": datasourceSchema.Int64Attribute{
																Description: "The number of `unit`s after the previous phase at which a `relative-to-previous-phase` trigger activates the phase.",
																Computed:    true,
															},
														},
													},
												},
											},
										},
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

// featureFlagConditionResourceAttributes describes one rule condition. Each
// condition type uses a different subset of these attributes, which is why
// they are all optional here; the provider rejects the combinations Octopus
// would ignore or refuse.
func featureFlagConditionResourceAttributes() map[string]resourceSchema.Attribute {
	return map[string]resourceSchema.Attribute{
		"type": resourceSchema.StringAttribute{
			Description: "The kind of condition. Valid values are `tenant-is-one-of`, `tenant-is-not-one-of`, `tenant-has-tag`, `tenant-does-not-have-tag`, `context-attribute-is-one-of`, `context-attribute-is-not-one-of`, `version-is-at-least`, `percentage-by-tenant` and `percentage-by-context`.",
			Required:    true,
			Validators: []validator.String{
				stringvalidator.OneOf(FeatureFlagConditionTypes...),
			},
		},
		"tenant_ids": util.ResourceSet(types.StringType).
			Description("The IDs of the tenants a `tenant-is-one-of` or `tenant-is-not-one-of` condition matches. Octopus keeps them in a collection of its own, so the order they are written in here is not significant.").
			Optional().
			Build(),
		"tags": util.ResourceSet(types.StringType).
			Description("The canonical names of the tenant tags a `tenant-has-tag` or `tenant-does-not-have-tag` condition matches. Octopus keeps them in a collection of its own, so the order they are written in here is not significant.").
			Optional().
			Build(),
		"key": resourceSchema.StringAttribute{
			Description: "The evaluation-context attribute a `context-attribute-is-one-of` or `context-attribute-is-not-one-of` condition reads.",
			Optional:    true,
		},
		"values": util.ResourceSet(types.StringType).
			Description("The values a `context-attribute-is-one-of` or `context-attribute-is-not-one-of` condition accepts for `key`. Octopus keeps them in a collection of its own, so the order they are written in here is not significant.").
			Optional().
			Build(),
		"version": resourceSchema.StringAttribute{
			Description: "The lowest application version a `version-is-at-least` condition matches, for example `2.1.0`.",
			Optional:    true,
		},
		"percentage": resourceSchema.Int64Attribute{
			Description: "The percentage of tenants or contexts a `percentage-by-tenant` or `percentage-by-context` condition targets, in multiples of ten.",
			Optional:    true,
			Validators: []validator.Int64{
				int64validator.Between(FeatureFlagPercentageLower, FeatureFlagPercentageUpper),
				featureFlagPercentageMultipleValidator{},
			},
		},
	}
}

func featureFlagConditionDatasourceAttributes() map[string]datasourceSchema.Attribute {
	return map[string]datasourceSchema.Attribute{
		"type": datasourceSchema.StringAttribute{
			Description: "The kind of condition.",
			Computed:    true,
		},
		"tenant_ids": datasourceSchema.ListAttribute{
			Description: "The IDs of the tenants the condition matches or excludes.",
			Computed:    true,
			ElementType: types.StringType,
		},
		"tags": datasourceSchema.ListAttribute{
			Description: "The canonical names of the tenant tags the condition matches or excludes.",
			Computed:    true,
			ElementType: types.StringType,
		},
		"key": datasourceSchema.StringAttribute{
			Description: "The evaluation-context attribute the condition reads.",
			Computed:    true,
		},
		"values": datasourceSchema.ListAttribute{
			Description: "The values the condition accepts for `key`.",
			Computed:    true,
			ElementType: types.StringType,
		},
		"version": datasourceSchema.StringAttribute{
			Description: "The lowest application version the condition matches.",
			Computed:    true,
		},
		"percentage": datasourceSchema.Int64Attribute{
			Description: "The percentage of tenants or contexts the condition targets.",
			Computed:    true,
		},
	}
}

// featureFlagWallClockDateTimeValidator rejects an unzoned date and time that
// the regex above lets through but Octopus cannot read: a month that does not
// exist, a day the month does not have, or a year earlier than 1, all of which
// fail the .NET DateTime parse the endpoint runs.
type featureFlagWallClockDateTimeValidator struct{}

func (v featureFlagWallClockDateTimeValidator) Description(_ context.Context) string {
	return "must be a real date and time, no earlier than the year 1"
}

func (v featureFlagWallClockDateTimeValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v featureFlagWallClockDateTimeValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	parsed, err := time.Parse(featureFlagWallClockLayout, req.ConfigValue.ValueString())
	if err != nil || parsed.Year() < 1 {
		resp.Diagnostics.AddAttributeError(req.Path, "invalid date and time",
			"the date and time is not a real one; Octopus reads it as a .NET DateTime and refuses the one that does not exist")
	}
}

// featureFlagWallClockLayout parses an unzoned date and time with or without
// fractional seconds, the shape the enable_at attribute holds.
const featureFlagWallClockLayout = "2006-01-02T15:04:05.999"

// featureFlagPercentageMultipleValidator rejects the percentages Octopus
// refuses, which are the ones that are not a multiple of ten.
type featureFlagPercentageMultipleValidator struct{}

func (v featureFlagPercentageMultipleValidator) Description(_ context.Context) string {
	return "must be a multiple of 10"
}

func (v featureFlagPercentageMultipleValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v featureFlagPercentageMultipleValidator) ValidateInt64(_ context.Context, req validator.Int64Request, resp *validator.Int64Response) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	if req.ConfigValue.ValueInt64()%FeatureFlagPercentageStep != 0 {
		resp.Diagnostics.AddAttributeError(req.Path, "invalid percentage", "a feature flag percentage must be a multiple of 10")
	}
}

// FeatureFlagResourceConditionObjectType is the attribute type of a single
// element of a rule's conditions list on the resource. The collections a
// condition holds are sets: Octopus keeps them in tables of its own and answers
// them in an order of its own, which an ordered list would read as a change.
func FeatureFlagResourceConditionObjectType() map[string]attr.Type {
	return map[string]attr.Type{
		"type":       types.StringType,
		"tenant_ids": types.SetType{ElemType: types.StringType},
		"tags":       types.SetType{ElemType: types.StringType},
		"key":        types.StringType,
		"values":     types.SetType{ElemType: types.StringType},
		"version":    types.StringType,
		"percentage": types.Int64Type,
	}
}

// FeatureFlagResourceRuleObjectType is the attribute type of a single element of
// a phase's rules list on the resource.
func FeatureFlagResourceRuleObjectType() map[string]attr.Type {
	return map[string]attr.Type{
		"name":       types.StringType,
		"conditions": types.ListType{ElemType: types.ObjectType{AttrTypes: FeatureFlagResourceConditionObjectType()}},
	}
}

// FeatureFlagResourcePhaseObjectType is the attribute type of a single element
// of an environment's phases list on the resource. The phases stay a list: their
// order decides the order the rollout runs in.
func FeatureFlagResourcePhaseObjectType() map[string]attr.Type {
	return map[string]attr.Type{
		"id":         types.StringType,
		"name":       types.StringType,
		"is_enabled": types.BoolType,
		"enabled_at": types.StringType,
		"due_at":     types.StringType,
		"rules":      types.ListType{ElemType: types.ObjectType{AttrTypes: FeatureFlagResourceRuleObjectType()}},
		"triggers":   types.ListType{ElemType: types.ObjectType{AttrTypes: FeatureFlagTriggerObjectType()}},
	}
}

// FeatureFlagResourceEnvironmentObjectType is the attribute type of a single
// element of the environments list on the resource.
func FeatureFlagResourceEnvironmentObjectType() map[string]attr.Type {
	return map[string]attr.Type{
		"environment_id": types.StringType,
		"is_enabled":     types.BoolType,
		"phases":         types.ListType{ElemType: types.ObjectType{AttrTypes: FeatureFlagResourcePhaseObjectType()}},
	}
}

// FeatureFlagConditionObjectType is the attribute type of a single element of a
// rule's conditions list. The data source keeps the collections a condition
// holds as lists: it has no configuration to disagree with and its output is
// read positionally.
func FeatureFlagConditionObjectType() map[string]attr.Type {
	return map[string]attr.Type{
		"type":       types.StringType,
		"tenant_ids": types.ListType{ElemType: types.StringType},
		"tags":       types.ListType{ElemType: types.StringType},
		"key":        types.StringType,
		"values":     types.ListType{ElemType: types.StringType},
		"version":    types.StringType,
		"percentage": types.Int64Type,
	}
}

// FeatureFlagRuleObjectType is the attribute type of a single element of a
// phase's rules list.
func FeatureFlagRuleObjectType() map[string]attr.Type {
	return map[string]attr.Type{
		"name":       types.StringType,
		"conditions": types.ListType{ElemType: types.ObjectType{AttrTypes: FeatureFlagConditionObjectType()}},
	}
}

// FeatureFlagTriggerObjectType is the attribute type of a single element of a
// phase's triggers list.
func FeatureFlagTriggerObjectType() map[string]attr.Type {
	return map[string]attr.Type{
		"type":      types.StringType,
		"enable_at": types.StringType,
		"timezone":  types.StringType,
		"unit":      types.StringType,
		"value":     types.Int64Type,
	}
}

// FeatureFlagPhaseObjectType is the attribute type of a single element of an
// environment's phases list.
func FeatureFlagPhaseObjectType() map[string]attr.Type {
	return map[string]attr.Type{
		"id":         types.StringType,
		"name":       types.StringType,
		"is_enabled": types.BoolType,
		"enabled_at": types.StringType,
		"due_at":     types.StringType,
		"rules":      types.ListType{ElemType: types.ObjectType{AttrTypes: FeatureFlagRuleObjectType()}},
		"triggers":   types.ListType{ElemType: types.ObjectType{AttrTypes: FeatureFlagTriggerObjectType()}},
	}
}

// FeatureFlagEnvironmentObjectType is the attribute type of a single element of
// the environments list.
func FeatureFlagEnvironmentObjectType() map[string]attr.Type {
	return map[string]attr.Type{
		"environment_id": types.StringType,
		"is_enabled":     types.BoolType,
		"phases":         types.ListType{ElemType: types.ObjectType{AttrTypes: FeatureFlagPhaseObjectType()}},
	}
}

// FeatureFlagObjectType is the attribute type of a single element of the
// feature_flags list exposed by the data source.
func FeatureFlagObjectType() map[string]attr.Type {
	return map[string]attr.Type{
		"id":                 types.StringType,
		"created":            types.StringType,
		"default_is_enabled": types.BoolType,
		"description":        types.StringType,
		"environments":       types.ListType{ElemType: types.ObjectType{AttrTypes: FeatureFlagEnvironmentObjectType()}},
		"name":               types.StringType,
		"project_id":         types.StringType,
		"rollout_group_id":   types.StringType,
		"slug":               types.StringType,
		"space_id":           types.StringType,
		"tags":               types.ListType{ElemType: types.StringType},
	}
}
