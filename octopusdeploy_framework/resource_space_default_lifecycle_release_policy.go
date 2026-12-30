package octopusdeploy_framework

import (
	"context"
	"fmt"
	"math"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/retention"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal/errors"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type spaceDefaultLifecycleReleaseRetentionPolicyResource struct {
	*Config
}

// NewSpaceDefaultLifecycleReleaseRetentionPolicyResource creates a new resource for space default lifecycle release retention policies.
func NewSpaceDefaultLifecycleReleaseRetentionPolicyResource() resource.Resource {
	return &spaceDefaultLifecycleReleaseRetentionPolicyResource{}
}

var _ resource.Resource = &spaceDefaultLifecycleReleaseRetentionPolicyResource{}

func (s *spaceDefaultLifecycleReleaseRetentionPolicyResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schemas.SpaceDefaultLifecycleReleaseRetentionPolicySchema{}.GetResourceSchema()
}

func (s *spaceDefaultLifecycleReleaseRetentionPolicyResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	s.Config = ResourceConfiguration(req, resp)
}

// Metadata implements resource.Resource.
func (s *spaceDefaultLifecycleReleaseRetentionPolicyResource) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = util.GetTypeName("space_default_lifecycle_release_retention_policy")
}

// We cannot create via the API; they are created automatically when a space is created and deleted when a space is deleted.
// This create is a reads and updates.
func (s *spaceDefaultLifecycleReleaseRetentionPolicyResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data schemas.SpaceDefaultLifecycleReleaseRetentionPoliciesResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	util.Create(ctx, resourceDescription, data)

	// Read existing policy
	query := retention.SpaceDefaultRetentionPolicyQuery{
		SpaceID:       data.SpaceID.ValueString(),
		RetentionType: retention.LifecycleReleaseRetentionType,
	}
	existingPolicy, err := retention.Get(s.Client, query)
	if err != nil {
		resp.Diagnostics.AddError("Failed to read existing retention policy", err.Error())
		return
	}
	newPolicy, err := buildLifecycleReleaseRetentionPolicy(data, existingPolicy.GetID())
	if err != nil {
		resp.Diagnostics.AddError("Invalid retention policy", err.Error())
		return
	}

	updatedPolicy, err := retention.Update(s.Client, newPolicy)

	if err != nil {
		resp.Diagnostics.AddError("Failed to update retention policy", err.Error())
		return
	}

	updateLifecycleReleasePolicyModelFromResource(&data, updatedPolicy)

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

// Delete implements resource.Resource.
func (s *spaceDefaultLifecycleReleaseRetentionPolicyResource) Delete(context.Context, resource.DeleteRequest, *resource.DeleteResponse) {
	// Deletion is not supported so is no-op.
}

// Read implements resource.Resource.
func (s *spaceDefaultLifecycleReleaseRetentionPolicyResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data schemas.SpaceDefaultLifecycleReleaseRetentionPoliciesResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	query := retention.SpaceDefaultRetentionPolicyQuery{
		SpaceID:       data.SpaceID.ValueString(),
		RetentionType: retention.LifecycleReleaseRetentionType,
	}
	policy, err := retention.Get(s.Client, query)
	if err != nil {
		if errors.IsNotFound(err) {
			// The policy belongs to the space, so it is only missing when the space is
			resp.State.RemoveResource(ctx)
			return
		}

		resp.Diagnostics.AddError("Failed to read retention policy", err.Error())
		return
	}

	updateLifecycleReleasePolicyModelFromResource(&data, policy)

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

// Update implements resource.Resource.
func (s *spaceDefaultLifecycleReleaseRetentionPolicyResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var data, state schemas.SpaceDefaultLifecycleReleaseRetentionPoliciesResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	newPolicy, err := buildLifecycleReleaseRetentionPolicy(data, state.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Invalid retention policy", err.Error())
		return
	}

	updatedPolicy, err := retention.Update(s.Client, newPolicy)

	if err != nil {
		resp.Diagnostics.AddError("Failed to update retention policy", err.Error())
		return
	}
	updateLifecycleReleasePolicyModelFromResource(&data, updatedPolicy)

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

// buildLifecycleReleaseRetentionPolicy validates a planned policy before it is sent.
// The schema validators run at plan, but a value that was unknown then (for
// example a reference to a computed attribute) reaches Create/Update as null
// or out of range; sending it would make Octopus reject the write, or worse,
// store a quantity the plan never showed.
func buildLifecycleReleaseRetentionPolicy(data schemas.SpaceDefaultLifecycleReleaseRetentionPoliciesResourceModel, policyID string) (retention.ISpaceDefaultRetentionPolicy, error) {
	switch data.Strategy.ValueString() {
	case "Forever":
		return retention.NewKeepForeverLifecycleReleaseRetentionPolicy(data.SpaceID.ValueString(), policyID), nil
	case "Count":
		if data.QuantityToKeep.IsNull() || data.QuantityToKeep.IsUnknown() {
			return nil, fmt.Errorf("quantity_to_keep is required when the strategy is 'Count'")
		}
		if data.QuantityToKeep.ValueInt64() < 1 || data.QuantityToKeep.ValueInt64() > math.MaxInt32 {
			return nil, fmt.Errorf("quantity_to_keep must be between 1 and %d, got %d", math.MaxInt32, data.QuantityToKeep.ValueInt64())
		}
		if data.Unit.IsNull() || data.Unit.IsUnknown() {
			return nil, fmt.Errorf("unit is required when the strategy is 'Count'")
		}
		if data.Unit.ValueString() != "Days" && data.Unit.ValueString() != "Items" {
			return nil, fmt.Errorf("unit must be either 'Days' or 'Items', got %q", data.Unit.ValueString())
		}
		return retention.NewCountBasedLifecycleReleaseRetentionPolicy(int(data.QuantityToKeep.ValueInt64()), data.Unit.ValueString(), data.SpaceID.ValueString(), policyID), nil
	default:
		return nil, fmt.Errorf("the strategy must be either 'Forever' or 'Count', got %q", data.Strategy.ValueString())
	}
}

func updateLifecycleReleasePolicyModelFromResource(data *schemas.SpaceDefaultLifecycleReleaseRetentionPoliciesResourceModel, resource *retention.SpaceDefaultRetentionPolicyResource) {
	data.ID = types.StringValue(resource.GetID())
	data.Strategy = types.StringValue(resource.Strategy)
	data.QuantityToKeep = util.Ternary(resource.QuantityToKeep == 0, types.Int64Null(), types.Int64Value(int64(resource.QuantityToKeep)))
	data.Unit = util.Ternary(resource.Unit == "", types.StringNull(), types.StringValue(resource.Unit))
}
