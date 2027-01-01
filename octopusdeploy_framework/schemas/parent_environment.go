package schemas

import (
	"context"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/environments/v2/environments"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas/planmodifiers"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	datasourceSchema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const ParentEnvironmentResourceDescription = "parent environment"

// parentEnvironmentResourceSchemaDescription documents what the measured Octopus behaviour adds to the
// generic description: the lifecycle the create side effect leaves behind, and the fact that names are
// unique across every kind of environment in the space.
const parentEnvironmentResourceSchemaDescription = "This resource manages parent environments in Octopus Deploy. A parent environment cannot be deployed to; it provides values and scoping to its child ephemeral environments. Creating a parent environment also creates an ephemeral environment lifecycle with the same name, and destroying the parent environment removes that lifecycle; the lifecycle is a separate document the lifecycles API does not list, so it cannot be managed independently. Environment names are unique within a space across every kind of environment (parent, static and ephemeral), ignoring case, so a name already used by a static environment is refused. Octopus trims the surrounding whitespace from the name, description and slug as it stores them and answers the trimmed value, so the provider refuses a padded name, description or slug while planning."

type ParentEnvironmentSchema struct{}

var _ EntitySchema = ParentEnvironmentSchema{}

type ParentEnvironmentModel struct {
	Name                        types.String `tfsdk:"name"`
	SpaceID                     types.String `tfsdk:"space_id"`
	Description                 types.String `tfsdk:"description"`
	Slug                        types.String `tfsdk:"slug"`
	UseGuidedFailure            types.Bool   `tfsdk:"use_guided_failure"`
	AutomaticDeprovisioningRule types.Object `tfsdk:"automatic_deprovisioning_rule"`
	SortOrder                   types.Int64  `tfsdk:"sort_order"`

	ResourceModel
}

type AutomaticDeprovisioningRuleModel struct {
	Days  types.Int64 `tfsdk:"days"`
	Hours types.Int64 `tfsdk:"hours"`
}

// parentEnvironmentAutomaticDeprovisioningRuleAttributeTypes are the attribute types of the
// automatic deprovisioning rule nested object.
func parentEnvironmentAutomaticDeprovisioningRuleAttributeTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"days":  types.Int64Type,
		"hours": types.Int64Type,
	}
}

// parentEnvironmentAutomaticDeprovisioningRuleDefault is the rule Octopus stores when a parent
// environment is created or modified without one: AutomaticDeprovisioningRule.Default in the server
// source is 7 days and 0 hours. The plan modifier plans this value when the configuration leaves
// the rule out, so the plan matches what the API answers and the resource converges.
func parentEnvironmentAutomaticDeprovisioningRuleDefault() types.Object {
	return util.ObjectValue(
		parentEnvironmentAutomaticDeprovisioningRuleAttributeTypes(),
		map[string]attr.Value{
			"days":  types.Int64Value(7),
			"hours": types.Int64Value(0),
		},
	)
}

func (p ParentEnvironmentSchema) GetDatasourceSchema() datasourceSchema.Schema {
	return datasourceSchema.Schema{
		Attributes: map[string]datasourceSchema.Attribute{
			// request
			"space_id":     GetSpaceIdDatasourceSchema(ParentEnvironmentResourceDescription, false),
			"ids":          GetQueryIDsDatasourceSchema(),
			"partial_name": GetQueryPartialNameDatasourceSchema(),
			"name":         GetQueryNameDatasourceSchema(),
			"skip":         GetQuerySkipDatasourceSchema(),
			"take":         GetQueryTakeDatasourceSchema(),

			// response
			"id": GetIdDatasourceSchema(true),
			"parent_environments": datasourceSchema.ListNestedAttribute{
				Computed:    true,
				Description: "A list of parent environments that match the filter(s).",
				NestedObject: datasourceSchema.NestedAttributeObject{
					Attributes: map[string]datasourceSchema.Attribute{
						"id":          GetIdDatasourceSchema(true),
						"space_id":    GetSpaceIdDatasourceSchema(ParentEnvironmentResourceDescription, true),
						"name":        GetReadonlyNameDatasourceSchema(),
						"slug":        GetSlugDatasourceSchema(ParentEnvironmentResourceDescription, true),
						"description": GetDescriptionDatasourceSchema(ParentEnvironmentResourceDescription),
						"use_guided_failure": datasourceSchema.BoolAttribute{
							Description: "Indicates whether guided failure mode is enabled for this parent environment.",
							Computed:    true,
						},
						"automatic_deprovisioning_rule": datasourceSchema.SingleNestedAttribute{
							Description: "Automatic deprovisioning rule for the environment.",
							Computed:    true,
							Attributes: map[string]datasourceSchema.Attribute{
								"days": datasourceSchema.Int64Attribute{
									Description: "Number of days to wait before deprovisioning.",
									Computed:    true,
								},
								"hours": datasourceSchema.Int64Attribute{
									Description: "Number of hours to wait before deprovisioning.",
									Computed:    true,
								},
							},
						},
					},
				},
			},
		},
	}
}

