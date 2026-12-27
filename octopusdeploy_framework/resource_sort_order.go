package octopusdeploy_framework

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strings"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/newclient"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

// sortOrderRaceAttempts is how many times a write that Octopus refused because
// an item appeared mid-flight is retried with a fresh read of the collection.
const sortOrderRaceAttempts = 3

// sortOrderResource implements octopusdeploy_environment_sort_order,
// octopusdeploy_tag_set_sort_order and octopusdeploy_worker_pool_sort_order.
//
// Octopus reorders each of these collections with
// `PUT /api/{spaceId}/<collection>/sortorder`, whose body is every ID in the
// space in the new order. The handlers (SortEnvironmentsCommandHandler,
// SortTagSetsCommandHandler, SortWorkerPoolsCommandHandler) reject a body that
// leaves an item out, so the provider sends the configured IDs followed by
// every other item in its current relative order.
type sortOrderResource struct {
	*Config
	kind schemas.SortOrderKind
}

var _ resource.Resource = &sortOrderResource{}
var _ resource.ResourceWithImportState = &sortOrderResource{}

func NewEnvironmentSortOrderResource() resource.Resource {
	return &sortOrderResource{kind: schemas.EnvironmentSortOrderKind}
}

func NewTagSetSortOrderResource() resource.Resource {
	return &sortOrderResource{kind: schemas.TagSetSortOrderKind}
}

func NewWorkerPoolSortOrderResource() resource.Resource {
	return &sortOrderResource{kind: schemas.WorkerPoolSortOrderKind}
}

func (r *sortOrderResource) Metadata(_ context.Context, _ resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = util.GetTypeName(r.kind.ResourceName)
}

func (r *sortOrderResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schemas.SortOrderSchema{Kind: r.kind}.GetResourceSchema()
}

func (r *sortOrderResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.Config = ResourceConfiguration(req, resp)
}

