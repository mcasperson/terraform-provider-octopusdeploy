// Package planmodifiers contains custom plan modifiers for the Terraform provider.
package planmodifiers

import (
	"context"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
)

// OrderInsensitiveList returns a plan modifier that ignores the order of the elements in a list,
// and how often each one is repeated. Octopus keeps variable scopes as sets, so it answers them
// sorted and without duplicates.
func OrderInsensitiveList() planmodifier.List {
	return orderInsensitiveListModifier{}
}

type orderInsensitiveListModifier struct{}

func (m orderInsensitiveListModifier) Description(_ context.Context) string {
	return "Ignores order and repetition differences between planned and actual list values"
}

func (m orderInsensitiveListModifier) MarkdownDescription(ctx context.Context) string {
	return m.Description(ctx)
}

func (m orderInsensitiveListModifier) PlanModifyList(ctx context.Context, req planmodifier.ListRequest, resp *planmodifier.ListResponse) {
	// If the plan value is null or unknown, no changes needed
	if req.PlanValue.IsNull() || req.PlanValue.IsUnknown() {
		return
	}

	// If the state value is null, this is a create operation, no changes needed
	if req.StateValue.IsNull() {
		return
	}

	// If the state value is unknown, no changes needed
	if req.StateValue.IsUnknown() {
		return
	}

	// Convert both lists to string slices for comparison
	planStrings := util.ExpandStringList(req.PlanValue)
	stateStrings := util.ExpandStringList(req.StateValue)

	// If the members match, keep the current state value to prevent drift
	if util.SameMembers(planStrings, stateStrings) {
		resp.PlanValue = req.StateValue
	}
}
