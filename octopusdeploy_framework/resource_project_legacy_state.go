package octopusdeploy_framework

import (
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// defaultVersioningTemplate is the template Octopus gives a new project.
const defaultVersioningTemplate = "#{Octopus.Version.LastMajor}.#{Octopus.Version.LastMinor}.#{Octopus.Version.NextPatch}"

// dropUnconfiguredLegacyBlocks removes blocks that only hold defaults from a state that 0.22.0 or older wrote. Those
// versions stored the blocks of every project, whether or not the configuration had them. Terraform then plans to remove
// them, and does not let a provider plan a block that the configuration does not have, so the state has to lose them.
// Someone who configured a block with nothing but defaults gets one update that adds it again.
func dropUnconfiguredLegacyBlocks(state *projectResourceModel) {
	// This version stores null, and refuses an empty ID in the configuration.
	if state.ClonedFromProjectID.IsNull() || state.ClonedFromProjectID.IsUnknown() || state.ClonedFromProjectID.ValueString() != "" {
		return
	}

	if onlyHolds(state.ConnectivityPolicy, map[string]string{"skip_machine_behavior": "None"}) {
		state.ConnectivityPolicy = types.ListNull(types.ObjectType{AttrTypes: getConnectivityPolicyAttrTypes()})
	}
	if onlyHolds(state.ReleaseCreationStrategy, nil) {
		state.ReleaseCreationStrategy = types.ListNull(types.ObjectType{AttrTypes: getReleaseCreationStrategyAttrTypes()})
	}
	if onlyHolds(state.VersioningStrategy, map[string]string{"template": defaultVersioningTemplate}) {
		state.VersioningStrategy = types.ListNull(types.ObjectType{AttrTypes: getVersioningStrategyAttrTypes()})
	}
}

// onlyHolds reports whether the list has one block, whose attributes are empty or have the given default.
func onlyHolds(blocks types.List, defaults map[string]string) bool {
	if len(blocks.Elements()) != 1 {
		return false
	}
	block, ok := blocks.Elements()[0].(types.Object)
	if !ok {
		return false
	}
	for name, value := range block.Attributes() {
		if !isEmptyOr(value, defaults[name]) {
			return false
		}
	}
	return true
}

func isEmptyOr(value attr.Value, text string) bool {
	if value.IsNull() {
		return true
	}
	switch value := value.(type) {
	case types.String:
		return value.ValueString() == "" || value.ValueString() == text
	case types.Bool:
		return !value.ValueBool()
	case types.List:
		return len(value.Elements()) == 0
	}
	return false
}