func (p ParentEnvironmentSchema) GetResourceSchema() schema.Schema {
	name := GetNameResourceSchema(true).(schema.StringAttribute)
	name.Description = "The name of this parent environment. Octopus trims the surrounding whitespace from it, validates it as a path segment and refuses a name of more than 50 characters counted in UTF-16 code units, and names are unique within a space across every kind of environment ignoring case, so the provider refuses a blank, padded, over-long or invalid name while planning."
	name.Validators = []validator.String{parentEnvironmentNameValidator{}}

	description := GetDescriptionResourceSchema(ParentEnvironmentResourceDescription).(schema.StringAttribute)
	description.Validators = []validator.String{parentEnvironmentDescriptionValidator{}}

	spaceID := util.ResourceString().
		Description("The space ID associated with this parent environment. Octopus cannot move a parent environment to another space, so changing it replaces the parent environment; a space ID that differs only in case is kept as written.").
		Required().
		PlanModifiers(replaceUnlessEqualFold("Replaces the parent environment when the space changes.")).
		Build()

	return schema.Schema{
		Description: parentEnvironmentResourceSchemaDescription,
		Attributes: map[string]schema.Attribute{
			"id":          GetIdResourceSchema(),
			"space_id":    spaceID,
			"name":        name,
			"description": description,
			"slug": util.ResourceString().
				Description("The human-readable unique identifier for the parent environment. Octopus derives one from the name when this is left out, refuses a slug that holds anything but lower-case letters, numbers and dashes between them, and stores slugs up to 210 characters; a longer slug fails with a database truncation error, so the provider refuses one while planning.").
				Optional().
				Computed().
				Validators(parentEnvironmentSlugValidator{}).
				PlanModifiers(stringplanmodifier.UseNonNullStateForUnknown()).
				Build(),
			"use_guided_failure": util.ResourceBool().
				Description("Indicates whether guided failure mode is enabled for this parent environment. Octopus resets it to false when an update leaves it out, so a configuration that manages it should keep naming it.").
				Optional().
				Computed(). // Allow it to be computed by the API
				PlanModifiers(boolplanmodifier.UseNonNullStateForUnknown()).
				Build(),
			// AutomaticDeprovisioningRule is a nested attribute with days and hours
			"automatic_deprovisioning_rule": schema.SingleNestedAttribute{
				Description: "The automatic deprovisioning rule for the parent environment: how long an ephemeral environment created under it waits before being deprovisioned. A rule of 0 days and 0 hours means the environment never expires. Octopus resets the rule to its default of 7 days and 0 hours when a create or update leaves it out, so a configuration that manages it should keep naming it.",
				Optional:    true,
				Computed:    true,
				Attributes: map[string]schema.Attribute{
					"days": schema.Int64Attribute{
						Description: "Number of whole days to wait before deprovisioning. Must not be negative.",
						Optional:    true,
						Computed:    true,
						Validators: []validator.Int64{
							int64validator.AtLeast(0),
						},
					},
					"hours": schema.Int64Attribute{
						Description: "Number of hours to wait before deprovisioning, in addition to the days. Must be between 0 and 23.",
						Optional:    true,
						Computed:    true,
						Validators: []validator.Int64{
							int64validator.Between(0, 23),
						},
					},
				},
				PlanModifiers: []planmodifier.Object{
					planmodifiers.AllowApiDefaultObject(parentEnvironmentAutomaticDeprovisioningRuleDefault()),
				},
			},
			"sort_order": util.ResourceInt64().
				Description("The sort order of this parent environment, which places it in the environment list. Octopus counts sort order across parent and static environments and assigns a new parent environment the highest number when it is created, ignoring the value sent, so the provider writes the configured value with a follow-up update after the create. Must not be negative.").
				Optional().
				Computed().
				Validators(int64validator.AtLeast(0)).
				PlanModifiers(int64planmodifier.UseNonNullStateForUnknown()).
				Build(),
		},
	}
}

