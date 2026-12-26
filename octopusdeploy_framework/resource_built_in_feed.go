package octopusdeploy_framework

import (
	"context"
	"fmt"
	"math"
	"regexp"
	"strings"
	"sync"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/newclient"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/resources"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal/errors"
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
var _ resource.ResourceWithModifyPlan = &builtInFeedResource{}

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

var builtInFeedLock sync.Mutex

var builtInFeedImportID = regexp.MustCompile(`^(?i:Spaces)-[0-9]+$`)

// ImportState addresses the feed by its space: a space has exactly one built-in
// feed, so the space ID names it unambiguously. Anything else could change the
// path of the request and import the feed of another space.
func (r *builtInFeedResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	if !builtInFeedImportID.MatchString(req.ID) {
		resp.Diagnostics.AddError("Incorrect Import Identifier", fmt.Sprintf("Expected the ID of the space that holds the built-in feed, such as Spaces-1. Got: %q", req.ID))
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), req.ID)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("space_id"), req.ID)...)
}

// ModifyPlan refuses two resources that give one feed different settings, and warns about what the plan cannot show.
func (r *builtInFeedResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if r.Config == nil || r.Client == nil || req.Plan.Raw.IsNull() {
		return
	}
	var plan, config, state schemas.BuiltInFeedResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	adopts := req.State.Raw.IsNull()
	if !adopts {
		resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	}
	if resp.Diagnostics.HasError() {
		return
	}

	if plan.DeletePackagesAssociatedWithReleases.ValueBool() && plan.DeleteUnreleasedPackagesAfterDays.IsNull() {
		resp.Diagnostics.AddAttributeWarning(path.Root("delete_packages_associated_with_releases"), "Setting Has No Effect",
			"Octopus keeps every package forever while delete_unreleased_packages_after_days is left out, so it does not delete the packages of releases either.")
	}

	// A space ID that is not known yet belongs to a space that does not exist.
	if config.SpaceID.IsUnknown() {
		return
	}
	spaceID := resolveBuiltInFeedSpaceID(r.Client, plan.SpaceID)
	if err := r.claimBuiltInFeed(spaceID, &plan); err != nil {
		resp.Diagnostics.AddError("Conflicting Built-In Feed Settings", err.Error())
		return
	}

	// A failure here is reported by the read or the write.
	feeds, err := listBuiltInFeeds(r.Client, spaceID)
	if err != nil {
		return
	}
	current, err := selectBuiltInFeed(spaceID, feeds)
	if err != nil {
		return
	}
	if len(feeds) > 1 {
		others := []string{}
		for _, feed := range feeds {
			if feed != current {
				others = append(others, fmt.Sprintf("%s (%s)", feed.ID, feed.Name))
			}
		}
		resp.Diagnostics.AddWarning("More Than One Built-In Feed", fmt.Sprintf(
			"Space %s holds %d built-in feeds. Octopus takes the package retention from %s (%s), so this resource manages that one. It ignores %s. Octopus can't delete a built-in feed.",
			spaceID, len(feeds), current.ID, current.Name, strings.Join(others, ", ")))
	}
	if adopts || !strings.EqualFold(spaceID, state.SpaceID.ValueString()) {
		if replaced := replacedBuiltInFeedSettings(current, &config); len(replaced) > 0 {
			resp.Diagnostics.AddWarning("Existing Built-In Feed Settings Are Replaced", fmt.Sprintf(
				"The built-in feed of space %s has settings that the configuration leaves out, and the apply replaces them: %s. To keep a setting, add it to the configuration.",
				spaceID, strings.Join(replaced, "; ")))
		}
	}
}

// replacedBuiltInFeedSettings describes what an adoption changes without the configuration naming it.
func replacedBuiltInFeedSettings(current *builtInFeed, config *schemas.BuiltInFeedResourceModel) []string {
	replaced := []string{}
	if current.DeleteUnreleasedPackagesAfterDays != nil && config.DeleteUnreleasedPackagesAfterDays.IsNull() {
		replaced = append(replaced, fmt.Sprintf("delete_unreleased_packages_after_days is %d, and packages will be kept forever", *current.DeleteUnreleasedPackagesAfterDays))
	}
	if current.DeletePackagesAssociatedWithReleases != nil && *current.DeletePackagesAssociatedWithReleases && config.DeletePackagesAssociatedWithReleases.IsNull() {
		replaced = append(replaced, "delete_packages_associated_with_releases is true, and will be removed")
	}
	if current.IsBuiltInRepoSyncEnabled && config.IsBuiltInRepoSyncEnabled.IsNull() {
		replaced = append(replaced, "is_built_in_repo_sync_enabled is true, and will be false")
	}
	return replaced
}

// builtInFeedSettings are the settings that one resource gives a feed.
type builtInFeedSettings struct {
	days, deleteAssociated, sync string
}

// claimBuiltInFeed refuses two resources that give one feed different settings. They would otherwise undo each other in
// every apply, without an error. Settings that are not known yet are claimed when they are written.
func (r *builtInFeedResource) claimBuiltInFeed(spaceID string, plan *schemas.BuiltInFeedResourceModel) error {
	if plan.DeleteUnreleasedPackagesAfterDays.IsUnknown() || plan.DeletePackagesAssociatedWithReleases.IsUnknown() || plan.IsBuiltInRepoSyncEnabled.IsUnknown() {
		return nil
	}
	settings := builtInFeedSettings{
		plan.DeleteUnreleasedPackagesAfterDays.String(),
		// Octopus treats null as false.
		fmt.Sprint(plan.DeletePackagesAssociatedWithReleases.ValueBool()),
		plan.IsBuiltInRepoSyncEnabled.String(),
	}
	if claimed, found := r.Config.builtInFeedClaims.LoadOrStore(strings.ToLower(spaceID), settings); found && claimed != settings {
		return fmt.Errorf("another resource gives the built-in feed of space %s different settings. A space has one built-in feed, so manage it with one resource", spaceID)
	}
	return nil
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

	feed, err := r.write(&plan)
	if err != nil {
		resp.Diagnostics.AddError("unable to apply built-in feed settings", err.Error())
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, plannedBuiltInFeedState(feed, &plan))...)
}

