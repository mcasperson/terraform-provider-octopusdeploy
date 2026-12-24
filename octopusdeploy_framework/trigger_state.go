package octopusdeploy_framework

import (
	"context"
	"fmt"
	"strings"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// importFromTriggerSpace sets the attribute to the ID of an entity in the
// provider's space, or to the second part of <space-id>:<id>.
func importFromTriggerSpace(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse, attribute, label, example string) {
	id := req.ID
	if spaceID, entityID, hasSpace := strings.Cut(req.ID, ":"); hasSpace {
		if spaceID == "" || entityID == "" || strings.Contains(entityID, ":") {
			resp.Diagnostics.AddError(
				"Incorrect Import Identifier",
				fmt.Sprintf("Expected import identifier with format: %[1]s or SpaceId:%[1]s (e.g. %[2]s or Spaces-2:%[2]s). Got: %[3]q", label, example, req.ID),
			)
			return
		}
		resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("space_id"), spaceID)...)
		id = entityID
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root(attribute), id)...)
}

// keepIDCase returns current when it differs from the ID Octopus answered only in
// case. Octopus accepts an ID in any case.
func keepIDCase(current types.String, answered string) types.String {
	if !current.IsNull() && !current.IsUnknown() && strings.EqualFold(current.ValueString(), answered) {
		return current
	}
	return types.StringValue(answered)
}

// keepEqualIDSet returns current when Octopus holds the same IDs. Octopus keeps
// them as a set that ignores case, so a repeated ID or another case is lost.
func keepEqualIDSet(current types.List, answered []string) types.List {
	if !current.IsNull() && !current.IsUnknown() {
		members := func(ids []string) map[string]bool {
			set := make(map[string]bool, len(ids))
			for _, id := range ids {
				set[strings.ToLower(id)] = true
			}
			return set
		}
		currentIDs, answeredIDs := members(util.ExpandStringList(current)), members(answered)
		equal := len(currentIDs) == len(answeredIDs)
		for id := range answeredIDs {
			equal = equal && currentIDs[id]
		}
		if equal {
			return current
		}
	}
	return flattenStringList(answered, current)
}
