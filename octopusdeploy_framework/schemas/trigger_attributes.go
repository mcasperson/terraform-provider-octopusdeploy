package schemas

import (
	"context"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

// getTriggerSpaceIDResourceSchema declares the space of a trigger, which is the
// space of its project.
func getTriggerSpaceIDResourceSchema() resourceSchema.Attribute {
	return resourceSchema.StringAttribute{
		Description:   "The ID of the space that holds the project. Defaults to the space the provider is configured for. Changing this replaces the trigger.",
		Optional:      true,
		Computed:      true,
		Validators:    []validator.String{stringvalidator.LengthAtLeast(1)},
		PlanModifiers: []planmodifier.String{spaceIDPlanModifier{}},
	}
}

func getTriggerProjectIDResourceSchema(description string) resourceSchema.Attribute {
	return resourceSchema.StringAttribute{
		Description: description,
		Required:    true,
		Validators:  []validator.String{stringvalidator.LengthAtLeast(1)},
		PlanModifiers: []planmodifier.String{
			stringplanmodifier.RequiresReplaceIf(
				func(_ context.Context, req planmodifier.StringRequest, resp *stringplanmodifier.RequiresReplaceIfFuncResponse) {
					// Octopus accepts an ID in any case.
					resp.RequiresReplace = req.PlanValue.IsUnknown() || !strings.EqualFold(req.PlanValue.ValueString(), req.StateValue.ValueString())
				},
				"Replaces the trigger when the project changes.",
				"Replaces the trigger when the project changes.",
			),
		},
	}
}
