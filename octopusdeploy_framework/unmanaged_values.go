package octopusdeploy_framework

import "github.com/hashicorp/terraform-plugin-framework/types"

// keepUnmanagedList replaces an unknown planned list with the one in the state. An optional and
// computed list is unknown in every update when the configuration leaves it out, and sending
// nothing for it would empty it in Octopus.
func keepUnmanagedList(planned *types.List, state types.List) {
	if planned.IsUnknown() {
		*planned = state
	}
}
