package octopusdeploy_framework

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/tagsets"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal/errors"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ resource.Resource = &tagSetResource{}
var _ resource.ResourceWithImportState = &tagSetResource{}
var _ resource.ResourceWithModifyPlan = &tagSetResource{}

type tagSetResource struct {
	*Config
}

func NewTagSetResource() resource.Resource {
	return &tagSetResource{}
}

func (r *tagSetResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = util.GetTypeName(schemas.TagSetResourceName)
}

func (r *tagSetResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schemas.TagSetSchema{}.GetResourceSchema()
}

func (r *tagSetResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.Config = ResourceConfiguration(req, resp)
}

// ModifyPlan refuses combinations Octopus refuses or rewrites. A FreeText tag set
// scoped to Target is rejected by Octopus, and on create Octopus replaces a
// sort_order of zero or less with the next free order, so an explicit value there
// could never match the state.
func (r *tagSetResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() {
		return
	}
	var plan schemas.TagSetResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if !plan.Type.IsNull() && !plan.Type.IsUnknown() && plan.Type.ValueString() == "FreeText" &&
		!plan.Scopes.IsNull() && !plan.Scopes.IsUnknown() {
		for _, element := range plan.Scopes.Elements() {
			if s, ok := element.(types.String); ok && !s.IsNull() && s.ValueString() == "Target" {
				resp.Diagnostics.AddAttributeError(path.Root("type"), "Invalid Tag Set Type",
					"A tag set scoped to Target cannot be FreeText. Remove the Target scope or use SingleSelect or MultiSelect.")
				break
			}
		}
	}
	if req.State.Raw.IsNull() && !plan.SortOrder.IsNull() && !plan.SortOrder.IsUnknown() && plan.SortOrder.ValueInt64() <= 0 {
		resp.Diagnostics.AddAttributeError(path.Root("sort_order"), "Invalid Tag Set Sort Order",
			"Octopus ignores a sort_order of zero or less on create and assigns the next free order, so the configuration would never match the state. Omit sort_order or use a positive value.")
	}
}

func (r *tagSetResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	internal.Mutex.Lock()
	defer internal.Mutex.Unlock()

	var plan schemas.TagSetResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tagSet := expandTagSet(ctx, plan)
	createdTagSet, err := tagsets.Add(r.Client, tagSet)
	if err != nil {
		resp.Diagnostics.AddError("Error creating tag set", err.Error())
		return
	}

	state := flattenTagSet(ctx, createdTagSet)
	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
}

func (r *tagSetResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	internal.Mutex.Lock()
	defer internal.Mutex.Unlock()

	var state schemas.TagSetResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tagSet, err := tagsets.GetByID(r.Client, state.SpaceID.ValueString(), state.ID.ValueString())
	if err != nil {
		if err := errors.ProcessApiErrorV2(ctx, resp, state, err, "tagSetResource"); err != nil {
			resp.Diagnostics.AddError("unable to load tag set", err.Error())
		}
		return
	}

	newState := flattenTagSet(ctx, tagSet)
	resp.Diagnostics.Append(resp.State.Set(ctx, newState)...)
}

func (r *tagSetResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	internal.Mutex.Lock()
	defer internal.Mutex.Unlock()

	var plan schemas.TagSetResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Fetch the current tagset to preserve existing tags
	currentTagSet, err := tagsets.GetByID(r.Client, plan.SpaceID.ValueString(), plan.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Error fetching current tag set", err.Error())
		return
	}

	tagSet := expandTagSet(ctx, plan)
	tagSet.Tags = currentTagSet.Tags
	// The update replaces the tag set, so send back what the configuration leaves to Octopus.
	if plan.Description.IsNull() || plan.Description.IsUnknown() {
		tagSet.Description = currentTagSet.Description
	}
	if plan.SortOrder.IsNull() || plan.SortOrder.IsUnknown() {
		tagSet.SortOrder = currentTagSet.SortOrder
	}
	if plan.Scopes.IsNull() || plan.Scopes.IsUnknown() {
		tagSet.Scopes = currentTagSet.Scopes
	}
	if plan.Type.IsNull() || plan.Type.IsUnknown() {
		tagSet.Type = currentTagSet.Type
	}

	updatedTagSet, err := tagsets.Update(r.Client, tagSet)
	if err != nil {
		resp.Diagnostics.AddError("Error updating tag set", err.Error())
		return
	}

	state := flattenTagSet(ctx, updatedTagSet)
	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
}

