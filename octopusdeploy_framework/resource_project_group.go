package octopusdeploy_framework

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/projectgroups"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal/errors"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

var _ resource.ResourceWithImportState = &projectGroupTypeResource{}
var _ resource.ResourceWithModifyPlan = &projectGroupTypeResource{}

type projectGroupTypeResource struct {
	*Config
}

func NewProjectGroupResource() resource.Resource {
	return &projectGroupTypeResource{}
}

func (r *projectGroupTypeResource) Metadata(
	ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse,
) {
	resp.TypeName = util.GetTypeName("project_group")
}

func (r *projectGroupTypeResource) Schema(
	ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse,
) {
	resp.Schema = schemas.ProjectGroupSchema{}.GetResourceSchema()
}

func (r *projectGroupTypeResource) Configure(
	_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse,
) {
	r.Config = ResourceConfiguration(req, resp)
}

// projectGroupImportID is a project group ID, or a space ID and a project group ID.
var projectGroupImportID = regexp.MustCompile(`^((?i:spaces)-\d+:)?(?i:projectgroups)-\d+$`)

// ModifyPlan replaces a project group that moves to another space: Octopus resolves the space
// from the request URL, so an update naming the new space 404s on the old ID.
func (r *projectGroupTypeResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() || req.State.Raw.IsNull() {
		return
	}
	var plan, state schemas.ProjectGroupTypeResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if state.SpaceID.ValueString() != "" && !plan.SpaceID.IsUnknown() && !strings.EqualFold(plan.SpaceID.ValueString(), state.SpaceID.ValueString()) {
		resp.RequiresReplace = append(resp.RequiresReplace, path.Root("space_id"))
	}
}

func (r *projectGroupTypeResource) Create(
	ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse,
) {
	var data schemas.ProjectGroupTypeResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if !data.SpaceID.IsNull() && !data.SpaceID.IsUnknown() && data.SpaceID.ValueString() == "" {
		resp.Diagnostics.AddAttributeError(path.Root("space_id"), "Invalid Space ID", "The space_id must be a space ID such as Spaces-1; leave it out to use the provider's space.")
		return
	}

	newGroup := projectgroups.ProjectGroup{
		Name:        data.Name.ValueString(),
		Description: data.Description.ValueString(),
		SpaceID:     data.SpaceID.ValueString(),
	}

	if !data.Slug.IsNull() && !data.Slug.IsUnknown() {
		newGroup.Slug = data.Slug.ValueString()
	}

	group, err := projectgroups.Add(r.Config.Client, &newGroup)
	if err != nil {
		resp.Diagnostics.AddError("unable to create project group", err.Error())
		return
	}

	updateProjectGroup(&data, group)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *projectGroupTypeResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data schemas.ProjectGroupTypeResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	group, err := projectgroups.GetByID(r.Config.Client, data.SpaceID.ValueString(), data.ID.ValueString())
	if err != nil {
		if err := errors.ProcessApiErrorV2(ctx, resp, data, err, "project group"); err != nil {
			resp.Diagnostics.AddError("unable to load project group", err.Error())
		}
		return
	}

	updateProjectGroup(&data, group)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *projectGroupTypeResource) Update(
	ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse,
) {
	var data, state schemas.ProjectGroupTypeResourceModel

	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if !data.SpaceID.IsNull() && !data.SpaceID.IsUnknown() && data.SpaceID.ValueString() == "" {
		resp.Diagnostics.AddAttributeError(path.Root("space_id"), "Invalid Space ID", "The space_id must be a space ID such as Spaces-1; leave it out to use the provider's space.")
		return
	}

	tflog.Debug(ctx, fmt.Sprintf("updating project group '%s'", data.ID.ValueString()))

	group, err := projectgroups.GetByID(r.Config.Client, state.SpaceID.ValueString(), state.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("unable to load project group", err.Error())
		return
	}

	group.Name = data.Name.ValueString()
	group.Description = data.Description.ValueString()
	group.SpaceID = data.SpaceID.ValueString()
	if slug := data.Slug.ValueString(); slug != "" {
		group.Slug = slug
	}

	updatedProjectGroup, err := projectgroups.Update(r.Config.Client, *group)
	if err != nil {
		resp.Diagnostics.AddError("unable to update project group", err.Error())
		return
	}

	updateProjectGroup(&data, updatedProjectGroup)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *projectGroupTypeResource) Delete(
	ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse,
) {
	var data schemas.ProjectGroupTypeResourceModel

	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := projectgroups.DeleteByID(r.Config.Client, data.SpaceID.ValueString(), data.ID.ValueString()); err != nil && !errors.IsNotFound(err) {
		resp.Diagnostics.AddError("unable to delete project group", err.Error())
		return
	}
}

func updateProjectGroup(data *schemas.ProjectGroupTypeResourceModel, group *projectgroups.ProjectGroup) {
	data.ID = keepIDCase(data.ID, group.ID)
	data.Name = types.StringValue(group.Name)
	data.SpaceID = keepIDCase(data.SpaceID, group.SpaceID)
	data.Description = types.StringValue(group.Description)
	data.Slug = types.StringValue(group.Slug)
}

func (r *projectGroupTypeResource) ImportState(
	ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse,
) {
	if !projectGroupImportID.MatchString(req.ID) {
		resp.Diagnostics.AddError("Incorrect Import Identifier",
			fmt.Sprintf("%q is not a project group ID, such as ProjectGroups-1, or <space-id>:<project-group-id>, such as Spaces-1:ProjectGroups-1.", req.ID))
		return
	}
	importFromTriggerSpace(ctx, req, resp, "id", "ProjectGroupId", "ProjectGroups-1")
}
