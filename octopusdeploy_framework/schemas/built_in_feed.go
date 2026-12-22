package schemas

import (
	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	datasourceSchema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const BuiltInFeedResourceDescription = "built-in feed"

const (
	BuiltInFeedResourceName   = "built_in_feed"
	BuiltInFeedDataSourceName = "built_in_feed"
)

type BuiltInFeedResourceModel struct {
	DeletePackagesAssociatedWithReleases types.Bool   `tfsdk:"delete_packages_associated_with_releases"`
	DeleteUnreleasedPackagesAfterDays    types.Int64  `tfsdk:"delete_unreleased_packages_after_days"`
	FeedID                               types.String `tfsdk:"feed_id"`
	IsBuiltInRepoSyncEnabled             types.Bool   `tfsdk:"is_built_in_repo_sync_enabled"`
	Name                                 types.String `tfsdk:"name"`
	SpaceID                              types.String `tfsdk:"space_id"`

	ResourceModel
}

type BuiltInFeedDataSourceModel struct {
	DeletePackagesAssociatedWithReleases types.Bool   `tfsdk:"delete_packages_associated_with_releases"`
	DeleteUnreleasedPackagesAfterDays    types.Int64  `tfsdk:"delete_unreleased_packages_after_days"`
	FeedID                               types.String `tfsdk:"feed_id"`
	ID                                   types.String `tfsdk:"id"`
	IsBuiltInRepoSyncEnabled             types.Bool   `tfsdk:"is_built_in_repo_sync_enabled"`
	Name                                 types.String `tfsdk:"name"`
	SpaceID                              types.String `tfsdk:"space_id"`
}

type BuiltInFeedSchema struct{}

var _ EntitySchema = BuiltInFeedSchema{}

func (s BuiltInFeedSchema) GetResourceSchema() resourceSchema.Schema {
	return resourceSchema.Schema{
		Description: "This resource manages the settings of the built-in package repository of a space in Octopus Deploy. " +
			"Octopus creates exactly one built-in feed with every space and offers no way to add or remove one, so this resource adopts the feed of its space and writes the settings to it. " +
			"Destroying this resource leaves the feed and its settings as they are, as the other space-wide settings resources do.",
		Attributes: map[string]resourceSchema.Attribute{
			"delete_packages_associated_with_releases": resourceSchema.BoolAttribute{
				Description: "Whether the retention policy also deletes packages that are associated with releases. Packages associated with a release on the dashboard are always kept. Leaving this out leaves the choice to Octopus, which treats it as not deleting them.",
				Optional:    true,
			},
			"delete_unreleased_packages_after_days": resourceSchema.Int64Attribute{
				Description: "The number of days after which packages that are not used by a release are deleted, which must be at least 1. Leaving this out keeps packages forever. A license that limits package retention rejects values above its limit, and rejects keeping packages forever.",
				Optional:    true,
				Validators: []validator.Int64{
					int64validator.AtLeast(1),
				},
			},
			"feed_id": resourceSchema.StringAttribute{
				Description: "The ID of the built-in feed, for referencing it from steps and package references.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"id": resourceSchema.StringAttribute{
				Description: "The space whose built-in feed this is. A space has exactly one built-in feed, so the feed is addressed by its space, and this resource is imported by the space ID.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"is_built_in_repo_sync_enabled": resourceSchema.BoolAttribute{
				Description: "Whether Octopus periodically re-indexes the package files held on disk into the index of the built-in repository, by queuing a `SynchronizeBuiltInPackageRepositoryIndex` task at most once an hour. Defaults to `false`, which is the value Octopus gives a new space.",
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(false),
			},
			"name": resourceSchema.StringAttribute{
				Description: "The name Octopus gives the built-in feed. It is reported here and not changed.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"space_id": resourceSchema.StringAttribute{
				Description: "The space whose built-in feed this resource manages. Changing it manages the feed of another space rather than moving this one. Leaving it out uses the space the provider is configured with.",
				Optional:    true,
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
		},
	}
}

func (s BuiltInFeedSchema) GetDatasourceSchema() datasourceSchema.Schema {
	return datasourceSchema.Schema{
		Description: "Provides information about the built-in package repository of a space and its retention settings.",
		Attributes: map[string]datasourceSchema.Attribute{
			"delete_packages_associated_with_releases": datasourceSchema.BoolAttribute{
				Description: "Whether the retention policy also deletes packages that are associated with releases, or null when Octopus holds no choice.",
				Computed:    true,
			},
			"delete_unreleased_packages_after_days": datasourceSchema.Int64Attribute{
				Description: "The number of days after which packages that are not used by a release are deleted, or null when packages are kept forever.",
				Computed:    true,
			},
			"feed_id": datasourceSchema.StringAttribute{
				Description: "The ID of the built-in feed.",
				Computed:    true,
			},
			"id": datasourceSchema.StringAttribute{
				Description: "The space whose built-in feed is reported, which is how the feed is addressed.",
				Computed:    true,
			},
			"is_built_in_repo_sync_enabled": datasourceSchema.BoolAttribute{
				Description: "Whether Octopus periodically re-indexes the package files held on disk into the index of the built-in repository.",
				Computed:    true,
			},
			"name": datasourceSchema.StringAttribute{
				Description: "The name of the built-in feed.",
				Computed:    true,
			},
			"space_id": GetSpaceIdDatasourceSchema(BuiltInFeedResourceDescription, false),
		},
	}
}