func MapFromParentEnvironment(ctx context.Context, environment *environments.Environment) ParentEnvironmentTypeResourceModel {
	var env ParentEnvironmentTypeResourceModel
	env.ID = types.StringValue(environment.ID)
	env.SpaceID = types.StringValue(environment.SpaceID)
	env.Slug = types.StringValue(environment.Slug)
	env.Name = types.StringValue(environment.Name)
	env.Description = types.StringValue(environment.Description)
	env.SortOrder = types.Int64Value(int64(environment.SortOrder))
	env.UseGuidedFailure = types.BoolValue(environment.UseGuidedFailure)
	env.Type = types.StringValue(environment.Type)

	env.EnvironmentTags, _ = types.SetValueFrom(ctx, types.StringType, environment.EnvironmentTags)

	return env
}

type ParentEnvironmentTypeResourceModel struct {
	Slug             types.String `tfsdk:"slug"`
	Name             types.String `tfsdk:"name"`
	Description      types.String `tfsdk:"description"`
	SortOrder        types.Int64  `tfsdk:"sort_order"`
	UseGuidedFailure types.Bool   `tfsdk:"use_guided_failure"`
	SpaceID          types.String `tfsdk:"space_id"`
	EnvironmentTags  types.Set    `tfsdk:"environment_tags"`
	Type             types.String `tfsdk:"type"`

	ResourceModel
}

// ParentEnvironmentDatasourceObjectType returns the attribute types for the parent environment datasource nested objects.
func ParentEnvironmentDatasourceObjectType() map[string]attr.Type {
	return map[string]attr.Type{
		"id":                 types.StringType,
		"space_id":           types.StringType,
		"name":               types.StringType,
		"slug":               types.StringType,
		"description":        types.StringType,
		"use_guided_failure": types.BoolType,
		"automatic_deprovisioning_rule": types.ObjectType{
			AttrTypes: map[string]attr.Type{
				"days":  types.Int64Type,
				"hours": types.Int64Type,
			},
		},
	}
}

// ParentEnvironmentDatasourceModel is the model for parent environment items in the datasource response.
type ParentEnvironmentDatasourceModel struct {
	ID                          types.String `tfsdk:"id"`
	SpaceID                     types.String `tfsdk:"space_id"`
	Name                        types.String `tfsdk:"name"`
	Slug                        types.String `tfsdk:"slug"`
	Description                 types.String `tfsdk:"description"`
	UseGuidedFailure            types.Bool   `tfsdk:"use_guided_failure"`
	AutomaticDeprovisioningRule types.Object `tfsdk:"automatic_deprovisioning_rule"`
}

// MapFromParentEnvironmentForDatasource maps an API environment to a datasource model.
func MapFromParentEnvironmentForDatasource(ctx context.Context, environment *environments.Environment) ParentEnvironmentDatasourceModel {
	adrAttrTypes := map[string]attr.Type{
		"days":  types.Int64Type,
		"hours": types.Int64Type,
	}

	return ParentEnvironmentDatasourceModel{
		ID:                          types.StringValue(environment.ID),
		SpaceID:                     types.StringValue(environment.SpaceID),
		Name:                        types.StringValue(environment.Name),
		Slug:                        types.StringValue(environment.Slug),
		Description:                 types.StringValue(environment.Description),
		UseGuidedFailure:            types.BoolValue(environment.UseGuidedFailure),
		AutomaticDeprovisioningRule: types.ObjectNull(adrAttrTypes),
	}
}