// ModifyPlan refuses a space_id the provider cannot write into the request
// path, including the empty value, which would order the provider's space
// while the configuration names no space and the apply could never match.
func (r *sortOrderResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() {
		return
	}

	var spaceIDValue types.String
	resp.Diagnostics.Append(req.Plan.GetAttribute(ctx, path.Root("space_id"), &spaceIDValue)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if !spaceIDValue.IsNull() && !spaceIDValue.IsUnknown() {
		if problem := schemas.SortOrderSpaceIDProblem(spaceIDValue.ValueString(), r.kind); problem != "" {
			resp.Diagnostics.AddAttributeError(path.Root("space_id"), "Invalid Space ID", problem)
		}
	}
}

// ImportState takes the space ID. The whole current order is imported; the
// configuration can then list as many leading items as it means to manage.
func (r *sortOrderResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	spaceID := strings.TrimSpace(req.ID)
	if spaceID == "" {
		resp.Diagnostics.AddError("Invalid import ID", "Import a "+r.kind.ResourceName+" with the ID of its space, such as `Spaces-1`.")
		return
	}
	if !schemas.IsSortOrderSpaceID(spaceID) {
		resp.Diagnostics.AddError("Invalid import ID",
			fmt.Sprintf("%q is not the ID of a space, such as Spaces-1. A space ID holds nothing else: a path, a query, a fragment or a name does not address a space.", req.ID))
		return
	}

	items, err := listSortableItems(r.Client, spaceID, r.kind)
	if err != nil {
		resp.Diagnostics.AddError(fmt.Sprintf("unable to load the %s of space %s", r.kind.Plural, spaceID), err.Error())
		return
	}

	resp.Diagnostics.Append(setSortOrderState(ctx, &resp.State, r.kind, spaceID, sortableItemIDs(items))...)
}

func (r *sortOrderResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	r.apply(ctx, req.Plan, &resp.State, &resp.Diagnostics)
}

func (r *sortOrderResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	r.apply(ctx, req.Plan, &resp.State, &resp.Diagnostics)
}

func (r *sortOrderResource) apply(ctx context.Context, plan tfsdk.Plan, state *tfsdk.State, diags *diag.Diagnostics) {
	var spaceIDValue types.String
	var configured types.List
	diags.Append(plan.GetAttribute(ctx, path.Root("space_id"), &spaceIDValue)...)
	diags.Append(plan.GetAttribute(ctx, path.Root(r.kind.Attribute), &configured)...)
	if diags.HasError() {
		return
	}

	if !spaceIDValue.IsNull() && !spaceIDValue.IsUnknown() {
		// The plan refuses these, but a value that was only known during the
		// apply reaches here.
		if problem := schemas.SortOrderSpaceIDProblem(spaceIDValue.ValueString(), r.kind); problem != "" {
			diags.AddAttributeError(path.Root("space_id"), "Invalid Space ID", problem)
			return
		}
	}

	spaceID := r.resolveSpaceID(spaceIDValue)
	configuredIDs := util.GetIds(configured)

	// Two applies against one space would otherwise each read the order,
	// compute a body, and overwrite one another.
	lockKey := spaceID + "/" + r.kind.Collection + "/sortorder"
	internal.KeyedMutex.Lock(lockKey)
	defer internal.KeyedMutex.Unlock(lockKey)

	tflog.Info(ctx, fmt.Sprintf("ordering the %s of space %s", r.kind.Plural, spaceID))

	_, unknown, err := r.writeOrder(spaceID, configuredIDs)
	if len(unknown) > 0 {
		diags.AddAttributeError(path.Root(r.kind.Attribute),
			fmt.Sprintf("Unknown %s", r.kind.Plural),
			fmt.Sprintf("These IDs are not %s in space %s, or the API key cannot see them: %s.",
				r.kind.Plural, spaceID, strings.Join(unknown, ", ")))
		return
	}
	if err != nil {
		diags.AddError(fmt.Sprintf("unable to order the %s of space %s", r.kind.Plural, spaceID), err.Error())
		return
	}

	updated, err := listSortableItems(r.Client, spaceID, r.kind)
	if err != nil {
		diags.AddError(fmt.Sprintf("unable to load the %s of space %s", r.kind.Plural, spaceID), err.Error())
		return
	}

	ids := withConfiguredSpelling(leadingSortOrder(sortableItemIDs(updated), len(configuredIDs)), configuredIDs)
	diags.Append(setSortOrderState(ctx, state, r.kind, spaceID, ids)...)
}

// writeOrder reads the collection, merges the configured IDs in front of the
// rest and writes the whole order, retrying the refusal Octopus gives when an
// item appears between the read and the write. It answers the order it wrote,
// the configured IDs that are not in the collection, and the last error.
func (r *sortOrderResource) writeOrder(spaceID string, configuredIDs []string) (order []string, unknown []string, err error) {
	for attempt := 0; ; attempt++ {
		items, err := listSortableItems(r.Client, spaceID, r.kind)
		if err != nil {
			return nil, nil, err
		}

		order, unknown = mergeSortOrder(configuredIDs, sortableItemIDs(items))
		if len(unknown) > 0 {
			return order, unknown, nil
		}

		if _, err := newclient.Put[any](r.Client.HttpSession(), sortOrderPath(spaceID, r.kind), order); err != nil {
			if isSortOrderRace(err) && attempt < sortOrderRaceAttempts-1 {
				continue
			}
			return order, unknown, err
		}
		return order, nil, nil
	}
}

func (r *sortOrderResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var spaceIDValue types.String
	var configured types.List
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("space_id"), &spaceIDValue)...)
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root(r.kind.Attribute), &configured)...)
	if resp.Diagnostics.HasError() {
		return
	}

	spaceID := r.resolveSpaceID(spaceIDValue)
	items, err := listSortableItems(r.Client, spaceID, r.kind)
	if err != nil {
		if isAPINotFound(err) {
			// The space is gone, and the order with it.
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError(fmt.Sprintf("unable to load the %s of space %s", r.kind.Plural, spaceID), err.Error())
		return
	}

	// Only as many items as the configuration manages are compared, so the
	// unmanaged tail can change without a plan diff.
	ids := withConfiguredSpelling(leadingSortOrder(sortableItemIDs(items), len(configured.Elements())), util.GetIds(configured))
	resp.Diagnostics.Append(setSortOrderState(ctx, &resp.State, r.kind, spaceID, ids)...)
}

// Delete only forgets the order: there is no "unsorted" order to restore.
func (r *sortOrderResource) Delete(ctx context.Context, _ resource.DeleteRequest, resp *resource.DeleteResponse) {
	resp.State.RemoveResource(ctx)
}

func (r *sortOrderResource) resolveSpaceID(spaceID types.String) string {
	if !spaceID.IsNull() && !spaceID.IsUnknown() && spaceID.ValueString() != "" {
		return spaceID.ValueString()
	}
	return r.Client.GetSpaceID()
}

func setSortOrderState(ctx context.Context, state *tfsdk.State, kind schemas.SortOrderKind, spaceID string, ids []string) diag.Diagnostics {
	var diags diag.Diagnostics

	values := make([]attr.Value, 0, len(ids))
	for _, id := range ids {
		values = append(values, types.StringValue(id))
	}
	list, listDiags := types.ListValue(types.StringType, values)
	diags.Append(listDiags...)
	if diags.HasError() {
		return diags
	}

	diags.Append(state.SetAttribute(ctx, path.Root("id"), types.StringValue(spaceID))...)
	diags.Append(state.SetAttribute(ctx, path.Root("space_id"), types.StringValue(spaceID))...)
	diags.Append(state.SetAttribute(ctx, path.Root(kind.Attribute), list)...)
	return diags
}