func (r *tagSetResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	internal.Mutex.Lock()
	defer internal.Mutex.Unlock()

	var state schemas.TagSetResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	err := tagsets.DeleteByID(r.Client, state.SpaceID.ValueString(), state.ID.ValueString())
	if err != nil && !errors.IsNotFound(err) {
		resp.Diagnostics.AddError("Error deleting tag set", err.Error())
		return
	}
}

var tagSetImportID = regexp.MustCompile(`^(?:(?P<space>Spaces-[0-9]+):)?(?P<id>TagSets-[0-9]+)$`)

// ImportState accepts a bare TagSets-N (in the provider's space) or Spaces-N:TagSets-N.
// The system tag set (Default Target Tags) cannot be renamed, re-scoped, re-typed or
// deleted by Octopus, so importing it would only produce a resource that fails on
// every write; refuse it instead.
func (r *tagSetResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	spaceID, tagSetID := r.Client.GetSpaceID(), req.ID
	if match := tagSetImportID.FindStringSubmatch(req.ID); match != nil {
		if match[1] != "" {
			spaceID = match[1]
		}
		tagSetID = match[2]
	} else {
		resp.Diagnostics.AddError("Invalid import ID", fmt.Sprintf("Expected a tag set ID such as TagSets-1, or Spaces-1:TagSets-1; got %q.", req.ID))
		return
	}

	tagSet, err := tagsets.GetByID(r.Client, spaceID, tagSetID)
	if err != nil {
		resp.Diagnostics.AddError(
			"Error reading tag set",
			fmt.Sprintf("Unable to read tag set with ID %s: %s", tagSetID, err.Error()),
		)
		return
	}
	if strings.EqualFold(tagSet.Name, "Default Target Tags") {
		resp.Diagnostics.AddError("Cannot import system tag set", "The system tag set \"Default Target Tags\" cannot be managed by this resource: Octopus refuses to rename, re-scope, re-type or delete it.")
		return
	}

	state := flattenTagSet(ctx, tagSet)
	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
}

func expandTagSet(ctx context.Context, model schemas.TagSetResourceModel) *tagsets.TagSet {
	tagSet := tagsets.NewTagSet(model.Name.ValueString())
	tagSet.ID = model.ID.ValueString()
	tagSet.Description = model.Description.ValueString()
	tagSet.SpaceID = model.SpaceID.ValueString()

	if !model.SortOrder.IsNull() {
		tagSet.SortOrder = int32(model.SortOrder.ValueInt64())
	}

	if !model.Scopes.IsNull() && len(model.Scopes.Elements()) > 0 {
		scopes := util.StringElements(model.Scopes)
		tagSet.Scopes = make([]tagsets.TagSetScope, 0, len(scopes))
		for _, scope := range scopes {
			tagSet.Scopes = append(tagSet.Scopes, tagsets.TagSetScope(scope))
		}
	}

	if !model.Type.IsNull() && model.Type.ValueString() != "" {
		tagSet.Type = tagsets.TagSetType(model.Type.ValueString())
	}

	return tagSet
}

func flattenTagSet(ctx context.Context, tagSet *tagsets.TagSet) schemas.TagSetResourceModel {
	scopeStrings := make([]string, len(tagSet.Scopes))
	for i, scope := range tagSet.Scopes {
		scopeStrings[i] = string(scope)
	}
	scopes, _ := types.ListValueFrom(ctx, types.StringType, scopeStrings)

	model := schemas.TagSetResourceModel{
		Name:        types.StringValue(tagSet.Name),
		Description: types.StringValue(tagSet.Description),
		Scopes:      scopes,
		SortOrder:   types.Int64Value(int64(tagSet.SortOrder)),
		SpaceID:     types.StringValue(tagSet.SpaceID),
		Type:        types.StringValue(string(tagSet.Type)),
	}
	model.ID = types.StringValue(tagSet.ID)
	return model
}
