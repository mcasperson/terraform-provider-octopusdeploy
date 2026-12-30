package schemas

import (
	"math"
	"regexp"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	ds "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	rs "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var spaceDefaultLifecycleTentacleRetentionPolicySpaceIDPattern = regexp.MustCompile(`(?i)^spaces-[0-9]+$`)

type SpaceDefaultLifecycleTentacleRetentionPolicySchema struct{}

// GetDatasourceSchema implements EntitySchema.
func (s SpaceDefaultLifecycleTentacleRetentionPolicySchema) GetDatasourceSchema() ds.Schema {
	return ds.Schema{
		Description: "Provides information about a space's default retention policy for how files on tentacles are retained.",
		Attributes: map[string]ds.Attribute{
			// request
			"space_id": ds.StringAttribute{
				Description: "The ID of the space, in the shape Octopus gives it: Spaces-<number>, in any case.",
				Required:    true,
				Validators: []validator.String{
					stringvalidator.RegexMatches(spaceDefaultLifecycleTentacleRetentionPolicySpaceIDPattern, "must be of the shape Octopus gives a space ID: Spaces-<number>, in any case"),
				},
			},

			// response
			"id": util.ResourceString().Description("The ID of the retention policy.").Computed().Build(),
			"strategy": util.ResourceString().Description("How retention will be set. Valid strategies are `Forever`, and `Count`." +
				"\n  - `strategy = \"Forever\"`, is used if files on tentacles should never be deleted." +
				"\n  - `strategy = \"Count\"`, is used if a specific number of days/releases files on tentacles should be kept for.").Computed().Build(),
			"quantity_to_keep": util.ResourceInt64().Description("The number of days/releases to keep files on tentacles.").Computed().Build(),
			"unit":             util.ResourceString().Description("The unit of quantity to keep. Valid Units are `Days` or `Items`").Computed().Build(),
		},
	}
}

var _ EntitySchema = SpaceDefaultLifecycleTentacleRetentionPolicySchema{}

func (s SpaceDefaultLifecycleTentacleRetentionPolicySchema) GetResourceSchema() rs.Schema {
	return rs.Schema{
		Description: "Manages a space's default retention policy for how files on tentacles are retained. The policy belongs to the space, so destroying this resource leaves the last policy in place; changing `space_id` replaces the resource.",
		Attributes: map[string]rs.Attribute{
			"id": GetIdResourceSchema(),
			"space_id": util.ResourceString().Required().
				Description("The ID of the space, in the shape Octopus gives it: Spaces-<number>, in any case. Changing it replaces the resource, because the policy ID belongs to the old space.").
				PlanModifiers(stringplanmodifier.RequiresReplace()).
				Validators(stringvalidator.RegexMatches(spaceDefaultLifecycleTentacleRetentionPolicySpaceIDPattern, "must be of the shape Octopus gives a space ID: Spaces-<number>, in any case")).
				Build(),
			"strategy": util.ResourceString().Description("How retention will be set. Valid strategies are `Forever`, and `Count`." +
				"\n  - `strategy = \"Forever\"`, is used if files on tentacles should never be deleted." +
				"\n  - `strategy = \"Count\"`, is used if a specific number of days/releases files on tentacles should be kept for.").Required().Validators(stringvalidator.OneOf("Forever", "Count")).Build(),
			// Optional
			"quantity_to_keep": rs.Int64Attribute{
				Description: "The number of days/releases to keep files on tentacles. Octopus stores it as a 32-bit integer, so it must be between 1 and 2147483647.",
				Validators: []validator.Int64{
					int64validator.Between(1, math.MaxInt32),
					NewStrategyAttributeValidator("Count"),
				},
				Optional: true,
			},
			"unit": rs.StringAttribute{
				Description: "The unit of quantity to keep. Valid Units are `Days` or `Items`.",
				Validators: []validator.String{
					stringvalidator.OneOf("Days", "Items"),
					NewStrategyAttributeValidator("Count"),
				},
				Optional: true,
			},
		},
	}
}

type SpaceDefaultLifecycleTentacleRetentionPoliciesResourceModel struct {
	ID             types.String `tfsdk:"id"`
	SpaceID        types.String `tfsdk:"space_id"`
	Strategy       types.String `tfsdk:"strategy"`
	QuantityToKeep types.Int64  `tfsdk:"quantity_to_keep"`
	Unit           types.String `tfsdk:"unit"`
}

type SpaceDefaultLifecycleTentacleRetentionPoliciesDataSourceModel struct {
	ID             types.String `tfsdk:"id"`
	SpaceID        types.String `tfsdk:"space_id"`
	Strategy       types.String `tfsdk:"strategy"`
	QuantityToKeep types.Int64  `tfsdk:"quantity_to_keep"`
	Unit           types.String `tfsdk:"unit"`
}
