package schemas

import (
	"context"
	"math"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/defaults"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64default"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/listdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// GetFeedSpaceIdResourceSchema declares the space of a feed. A feed cannot move
// to another space, so changing it replaces the feed.
func GetFeedSpaceIdResourceSchema(resourceDescription string) resourceSchema.Attribute {
	return resourceSchema.StringAttribute{
		Description: "The space ID associated with this " + resourceDescription + ". Changing this replaces the feed.",
		Computed:    true,
		Optional:    true,
		PlanModifiers: []planmodifier.String{
			feedSpaceIDPlanModifier{},
		},
	}
}

type feedSpaceIDPlanModifier struct{}

func (feedSpaceIDPlanModifier) Description(context.Context) string {
	return "Replaces the feed when the space changes."
}

func (m feedSpaceIDPlanModifier) MarkdownDescription(ctx context.Context) string {
	return m.Description(ctx)
}

func (feedSpaceIDPlanModifier) PlanModifyString(_ context.Context, req planmodifier.StringRequest, resp *planmodifier.StringResponse) {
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

// GetDownloadAttemptsResourceSchema carries the limits Octopus has for every feed
// other than a container registry.
func GetDownloadAttemptsResourceSchema() resourceSchema.Attribute {
	return downloadAttemptsResourceSchema(math.MaxInt32)
}

func GetDownloadRetryBackoffSecondsResourceSchema() resourceSchema.Attribute {
	return downloadRetryBackoffSecondsResourceSchema(math.MaxInt32)
}

// GetContainerRegistryDownloadAttemptsResourceSchema carries the limits Octopus
// has for the Docker, Azure and Google container registries.
func GetContainerRegistryDownloadAttemptsResourceSchema() resourceSchema.Attribute {
	return downloadAttemptsResourceSchema(5)
}

func GetContainerRegistryDownloadRetryBackoffSecondsResourceSchema() resourceSchema.Attribute {
	return downloadRetryBackoffSecondsResourceSchema(3600)
}

func downloadAttemptsResourceSchema(maximum int64) resourceSchema.Attribute {
	return resourceSchema.Int64Attribute{
		Default:     int64default.StaticInt64(5),
		Description: "The number of times a deployment should attempt to download a package from this feed before failing.",
		Optional:    true,
		Computed:    true,
		Validators:  []validator.Int64{int64validator.Between(1, maximum)},
	}
}

func downloadRetryBackoffSecondsResourceSchema(maximum int64) resourceSchema.Attribute {
	return resourceSchema.Int64Attribute{
		Default:     int64default.StaticInt64(10),
		Description: "The number of seconds to apply as a linear back off between download attempts.",
		Optional:    true,
		Computed:    true,
		Validators:  []validator.Int64{int64validator.Between(0, maximum)},
	}
}

// getFeedOidcSubjectKeysSchema defaults to an empty list, which is what Octopus
// answers when there are no keys.
func getFeedOidcSubjectKeysSchema(description string) resourceSchema.Attribute {
	return resourceSchema.ListAttribute{
		Optional:    true,
		Computed:    true,
		Description: description,
		ElementType: types.StringType,
		Default:     emptyStringListDefault(),
	}
}

func emptyStringListDefault() defaults.List {
	return listdefault.StaticValue(types.ListValueMust(types.StringType, []attr.Value{}))
}
