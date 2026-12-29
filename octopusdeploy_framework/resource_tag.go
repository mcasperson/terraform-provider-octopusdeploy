package octopusdeploy_framework

import (
	"context"
	"fmt"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/client"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/tagsets"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/tenants"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal/errors"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
	"log"
	"regexp"
	"slices"
	"strings"
)

type tagTypeResource struct {
	*Config
}

func NewTagResource() resource.Resource {
	return &tagTypeResource{}
}

func (r *tagTypeResource) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = util.GetTypeName(schemas.TagResourceName)
}

func (r *tagTypeResource) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schemas.TagSchema{}.GetResourceSchema()
}

func (r *tagTypeResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.Config = ResourceConfiguration(req, resp)
}

func (r *tagTypeResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	internal.Mutex.Lock()
	defer internal.Mutex.Unlock()

	var data *schemas.TagResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if data.ID.ValueString() == "" || !strings.Contains(data.ID.ValueString(), "/") {
		resp.Diagnostics.AddError(`unable to import tag; ID must be "TagSets-{ID}/Tags-{ID}"`, "tag ID is null or does not match the required TagSets-{ID}/Tags-{ID} format")
		return
	}

	name := data.Name.ValueString()
	tagSetID := data.TagSetId.ValueString()
	tagSetSpaceID := data.TagSetSpaceId.ValueString()

	// if name and tag set ID are empty then an import is underway
	if name == "" && tagSetID == "" {
		tflog.Info(ctx, fmt.Sprintf("importing tag (%s)", data.ID.ValueString()))
		tagSetID = strings.Split(data.ID.ValueString(), "/")[0]
	} else {
		tflog.Info(ctx, fmt.Sprintf("reading tag (%s)", data.ID.ValueString()))
	}

	tagSet, err := tagsets.GetByID(r.Config.Client, tagSetSpaceID, tagSetID)
	if errors.IsNotFound(err) {
		tflog.Info(ctx, fmt.Sprintf("tag set of tag (%s) not found; deleting tag from state", data.ID.ValueString()))
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Unable to read the tag set of the tag", err.Error())
		return
	}

	tag := schemas.MapFromStateToTag(data)
	findByIdOrNameAndSetTag(ctx, data, tag, tagSet)
	if data.ID.ValueString() == "" {
		// The tag was deleted outside of Terraform, so the next apply has to create it again.
		resp.State.RemoveResource(ctx)
		return
	}

	tflog.Info(ctx, fmt.Sprintf("Tag read (%s)", tag.ID))
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *tagTypeResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	internal.Mutex.Lock()
	defer internal.Mutex.Unlock()

	var data *schemas.TagResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tagCreate(ctx, data, &resp.Diagnostics, r.Client)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Info(ctx, fmt.Sprintf("tag created (%s)", data.ID))
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (t *tagTypeResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	internal.Mutex.Lock()
	defer internal.Mutex.Unlock()

	var data, state *schemas.TagResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if data.TagSetSpaceId.IsUnknown() {
		// The configuration does not name the space, so the tag stays where it is. An empty value would mean the
		// space of the provider.
		data.TagSetSpaceId = state.TagSetSpaceId
	}

	name := data.Name.ValueString()
	tagSetID := data.TagSetId.ValueString()
	tagSetSpaceID := data.TagSetSpaceId.ValueString()

	tflog.Info(ctx, fmt.Sprintf("updating tag (%s)", state.ID))

	// if the tag is reassigned to another tag set
	if !data.TagSetId.Equal(state.TagSetId) {
		sourceTagSetID, destinationTagSetID := state.TagSetId.ValueString(), data.TagSetId.ValueString()
		targetSpaceId := util.Ternary(data.TagSetSpaceId.ValueString() == "", state.TagSetSpaceId, data.TagSetSpaceId)
		sourceTagSetSpaceID, destinationTagSetSpaceID := state.TagSetSpaceId.ValueString(), targetSpaceId.ValueString()

		sourceTagSet, err := tagsets.GetByID(t.Client, sourceTagSetSpaceID, sourceTagSetID)
		if err != nil {
			// if spaceID has changed, tag has been deleted, recreate required
			if !targetSpaceId.Equal(state.TagSetSpaceId) {
				tagCreate(ctx, data, &resp.Diagnostics, t.Client)
				if !resp.Diagnostics.HasError() {
					resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
				}
				return
			}
			resp.Diagnostics.AddError("Failed to get source tag set", err.Error())
			return
		}

		destinationTagSet, err := tagsets.GetByID(t.Client, destinationTagSetSpaceID, destinationTagSetID)
		if err != nil {
			resp.Diagnostics.AddError("Failed to get destination tag set", err.Error())
			return
		}

		// Refuse before removing the tag from its source: Octopus refuses tag options in a
		// FreeText tag set, so adding it there would fail after the source removal had
		// already committed, leaving the tag nowhere.
		if destinationTagSet.Type == tagsets.TagSetTypeFreeText {
			resp.Diagnostics.AddError("Tag set is FreeText", "the destination tag set is FreeText, which Octopus refuses to hold tag options; the tag has not been moved.")
			return
		}

		if err := checkSortOrderZeroAtEnd(data, destinationTagSet); err != nil {
			resp.Diagnostics.AddError("Invalid sort_order", err.Error())
			return
		}

		// check to see if the name already exists in the destination tag set
		for _, tag := range destinationTagSet.Tags {
			if tag.Name == name {
				resp.Diagnostics.AddError("Tag name already exists", fmt.Sprintf("the tag name '%s' is already in use by another tag in this tag set; tag names must be unique", name))
				return
			}
		}

		tag := schemas.MapFromStateToTag(data)
		if tag.ID == "" {
			tag.ID = destinationTagSet.GetID() + "/" + strings.Split(state.ID.ValueString(), "/")[1]
		}

		// check to see that the tag is not applied to a tenant
		isUsed, err := isTagUsedByTenants(ctx, t.Client, sourceTagSetSpaceID, tag)
		if err != nil {
			data.ID = types.StringValue("")
			resp.Diagnostics.AddError("Failed to check if tag is used by tenants", err.Error())
			return
		}

		if isUsed {
			data.ID = types.StringValue("")
			resp.Diagnostics.AddError("Tag in use", "the tag may not be transferred; it is being used by one or more tenant(s)")
			return
		}

		// all requirements are met; it is OK to transfer the tag

		// remove the tag from the source tag set and update through the API
		for i := 0; i < len(sourceTagSet.Tags); i++ {
			if sourceTagSet.Tags[i].ID == state.ID.ValueString() {
				sourceTagSet.Tags = slices.Delete(sourceTagSet.Tags, i, i+1)
				if _, err := tagsets.Update(t.Client, sourceTagSet); err != nil {
					resp.Diagnostics.AddError("Failed to update source tag set", err.Error())
					return
				}
				break
			}
		}

		// update and add the tag to the destination tag set
		tag.ID = destinationTagSet.GetID() + "/" + strings.Split(tag.ID, "/")[1]
		destinationTagSet.Tags = append(destinationTagSet.Tags, tag)

		updatedTagSet, err := tagsets.Update(t.Client, destinationTagSet)
		if err != nil {
			resp.Diagnostics.AddError("Failed to update destination tag set", err.Error())
			return
		}

		if err := findByIdOrNameAndSetTag(ctx, data, tag, updatedTagSet); err != nil {
			resp.Diagnostics.AddError("Failed to find updated tag", "")
			return
		}

		resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
		return
	}

	tagSet, err := tagsets.GetByID(t.Client, tagSetSpaceID, tagSetID)
	if err != nil {
		resp.Diagnostics.AddError("Unable to read the tag set of the tag", err.Error())
		return
	}

	index := findTagIndex(tagSet.Tags, state.ID.ValueString(), state.Name.ValueString())
	if index < 0 {
		resp.Diagnostics.AddError("Unable to update tag", "Tag not found in tag set")
		return
	}

	if !data.SortOrder.IsUnknown() && data.SortOrder.ValueInt64() == 0 && index > 0 && allTagsHaveSortOrderZero(tagSet.Tags, index) {
		resp.Diagnostics.AddError("Invalid sort_order", "sort_order 0 would be reassigned by Octopus: when every tag in the tag set has sort_order 0, Octopus writes each tag's position instead. Give this tag a non-zero sort_order, or a non-zero sort_order to another tag in the set.")
		return
	}

	// The computed ID is unknown in an update plan, so it has to come from the tag Octopus holds. Octopus
	// reads a tag without an ID as a new tag, and the tag it replaces as removed, which it refuses when the
	// tag is in use.
	existingTag := tagSet.Tags[index]
	tag := schemas.MapFromStateToTag(data)
	tag.ID = existingTag.ID
	if data.SortOrder.IsUnknown() {
		tag.SortOrder = existingTag.SortOrder
	}
	tagSet.Tags[index] = tag

	updatedTagSet, err := tagsets.Update(t.Client, tagSet)
	if err != nil {
		resp.Diagnostics.AddError("Failed to update tag set", err.Error())
		return
	}

	updatedIndex := findTagIndex(updatedTagSet.Tags, tag.ID, name)
	if updatedIndex < 0 {
		resp.Diagnostics.AddError("Updated tag not found", "The updated tag was not found in the response from the API")
		return
	}

	schemas.MapFromTagToState(data, updatedTagSet.Tags[updatedIndex], updatedTagSet)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

// findTagIndex returns the position of the tag with the given ID. Only when no tag has that ID does it fall
// back to the name, which finds a tag that was recreated outside of Terraform. Every ID is checked before any
// name, so that another tag holding the name is never mistaken for the tag being looked up.
func findTagIndex(tags []*tagsets.Tag, id string, name string) int {
	if index := slices.IndexFunc(tags, func(tag *tagsets.Tag) bool { return tag.ID == id }); index >= 0 {
		return index
	}

	return slices.IndexFunc(tags, func(tag *tagsets.Tag) bool { return tag.Name == name })
}

func (r *tagTypeResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	internal.Mutex.Lock()
	defer internal.Mutex.Unlock()

	var data *schemas.TagResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tagSetID := data.TagSetId.ValueString()
	tagSetSpaceID := data.TagSetSpaceId.ValueString()

	tflog.Info(ctx, fmt.Sprintf("deleting tag (%s)", data.ID))

	tagSet, err := tagsets.GetByID(r.Config.Client, tagSetSpaceID, tagSetID)
	if errors.IsNotFound(err) {
		// Octopus deletes the tags together with their set
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Unable to read the tag set of the tag", err.Error())
		return
	}

	tag := schemas.MapFromStateToTag(data)

	// verify tag is not associated with a tenant
	isUsed, err := isTagUsedByTenants(ctx, r.Config.Client, tagSetSpaceID, tag)
	if err != nil {
		resp.Diagnostics.AddError("Failed to check if tag is used by tenants", err.Error())
		return
	}

	if isUsed {
		resp.Diagnostics.AddError("the tag may not be deleted; it is being used by one or more tenant(s)", "")
		return
	}

	// tag is known and not associated with a tenant, therefore it may be deleted

	for i := 0; i < len(tagSet.Tags); i++ {
		if tagSet.Tags[i].ID == data.ID.ValueString() {
			tagSet.Tags = slices.Delete(tagSet.Tags, i, i+1)

			if _, err := tagsets.Update(r.Config.Client, tagSet); err != nil {
				resp.Diagnostics.AddError("Failed to update tag", err.Error())
				return
			}

			log.Printf("[INFO] tag deleted (%s)", data.ID.ValueString())
			data.ID = types.StringValue("")
			return
		}
	}
}

func tagCreate(ctx context.Context, data *schemas.TagResourceModel, diags *diag.Diagnostics, client *client.Client) {
	tflog.Info(ctx, "creating tag")

	tagSetID := data.TagSetId.ValueString()
	tagSetSpaceID := data.TagSetSpaceId.ValueString()

	tagSet, err := tagsets.GetByID(client, tagSetSpaceID, tagSetID)
	if err != nil {
		diags.AddError("Unable to read the tag set of the tag", err.Error())
		return
	}

	name := data.Name.ValueString()

	for _, tag := range tagSet.Tags {
		if tag.Name == name {
			diags.AddError("Tag name already exists", fmt.Sprintf("the tag name '%s' is already in use by another tag in this tag set; tag names must be unique", name))
			return
		}
	}

	if err := checkSortOrderZeroAtEnd(data, tagSet); err != nil {
		diags.AddError("Invalid sort_order", err.Error())
		return
	}

	tag := schemas.MapFromStateToTag(data)
	if tag.ID != "" {
		tag.ID = tagSet.GetID() + "/" + strings.Split(tag.ID, "/")[1]
	}
	tagSet.Tags = append(tagSet.Tags, tag)

	updatedTagSet, err := tagsets.Update(client, tagSet)
	if err != nil {
		diags.AddError(`unable to update tag set`, err.Error())
		return
	}

	diags.Append(findByIdOrNameAndSetTag(ctx, data, tag, updatedTagSet)...)
}

func isTagUsedByTenants(ctx context.Context, octopus *client.Client, spaceID string, tag *tagsets.Tag) (bool, error) {
	tenants, err := tenants.Get(octopus, spaceID, tenants.TenantsQuery{
		Tags: []string{tag.ID},
	})
	if err != nil {
		return false, err
	}

	return len(tenants.Items) > 0, nil
}

func findByIdOrNameAndSetTag(ctx context.Context, data *schemas.TagResourceModel, tag *tagsets.Tag, tagSet *tagsets.TagSet) diag.Diagnostics {
	if index := findTagIndex(tagSet.Tags, tag.ID, tag.Name); index >= 0 {
		schemas.MapFromTagToState(data, tagSet.Tags[index], tagSet)
		tflog.Info(ctx, fmt.Sprintf("tag (%s)", data.ID.ValueString()))
		return nil
	}

	tflog.Info(ctx, fmt.Sprintf("%s (%s) not found; deleting from state", tag.ID, tag.ID))
	data.ID = types.StringValue("")
	return nil
}

// checkSortOrderZeroAtEnd refuses an explicit sort_order of 0 for a tag appended to a
// non-empty tag set whose tags all have sort_order 0: Octopus then writes each tag's
// position as its sort order, so the appended tag would come back with a different value.
func checkSortOrderZeroAtEnd(data *schemas.TagResourceModel, tagSet *tagsets.TagSet) error {
	if data.SortOrder.IsUnknown() || data.SortOrder.ValueInt64() != 0 || len(tagSet.Tags) == 0 {
		return nil
	}
	for _, tag := range tagSet.Tags {
		if tag.SortOrder != 0 {
			return nil
		}
	}
	return fmt.Errorf("sort_order 0 would be reassigned by Octopus: when every tag in the tag set has sort_order 0, Octopus writes each tag's position instead. Give this tag a non-zero sort_order, or a non-zero sort_order to another tag in the set.")
}

func allTagsHaveSortOrderZero(tags []*tagsets.Tag, exceptIndex int) bool {
	for i, tag := range tags {
		if i != exceptIndex && tag.SortOrder != 0 {
			return false
		}
	}
	return true
}

var tagImportID = regexp.MustCompile(`^(?:(?P<space>Spaces-[0-9]+):)?(?P<tagSet>TagSets-[0-9]+)/(?P<tag>Tags-[0-9]+)$`)

// ImportState accepts a bare TagSets-N/Tags-M (in the provider's space) or
// Spaces-N:TagSets-N/Tags-M. Read then resolves the tag from the tag set.
func (t *tagTypeResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	match := tagImportID.FindStringSubmatch(req.ID)
	if match == nil {
		resp.Diagnostics.AddError("Invalid import ID", fmt.Sprintf("Expected a tag ID such as TagSets-1/Tags-1, or Spaces-1:TagSets-1/Tags-1; got %q.", req.ID))
		return
	}
	state := &schemas.TagResourceModel{
		ResourceModel: schemas.ResourceModel{ID: types.StringValue(match[2] + "/" + match[3])},
		TagSetId:      types.StringValue(match[2]),
		TagSetSpaceId: types.StringValue(match[1]),
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
}
