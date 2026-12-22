package octopusdeploy_framework

import (
	"context"
	"fmt"
	"math"
	"net/http"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/newclient"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/resources"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const builtInFeedType = "BuiltIn"

type builtInFeedResource struct {
	*Config
}

var _ resource.Resource = &builtInFeedResource{}
var _ resource.ResourceWithImportState = &builtInFeedResource{}

func NewBuiltInFeedResource() resource.Resource {
	return &builtInFeedResource{}
}

func (r *builtInFeedResource) Metadata(_ context.Context, _ resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = util.GetTypeName(schemas.BuiltInFeedResourceName)
}

func (r *builtInFeedResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schemas.BuiltInFeedSchema{}.GetResourceSchema()
}

func (r *builtInFeedResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.Config = ResourceConfiguration(req, resp)
}

// ImportState addresses the feed by its space: a space has exactly one built-in
// feed, so the space ID names it unambiguously.
func (r *builtInFeedResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), req.ID)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("space_id"), req.ID)...)
}

// Create adopts the built-in feed Octopus made with the space and writes the
// configured settings to it. There is nothing to create: the feed always exists.
func (r *builtInFeedResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	util.Create(ctx, schemas.BuiltInFeedResourceDescription)

	var plan schemas.BuiltInFeedResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	feed, err := applyBuiltInFeedSettings(r.Client, resolveBuiltInFeedSpaceID(r.Client, plan.SpaceID), &plan)
	if err != nil {
		resp.Diagnostics.AddError("unable to apply built-in feed settings", err.Error())
		return
	}

	var state schemas.BuiltInFeedResourceModel
	flattenBuiltInFeed(feed, &state)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *builtInFeedResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state schemas.BuiltInFeedResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	feed, err := findBuiltInFeed(r.Client, resolveBuiltInFeedSpaceID(r.Client, state.SpaceID))
	if err != nil {
		if apiError, ok := err.(*core.APIError); ok && apiError.StatusCode == http.StatusNotFound {
			// The space itself is gone, and its feed with it.
			resp.State.RemoveResource(ctx)
			return
		}

		resp.Diagnostics.AddError("unable to load built-in feed", err.Error())
		return
	}

	flattenBuiltInFeed(feed, &state)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *builtInFeedResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	util.Update(ctx, schemas.BuiltInFeedResourceDescription)

	var plan schemas.BuiltInFeedResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	feed, err := applyBuiltInFeedSettings(r.Client, resolveBuiltInFeedSpaceID(r.Client, plan.SpaceID), &plan)
	if err != nil {
		resp.Diagnostics.AddError("unable to update built-in feed settings", err.Error())
		return
	}

	var state schemas.BuiltInFeedResourceModel
	flattenBuiltInFeed(feed, &state)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// Delete leaves the feed and its settings in place. Octopus offers no way to
// remove the built-in feed of a space, and, like the other space-wide settings
// resources, this one only stops managing it.
func (r *builtInFeedResource) Delete(ctx context.Context, _ resource.DeleteRequest, _ *resource.DeleteResponse) {
	util.Delete(ctx, schemas.BuiltInFeedResourceDescription)
}

// builtInFeed is the BuiltInFeedResource the feed endpoints read and write. The
// go-octopusdeploy BuiltInFeed types DeleteUnreleasedPackagesAfterDays as an int,
// which cannot carry the null Octopus uses for "keep forever", so the provider
// keeps its own shape.
type builtInFeed struct {
	ID                                   string `json:"Id"`
	Name                                 string `json:"Name"`
	Slug                                 string `json:"Slug,omitempty"`
	SpaceID                              string `json:"SpaceId"`
	FeedType                             string `json:"FeedType"`
	DeleteUnreleasedPackagesAfterDays    *int64 `json:"DeleteUnreleasedPackagesAfterDays"`
	DeletePackagesAssociatedWithReleases *bool  `json:"DeletePackagesAssociatedWithReleases"`
	IsBuiltInRepoSyncEnabled             bool   `json:"IsBuiltInRepoSyncEnabled"`
}

// resolveBuiltInFeedSpaceID falls back to the space the provider client is bound
// to, which Octopus resolves to the default space when none is configured.
func resolveBuiltInFeedSpaceID(client newclient.Client, spaceID types.String) string {
	if !spaceID.IsNull() && !spaceID.IsUnknown() && spaceID.ValueString() != "" {
		return spaceID.ValueString()
	}

	return client.GetSpaceID()
}

func builtInFeedsPath(spaceID string) string {
	return fmt.Sprintf("/api/%s/feeds?feedType=%s&skip=0&take=%d", spaceID, builtInFeedType, math.MaxInt32)
}

func builtInFeedPath(spaceID string, feedID string) string {
	return fmt.Sprintf("/api/%s/feeds/%s", spaceID, feedID)
}

// findBuiltInFeed reads the one built-in feed of a space.
func findBuiltInFeed(client newclient.Client, spaceID string) (*builtInFeed, error) {
	response, err := newclient.Get[resources.Resources[*builtInFeed]](client.HttpSession(), builtInFeedsPath(spaceID))
	if err != nil {
		return nil, err
	}

	return selectBuiltInFeed(spaceID, response.Items)
}

// selectBuiltInFeed picks the built-in feed out of a feed list. The list is
// requested filtered by type already; the type is checked again so that a server
// ignoring the filter cannot have another feed's settings overwritten.
func selectBuiltInFeed(spaceID string, feeds []*builtInFeed) (*builtInFeed, error) {
	for _, feed := range feeds {
		if feed != nil && feed.FeedType == builtInFeedType {
			return feed, nil
		}
	}

	return nil, fmt.Errorf("space %s has no built-in feed", spaceID)
}

// applyBuiltInFeedSettings writes the configured settings to the built-in feed of
// a space and returns the feed as Octopus stored it.
func applyBuiltInFeedSettings(client newclient.Client, spaceID string, model *schemas.BuiltInFeedResourceModel) (*builtInFeed, error) {
	current, err := findBuiltInFeed(client, spaceID)
	if err != nil {
		return nil, err
	}

	request := expandBuiltInFeed(current, model)
	return newclient.Put[builtInFeed](client.HttpSession(), builtInFeedPath(spaceID, current.ID), request)
}

// expandBuiltInFeed composes the modify request. Octopus requires the name and
// keeps the stored slug when a request omits it, so both are sent back
// unchanged; the settings come from the plan, where a null retention period is
// sent as null - which is how Octopus is told to keep packages forever.
func expandBuiltInFeed(current *builtInFeed, model *schemas.BuiltInFeedResourceModel) *builtInFeed {
	return &builtInFeed{
		ID:                                   current.ID,
		Name:                                 current.Name,
		Slug:                                 current.Slug,
		SpaceID:                              current.SpaceID,
		FeedType:                             builtInFeedType,
		DeleteUnreleasedPackagesAfterDays:    builtInFeedInt64(model.DeleteUnreleasedPackagesAfterDays),
		DeletePackagesAssociatedWithReleases: builtInFeedBool(model.DeletePackagesAssociatedWithReleases),
		IsBuiltInRepoSyncEnabled:             model.IsBuiltInRepoSyncEnabled.ValueBool(),
	}
}

func builtInFeedInt64(value types.Int64) *int64 {
	if value.IsNull() || value.IsUnknown() {
		return nil
	}

	v := value.ValueInt64()
	return &v
}

func builtInFeedBool(value types.Bool) *bool {
	if value.IsNull() || value.IsUnknown() {
		return nil
	}

	v := value.ValueBool()
	return &v
}

func flattenBuiltInFeed(feed *builtInFeed, model *schemas.BuiltInFeedResourceModel) {
	model.ID = types.StringValue(feed.SpaceID)
	model.SpaceID = types.StringValue(feed.SpaceID)
	model.FeedID = types.StringValue(feed.ID)
	model.Name = types.StringValue(feed.Name)
	model.IsBuiltInRepoSyncEnabled = types.BoolValue(feed.IsBuiltInRepoSyncEnabled)
	model.DeleteUnreleasedPackagesAfterDays = types.Int64PointerValue(feed.DeleteUnreleasedPackagesAfterDays)
	model.DeletePackagesAssociatedWithReleases = types.BoolPointerValue(feed.DeletePackagesAssociatedWithReleases)
}