// ---- wire types and calls ---------------------------------------------------------

// sortableItem is the part of EnvironmentResource, TagSetResource and
// WorkerPoolResource the sort order needs.
type sortableItem struct {
	ID        string `json:"Id"`
	Name      string `json:"Name"`
	SortOrder int    `json:"SortOrder"`
}

// sortOrderPath builds the path of the collection's sort order endpoint. The
// space ID is escaped so that a value holding a path separator, a query or a
// fragment cannot address another endpoint; the plan refuses such a value
// before it reaches here.
func sortOrderPath(spaceID string, kind schemas.SortOrderKind) string {
	return fmt.Sprintf("/api/%s/%s/sortorder", url.PathEscape(spaceID), kind.Collection)
}

// isSortOrderRace reports the refusal Octopus gives when an item appears
// between reading the collection and writing its order. All three sort
// handlers use the same message, which invites a retry.
func isSortOrderRace(err error) bool {
	apiError, ok := err.(*core.APIError)
	if !ok {
		return false
	}
	for _, message := range apiError.Errors {
		if strings.Contains(message, "sort order for one or more") && strings.Contains(message, "was not specified") {
			return true
		}
	}
	return false
}

// listSortableItems reads every item of the collection through its `all`
// endpoint and orders it by SortOrder. Environments come back sorted already,
// but tag sets and worker pools are not documented to, and items that share a
// sort order keep the order the server answered them in.
func listSortableItems(client newclient.Client, spaceID string, kind schemas.SortOrderKind) ([]sortableItem, error) {
	items, err := newclient.Get[[]sortableItem](client.HttpSession(), fmt.Sprintf("/api/%s/%s/all", url.PathEscape(spaceID), kind.Collection))
	if err != nil {
		return nil, err
	}
	if items == nil {
		return []sortableItem{}, nil
	}

	result := *items
	sort.SliceStable(result, func(i, j int) bool { return result[i].SortOrder < result[j].SortOrder })
	return result, nil
}

func sortableItemIDs(items []sortableItem) []string {
	ids := make([]string, 0, len(items))
	for _, item := range items {
		ids = append(ids, item.ID)
	}
	return ids
}

// mergeSortOrder returns the configured IDs followed by every other current ID
// in its current relative order, and the configured IDs that are not current.
// IDs are compared without regard to case, as Octopus compares them, and the
// server's spelling is the one sent.
func mergeSortOrder(configured []string, current []string) ([]string, []string) {
	byKey := make(map[string]string, len(current))
	for _, id := range current {
		byKey[strings.ToLower(id)] = id
	}

	order := make([]string, 0, len(current))
	placed := make(map[string]bool, len(current))
	var unknown []string
	for _, id := range configured {
		key := strings.ToLower(id)
		serverID, ok := byKey[key]
		if !ok {
			unknown = append(unknown, id)
			continue
		}
		if placed[key] {
			continue
		}
		placed[key] = true
		order = append(order, serverID)
	}

	for _, id := range current {
		if !placed[strings.ToLower(id)] {
			order = append(order, id)
		}
	}
	return order, unknown
}

// leadingSortOrder is the first n IDs of the current order, or all of them when
// n is zero (an import) or larger than the collection (items were deleted).
func leadingSortOrder(current []string, n int) []string {
	if n <= 0 || n >= len(current) {
		return current
	}
	return current[:n]
}

// withConfiguredSpelling answers each ID as the configuration spells it when
// the two differ only in case. Octopus treats IDs without regard to case, and
// Terraform would otherwise report its own spelling as an inconsistent result.
func withConfiguredSpelling(ids []string, configured []string) []string {
	byKey := make(map[string]string, len(configured))
	for _, id := range configured {
		byKey[strings.ToLower(id)] = id
	}

	result := make([]string, 0, len(ids))
	for _, id := range ids {
		if spelled, ok := byKey[strings.ToLower(id)]; ok {
			result = append(result, spelled)
			continue
		}
		result = append(result, id)
	}
	return result
}

// isAPINotFound reports whether an error from the newclient helpers is an
// Octopus 404.
func isAPINotFound(err error) bool {
	if apiError, ok := err.(*core.APIError); ok {
		return apiError.StatusCode == http.StatusNotFound
	}
	return false
}