func (r *builtInFeedResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state schemas.BuiltInFeedResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	feed, err := findBuiltInFeed(r.Client, resolveBuiltInFeedSpaceID(r.Client, state.SpaceID))
	if err != nil {
		if errors.IsNotFound(err) {
			// The space itself is gone, and its feed with it.
			resp.State.RemoveResource(ctx)
			return
		}

		resp.Diagnostics.AddError("unable to load built-in feed", err.Error())
		return
	}

	configuredSpaceID := state.SpaceID
	imported := state.FeedID.IsNull()
	flattenBuiltInFeed(feed, &state)
	if !imported {
		state.SpaceID = keepIDCase(configuredSpaceID, feed.SpaceID)
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// write claims the feed and writes the planned settings to it.
func (r *builtInFeedResource) write(plan *schemas.BuiltInFeedResourceModel) (*builtInFeed, error) {
	spaceID := resolveBuiltInFeedSpaceID(r.Client, plan.SpaceID)
	if err := r.claimBuiltInFeed(spaceID, plan); err != nil {
		return nil, err
	}
	// Octopus refuses the second of two overlapping writes, also when both hold the same settings.
	builtInFeedLock.Lock()
	defer builtInFeedLock.Unlock()
	return applyBuiltInFeedSettings(r.Client, spaceID, plan)
}

// plannedBuiltInFeedState answers the state after a write. Terraform refuses a name that differs from the planned one,
// which happens when the feed was renamed after the plan. The next refresh reads the new name.
func plannedBuiltInFeedState(feed *builtInFeed, plan *schemas.BuiltInFeedResourceModel) *schemas.BuiltInFeedResourceModel {
	var state schemas.BuiltInFeedResourceModel
	flattenBuiltInFeed(feed, &state)
	state.SpaceID = keepIDCase(plan.SpaceID, feed.SpaceID)
	if !plan.Name.IsUnknown() && !plan.Name.IsNull() {
		state.Name = plan.Name
	}
	return &state
}

func (r *builtInFeedResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	util.Update(ctx, schemas.BuiltInFeedResourceDescription)

	var plan schemas.BuiltInFeedResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	feed, err := r.write(&plan)
	if err != nil {
		resp.Diagnostics.AddError("unable to update built-in feed settings", err.Error())
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, plannedBuiltInFeedState(feed, &plan))...)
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

// findBuiltInFeed reads the built-in feed whose settings Octopus uses in a space.
func findBuiltInFeed(client newclient.Client, spaceID string) (*builtInFeed, error) {
	feeds, err := listBuiltInFeeds(client, spaceID)
	if err != nil {
		return nil, err
	}

	return selectBuiltInFeed(spaceID, feeds)
}

// listBuiltInFeeds reads the built-in feeds of a space. The list is requested
// filtered by type already; the type is checked again so that a server ignoring
// the filter cannot have another feed's settings overwritten.
func listBuiltInFeeds(client newclient.Client, spaceID string) ([]*builtInFeed, error) {
	response, err := newclient.Get[resources.Resources[*builtInFeed]](client.HttpSession(), builtInFeedsPath(spaceID))
	if err != nil {
		return nil, err
	}

	feeds := []*builtInFeed{}
	for _, feed := range response.Items {
		if feed != nil && feed.FeedType == builtInFeedType {
			feeds = append(feeds, feed)
		}
	}
	return feeds, nil
}

// selectBuiltInFeed picks the feed that Octopus takes the package retention from.
// The API creates a second built-in feed without an error, and lists them by name.
// The retention task takes the first one in the order of the primary key, which is
// the ID as text without regard to case, so Feeds-1000 comes before Feeds-999.
func selectBuiltInFeed(spaceID string, feeds []*builtInFeed) (*builtInFeed, error) {
	var selected *builtInFeed
	for _, feed := range feeds {
		if feed == nil || feed.FeedType != builtInFeedType {
			continue
		}
		if selected == nil || strings.ToLower(feed.ID) < strings.ToLower(selected.ID) {
			selected = feed
		}
	}
	if selected == nil {
		return nil, fmt.Errorf("space %s has no built-in feed", spaceID)
	}

	return selected, nil
}

// applyBuiltInFeedSettings writes the configured settings to the built-in feed of
// a space and returns the feed as Octopus stored it.
func applyBuiltInFeedSettings(client newclient.Client, spaceID string, model *schemas.BuiltInFeedResourceModel) (*builtInFeed, error) {
	current, err := findBuiltInFeed(client, spaceID)
	if err != nil {
		return nil, err
	}

	// The plan names the feed of the last refresh. Writing to another one would end in an inconsistent result.
	if planned := model.FeedID.ValueString(); planned != "" && planned != current.ID {
		return nil, fmt.Errorf("Octopus now uses the built-in feed %s in space %s, and the plan was made for %s. Nothing was changed. Plan again", current.ID, spaceID, planned)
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
