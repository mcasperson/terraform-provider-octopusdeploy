package schemas

import (
	"context"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const defaultRetentionQuantity = 30

// RetentionWithoutStrategyDefaults fills in the attributes that a release_retention_policy or
// tentacle_retention_policy block leaves out. The defaults depend on each other, because a quantity of 0 and
// should_keep_forever both mean "keep everything". A value stays unknown while the one it depends on is unknown.
func RetentionWithoutStrategyDefaults(quantityToKeep types.Int64, shouldKeepForever types.Bool, unit types.String) (types.Int64, types.Bool, types.String) {
	configuredQuantity := quantityToKeep

	if quantityToKeep.IsNull() {
		switch {
		case shouldKeepForever.IsUnknown():
			quantityToKeep = types.Int64Unknown()
		case shouldKeepForever.ValueBool():
			quantityToKeep = types.Int64Value(0)
		default:
			quantityToKeep = types.Int64Value(defaultRetentionQuantity)
		}
	}

	if shouldKeepForever.IsNull() {
		if configuredQuantity.IsUnknown() {
			shouldKeepForever = types.BoolUnknown()
		} else {
			shouldKeepForever = types.BoolValue(quantityToKeep.ValueInt64() == 0)
		}
	}

	if unit.IsNull() {
		switch {
		case shouldKeepForever.IsUnknown():
			unit = types.StringUnknown()
		case shouldKeepForever.ValueBool():
			// Octopus holds this unit whenever it keeps everything
			unit = types.StringValue(core.RetentionUnitItems)
		default:
			unit = types.StringValue(core.RetentionUnitDays)
		}
	}

	return quantityToKeep, shouldKeepForever, unit
}

func plannedRetentionWithoutStrategy(ctx context.Context, config tfsdk.Config, attribute path.Path, diags *diag.Diagnostics) (types.Int64, types.Bool, types.String) {
	var quantityToKeep types.Int64
	var shouldKeepForever types.Bool
	var unit types.String

	block := attribute.ParentPath()
	diags.Append(config.GetAttribute(ctx, block.AtName("quantity_to_keep"), &quantityToKeep)...)
	diags.Append(config.GetAttribute(ctx, block.AtName("should_keep_forever"), &shouldKeepForever)...)
	diags.Append(config.GetAttribute(ctx, block.AtName("unit"), &unit)...)

	return RetentionWithoutStrategyDefaults(quantityToKeep, shouldKeepForever, unit)
}

const retentionDefaultDescription = "defaults to a value that agrees with the other attributes of the retention policy"

type retentionQuantityPlanModifier struct{}

func (retentionQuantityPlanModifier) Description(context.Context) string {
	return retentionDefaultDescription
}
func (retentionQuantityPlanModifier) MarkdownDescription(context.Context) string {
	return retentionDefaultDescription
}
func (retentionQuantityPlanModifier) PlanModifyInt64(ctx context.Context, req planmodifier.Int64Request, resp *planmodifier.Int64Response) {
	if req.ConfigValue.IsNull() {
		resp.PlanValue, _, _ = plannedRetentionWithoutStrategy(ctx, req.Config, req.Path, &resp.Diagnostics)
	}
}

type retentionKeepForeverPlanModifier struct{}

func (retentionKeepForeverPlanModifier) Description(context.Context) string {
	return retentionDefaultDescription
}
func (retentionKeepForeverPlanModifier) MarkdownDescription(context.Context) string {
	return retentionDefaultDescription
}
func (retentionKeepForeverPlanModifier) PlanModifyBool(ctx context.Context, req planmodifier.BoolRequest, resp *planmodifier.BoolResponse) {
	if req.ConfigValue.IsNull() {
		_, resp.PlanValue, _ = plannedRetentionWithoutStrategy(ctx, req.Config, req.Path, &resp.Diagnostics)
	}
}

type retentionUnitPlanModifier struct{}

func (retentionUnitPlanModifier) Description(context.Context) string {
	return retentionDefaultDescription
}
func (retentionUnitPlanModifier) MarkdownDescription(context.Context) string {
	return retentionDefaultDescription
}
func (retentionUnitPlanModifier) PlanModifyString(ctx context.Context, req planmodifier.StringRequest, resp *planmodifier.StringResponse) {
	if req.ConfigValue.IsNull() {
		_, _, resp.PlanValue = plannedRetentionWithoutStrategy(ctx, req.Config, req.Path, &resp.Diagnostics)
	}
}
