package octopusdeploy_framework

import (
	"context"
	"fmt"
	"log"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/libraryvariablesets"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal/errors"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
)

type libraryVariableSetFeedTypeResource struct {
	*Config
}

func NewLibraryVariableSetFeedResource() resource.Resource {
	return &libraryVariableSetFeedTypeResource{}
}

var _ resource.ResourceWithImportState = &libraryVariableSetFeedTypeResource{}
var _ resource.ResourceWithModifyPlan = &libraryVariableSetFeedTypeResource{}

// Octopus trims the name and description on every write and validates the name after trimming
// (1-200 characters), so a padded value would be stored differently from the configuration and
// never converge. Template names must be unique: Octopus refuses duplicates only at apply time,
// and stores a blank template name as empty.
func (r *libraryVariableSetFeedTypeResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() {
		return
	}
	var plan schemas.LibraryVariableSetResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if !plan.Name.IsNull() && !plan.Name.IsUnknown() {
		name := plan.Name.ValueString()
		if strings.TrimSpace(name) != name || len(strings.TrimSpace(name)) < 1 || len(strings.TrimSpace(name)) > 200 {
			resp.Diagnostics.AddAttributeError(path.Root("name"), "Invalid Library Variable Set Name", "Octopus trims the name and requires it to be between 1 and 200 characters after trimming. Remove surrounding whitespace and keep the name within that range.")
		}
	}
	if !plan.Description.IsNull() && !plan.Description.IsUnknown() && strings.TrimSpace(plan.Description.ValueString()) != plan.Description.ValueString() {
		resp.Diagnostics.AddAttributeError(path.Root("description"), "Invalid Library Variable Set Description", "Octopus trims the description on write, so surrounding whitespace would not survive an apply. Remove it from the configuration.")
	}
	if !plan.SpaceID.IsNull() && !plan.SpaceID.IsUnknown() && plan.SpaceID.ValueString() == "" {
		resp.Diagnostics.AddAttributeError(path.Root("space_id"), "Invalid Space ID", "The space_id must not be empty.")
	}

	if !plan.Template.IsNull() && !plan.Template.IsUnknown() {
		seen := map[string]bool{}
		for i, element := range plan.Template.Elements() {
			obj, ok := element.(types.Object)
			if !ok {
				continue
			}
			nameAttr, ok := obj.Attributes()["name"]
			name, isString := nameAttr.(types.String)
			if !ok || !isString || name.IsNull() || name.IsUnknown() {
				continue
			}
			value := name.ValueString()
			if strings.TrimSpace(value) != value || strings.TrimSpace(value) == "" {
				resp.Diagnostics.AddAttributeError(path.Root("template").AtListIndex(i).AtName("name"), "Invalid Template Name", "Octopus stores a template name with surrounding whitespace trimmed, and a blank name as empty. Give every template a non-blank name without surrounding whitespace.")
				continue
			}
			key := strings.ToLower(value)
			if seen[key] {
				resp.Diagnostics.AddAttributeError(path.Root("template").AtListIndex(i).AtName("name"), "Duplicate Template Name", fmt.Sprintf("Template name %q is already used by another template. Template names must be unique.", value))
			}
			seen[key] = true
		}
	}

	if req.State.Raw.IsNull() {
		return
	}
	var state schemas.LibraryVariableSetResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	// A library variable set cannot be moved between spaces by an update: the write goes to
	// the new space with the old ID and Octopus answers 404. Replace it instead.
	if state.SpaceID.ValueString() != "" && !plan.SpaceID.IsUnknown() && !strings.EqualFold(plan.SpaceID.ValueString(), state.SpaceID.ValueString()) {
		resp.RequiresReplace = append(resp.RequiresReplace, path.Root("space_id"))
	}
}

func (r *libraryVariableSetFeedTypeResource) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = util.GetTypeName("library_variable_set")
}

func (r *libraryVariableSetFeedTypeResource) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schemas.LibraryVariableSetSchema{}.GetResourceSchema()
}

func (r *libraryVariableSetFeedTypeResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.Config = ResourceConfiguration(req, resp)
}

func (r *libraryVariableSetFeedTypeResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data *schemas.LibraryVariableSetResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	newLibraryVariableSet := schemas.MapToLibraryVariableSet(data)
	libraryVariableSet, err := libraryvariablesets.Add(r.Config.Client, newLibraryVariableSet)
	if err != nil {
		resp.Diagnostics.AddError("unable to create library variable set", err.Error())
		return
	}

	schemas.MapFromLibraryVariableSet(data, libraryVariableSet.SpaceID, libraryVariableSet)
	tflog.Info(ctx, fmt.Sprintf("Library Variable Set created (%s)", data.ID))
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *libraryVariableSetFeedTypeResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data *schemas.LibraryVariableSetResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	log.Printf("[INFO] reading library variable set (%s)", data.ID.ValueString())

	libraryVariableSet, err := libraryvariablesets.GetByID(r.Config.Client, data.SpaceID.ValueString(), data.ID.ValueString())
	if err != nil {
		if err := errors.ProcessApiErrorV2(ctx, resp, data, err, "library variable set"); err != nil {
			resp.Diagnostics.AddError("unable to load library variable set", err.Error())
		}
		return
	}

	if msg, detail, wrongType := notALibraryVariableSet(data.ID.ValueString(), libraryVariableSet.ContentType); wrongType {
		resp.Diagnostics.AddError(msg, detail)
		return
	}

	schemas.MapFromLibraryVariableSet(data, data.SpaceID.ValueString(), libraryVariableSet)

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *libraryVariableSetFeedTypeResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var data, state *schemas.LibraryVariableSetResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Debug(ctx, fmt.Sprintf("updating library variable set '%s'", data.ID.ValueString()))

	// The update matches the template blocks to the stored parameters by name, which needs what Octopus holds, and
	// refuses to write to an entity of another content type that shares the collection.
	storedLibraryVariableSet, err := libraryvariablesets.GetByID(r.Config.Client, state.SpaceID.ValueString(), state.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("unable to load library variable set before updating it", err.Error())
		return
	}
	if msg, detail, wrongType := notALibraryVariableSet(state.ID.ValueString(), storedLibraryVariableSet.ContentType); wrongType {
		resp.Diagnostics.AddError(msg, detail)
		return
	}

	libraryVariableSet := schemas.MapToLibraryVariableSet(data)
	libraryVariableSet.ID = state.ID.ValueString()
	libraryVariableSet.Templates = schemas.ExpandActionTemplateParametersForUpdate(data.Template, storedLibraryVariableSet.Templates)

	updatedLibraryVariableSet, err := libraryvariablesets.Update(r.Config.Client, libraryVariableSet)
	if err != nil {
		resp.Diagnostics.AddError("unable to update library variable set", err.Error())
		return
	}
	schemas.MapFromLibraryVariableSet(data, state.SpaceID.ValueString(), updatedLibraryVariableSet)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

// notALibraryVariableSet reports an entity of another content type that shares the library variable set collection.
// A script module read here would be adopted into this resource's state, and every later apply would then rename the
// module and merge the configured templates into it.
func notALibraryVariableSet(id string, contentType string) (string, string, bool) {
	if contentType == "" || contentType == "Variables" {
		return "", "", false
	}
	return "not a library variable set", fmt.Sprintf("%s is a %s, which this resource cannot manage. Use octopusdeploy_script_module instead", id, contentType), true
}

func (r *libraryVariableSetFeedTypeResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data schemas.LibraryVariableSetResourceModel

	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// A library variable set that is already gone is deleted from the state, like a failed read of one. A delete
	// that lost a deadlock, or raced another writer for the set or a document that refers to it, is repeated.
	err := errors.RetryDelete(ctx, "deleting library variable set "+data.ID.ValueString(), func() error {
		return libraryvariablesets.DeleteByID(r.Config.Client, data.SpaceID.ValueString(), data.ID.ValueString())
	})
	if err != nil && !errors.IsNotFound(err) {
		resp.Diagnostics.AddError("unable to delete library variable set", err.Error())
		return
	}
}

func (*libraryVariableSetFeedTypeResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	// Accept a bare ID (the space comes from the provider configuration) or
	// "space_id:id" for a set in another space, since Read resolves the set
	// through the space recorded in state.
	idParts := strings.Split(req.ID, ":")
	valid := len(idParts) == 1 || len(idParts) == 2
	for _, part := range idParts {
		valid = valid && strings.TrimSpace(part) != ""
	}
	if !valid {
		resp.Diagnostics.AddError(
			"unexpected import identifier",
			"Library variable set import must be in the form of ID (e.g. LibraryVariableSets-62), or SpaceID:ID (e.g. Spaces-2:LibraryVariableSets-62) for a set outside the space of the provider.")
		return
	}
	if len(idParts) == 2 {
		resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("space_id"), idParts[0])...)
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), idParts[len(idParts)-1])...)
}
