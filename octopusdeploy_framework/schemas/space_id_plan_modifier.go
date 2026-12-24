package schemas

import (
	"context"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
)

// spaceIDPlanModifier replaces the resource when its space changes, and keeps the
// space of the state when the configuration does not name one.
type spaceIDPlanModifier struct{}

func (spaceIDPlanModifier) Description(context.Context) string {
	return "Replaces the resource when the space changes."
}

func (m spaceIDPlanModifier) MarkdownDescription(ctx context.Context) string {
	return m.Description(ctx)
}

func (spaceIDPlanModifier) PlanModifyString(_ context.Context, req planmodifier.StringRequest, resp *planmodifier.StringResponse) {
	// Earlier versions stored an empty space for an imported feed, which says nothing about where it is.
	if req.State.Raw.IsNull() || req.Plan.Raw.IsNull() || req.StateValue.ValueString() == "" {
		return
	}
	if req.ConfigValue.IsNull() {
		resp.PlanValue = req.StateValue
		return
	}
	// Octopus accepts a space ID in any case.
	resp.RequiresReplace = req.ConfigValue.IsUnknown() || !strings.EqualFold(req.ConfigValue.ValueString(), req.StateValue.ValueString())
}
