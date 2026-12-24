package octopusdeploy_framework

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
)

// recordCreatedEntity writes the identity of an entity that Octopus has just created to the state. Call it before any
// request that follows the create. When such a request fails, Terraform then knows the entity and replaces it in the
// next apply. Without it the entity stays behind in Octopus, and the next apply fails because its name is taken.
//
// The complete state overwrites these values when the create succeeds. spaceID is empty for an entity without a space.
func recordCreatedEntity(ctx context.Context, resp *resource.CreateResponse, id string, spaceID string) {
	if id == "" {
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), id)...)
	if spaceID != "" {
		resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("space_id"), spaceID)...)
	}
}
