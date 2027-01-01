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

// The retention task subtracts the period from the current date. A period that goes back further than the year 1 (739,975
// days in December 2026) makes the whole task fail, for every kind of retention in the space.
const builtInFeedMaximumDays = 730000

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
			"Octopus creates exactly one built-in feed with every space and refuses to delete it, so this resource adopts the feed of its space and writes the settings to it. " +
			"Every settings attribute is written as the configuration gives it: one that is left out is sent as null rather than left alone, and the plan warns when that replaces a setting while the feed is adopted. " +
			"Manage the feed of a space with one resource: two that give it different settings are refused, unless they use different provider configurations. " +
			"Destroying this resource leaves the feed and its settings as they are, as the other space-wide settings resources do.",
		Attributes: map[string]resourceSchema.Attribute{
			"delete_packages_associated_with_releases": resourceSchema.BoolAttribute{
				Description: "Whether the retention policy may also delete packages that are associated with releases. " +
					"Octopus always keeps the packages its project and runbook dashboards show. With this on it deletes the packages of every other release, which can then no longer be deployed; with this off or absent it also keeps every package a release or runbook snapshot references, so only packages no release uses are deleted. " +
					"It does nothing, and the plan gives a warning, while `delete_unreleased_packages_after_days` is left out, because with no retention period Octopus runs no cleanup at all.",
				Optional: true,
			},
			"delete_unreleased_packages_after_days": resourceSchema.Int64Attribute{
				Description: "The number of days after which packages that are not used by a release are deleted, from 1 to 730000. " +
					"Octopus also stores longer periods, but from about 739,000 days its retention task fails before it cleans up packages, build information and events. " +
					"The period also applies to build information: Octopus deletes the records of packages in the built-in feed that no release uses after the same number of days, even when `delete_packages_associated_with_releases` is `true`. " +
					"Leaving this out sends null, which makes Octopus keep packages forever - it does not leave an existing policy alone, and Octopus seeds a new space with the retention period its licence allows, 90 days on a trial licence. " +
					"A licence that limits package retention rejects values above its limit, and rejects keeping packages forever.",
				Optional: true,
				Validators: []validator.Int64{
					int64validator.Between(1, builtInFeedMaximumDays),
				},
			},
			"feed_id": resourceSchema.StringAttribute{
				Description: "The ID of the built-in feed, for referencing it from steps and package references. " +
					"A space created by an older Octopus reports `feeds-builtin`, one created recently a normal `Feeds-…` ID. " +
					"If the space holds more than one built-in feed - the portal never offers one, but the API creates it - this resource manages the one that Octopus takes the package retention from, which is the one whose ID comes first as text, and the plan gives a warning.",
				Computed: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseNonNullStateForUnknown(),
				},
			},
			"id": resourceSchema.StringAttribute{
				Description: "The space whose built-in feed this is. A space has exactly one built-in feed, so the feed is addressed by its space, and this resource is imported by the space ID.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseNonNullStateForUnknown(),
				},
			},
			"is_built_in_repo_sync_enabled": resourceSchema.BoolAttribute{
				Description: "Whether Octopus re-indexes the package files held on disk into the index of the built-in repository when it starts. About five minutes after a server node starts, it queues a `SynchronizeBuiltInPackageRepositoryIndex` task, unless one was queued in the last hour or the task queue of the space is stopped. Turning this on therefore does nothing until Octopus restarts. Defaults to `false`, which is the value Octopus gives a new space.",
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(false),
			},
			"name": resourceSchema.StringAttribute{
				Description: "The name Octopus gives the built-in feed - `Octopus Server (built-in)` unless someone has renamed it. It is reported here and never changed, because this resource always writes back the name it read; another client can rename the feed through the same endpoint, and that rename is reported here.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseNonNullStateForUnknown(),
				},
			},
			"space_id": resourceSchema.StringAttribute{
				Description:   "The space whose built-in feed this resource manages. Changing it manages the feed of another space rather than moving this one. Leaving it out uses the space the provider is configured with, and keeps the space already managed once there is one.",
				Optional:      true,
				Computed:      true,
				Validators:    []validator.String{buildInformationTextValidator{"must be a space ID", spaceIDProblem}},
				PlanModifiers: []planmodifier.String{spaceIDPlanModifier{}},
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
				Description: "Whether Octopus re-indexes the package files held on disk into the index of the built-in repository when it starts.",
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
