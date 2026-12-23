package octopusdeploy_framework

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/actions"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/filters"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/newclient"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/projects"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/triggers"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

const gitTriggerTemplate = "/api/{spaceId}/projecttriggers/{id}"

type gitTriggerResource struct {
	*Config
}

func NewGitTriggerResource() resource.Resource {
	return &gitTriggerResource{}
}

var _ resource.ResourceWithImportState = &gitTriggerResource{}

func (r *gitTriggerResource) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = util.GetTypeName("git_trigger")
}

func (r *gitTriggerResource) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schemas.GitTriggerSchema{}.GetResourceSchema()
}

func (r *gitTriggerResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.Config = ResourceConfiguration(req, resp)
}

// ImportState takes the ID of a trigger in the provider's space, or the ID of its
// space and its own ID separated by a colon.
func (r *gitTriggerResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	triggerID := req.ID
	if spaceID, id, hasSpace := strings.Cut(req.ID, ":"); hasSpace {
		if spaceID == "" || id == "" || strings.Contains(id, ":") {
			resp.Diagnostics.AddError(
				"Incorrect Import Identifier",
				fmt.Sprintf("Expected import identifier with format: TriggerId or SpaceId:TriggerId (e.g. ProjectTriggers-1 or Spaces-2:ProjectTriggers-1). Got: %q", req.ID),
			)
			return
		}
		resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("space_id"), spaceID)...)
		triggerID = id
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), triggerID)...)
}

func (r *gitTriggerResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data *schemas.GitTriggerResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	gitTrigger, err := r.expandGitTrigger(data)
	if err != nil {
		resp.Diagnostics.AddError("error finding project", err.Error())
		return
	}

	tflog.Info(ctx, fmt.Sprintf("creating Git trigger: %s", data.Name.ValueString()))

	createdGitTrigger, err := triggers.Add(r.Client, gitTrigger)
	if err != nil {
		resp.Diagnostics.AddError("unable to create Git trigger", err.Error())
		return
	}

	if err := flattenGitTrigger(createdGitTrigger, data); err != nil {
		resp.Diagnostics.AddError("unable to create Git trigger", err.Error())
		return
	}

	tflog.Info(ctx, fmt.Sprintf("Git trigger created (%s)", data.ID))
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *gitTriggerResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data *schemas.GitTriggerResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Info(ctx, fmt.Sprintf("reading Git Trigger (%s)", data.ID))

	gitTrigger, err := triggers.GetById(r.Client, data.SpaceId.ValueString(), data.ID.ValueString())
	if err != nil {
		// errors.ProcessApiErrorV2 drops every error that is not a 404, which would
		// report a trigger that could not be read as unchanged.
		if apiError, ok := err.(*core.APIError); ok && apiError.StatusCode == http.StatusNotFound {
			tflog.Info(ctx, fmt.Sprintf("Git Trigger (%s) not found; deleting from state", data.ID))
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("unable to load Git Trigger", err.Error())
		return
	}

	if err := flattenGitTrigger(gitTrigger, data); err != nil {
		resp.Diagnostics.AddError("unable to load Git Trigger", err.Error())
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *gitTriggerResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var data *schemas.GitTriggerResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Debug(ctx, fmt.Sprintf("updating Git Trigger '%s'", data.ID.ValueString()))

	gitTrigger, err := r.expandGitTrigger(data)
	if err != nil {
		resp.Diagnostics.AddError("error finding project", err.Error())
		return
	}
	gitTrigger.ID = data.ID.ValueString()

	updatedGitTrigger, err := newclient.Update[triggers.ProjectTrigger](
		r.Client,
		gitTriggerTemplate,
		gitTrigger.SpaceID,
		gitTrigger.ID,
		gitTriggerUpdateRequest{ProjectTrigger: gitTrigger, Description: gitTrigger.Description},
	)
	if err != nil {
		resp.Diagnostics.AddError("unable to update Git Trigger", err.Error())
		return
	}

	if err := flattenGitTrigger(updatedGitTrigger, data); err != nil {
		resp.Diagnostics.AddError("unable to update Git Trigger", err.Error())
		return
	}

	tflog.Info(ctx, fmt.Sprintf("Git Trigger updated (%s)", data.ID))
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *gitTriggerResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data schemas.GitTriggerResourceModel

	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := triggers.DeleteById(r.Client, data.SpaceId.ValueString(), data.ID.ValueString()); err != nil {
		resp.Diagnostics.AddError("unable to delete Git Trigger", err.Error())
		return
	}
}

// gitTriggerUpdateRequest sends the description even when it is empty. Octopus
// keeps the stored description when a request leaves it out, and the client
// leaves an empty one out.
type gitTriggerUpdateRequest struct {
	*triggers.ProjectTrigger
	Description string `json:"Description"`
}

// expandGitTrigger loads the project of the trigger, because the trigger takes
// its space from it.
func (r *gitTriggerResource) expandGitTrigger(data *schemas.GitTriggerResourceModel) (*triggers.ProjectTrigger, error) {
	project, err := projects.GetByID(r.Client, data.SpaceId.ValueString(), data.ProjectId.ValueString())
	if err != nil {
		return nil, err
	}

	return triggers.NewProjectTrigger(
		data.Name.ValueString(),
		data.Description.ValueString(),
		data.IsDisabled.ValueBool(),
		project,
		actions.NewCreateReleaseAction(data.ChannelId.ValueString()),
		filters.NewGitTriggerFilter(convertListToGitTriggerSources(data.Sources)),
	), nil
}

// flattenGitTrigger writes what Octopus answered into data, which holds the
// planned or the prior values. Every kind of trigger lives in one collection, so
// an imported ID can name a trigger of another kind.
func flattenGitTrigger(gitTrigger *triggers.ProjectTrigger, data *schemas.GitTriggerResourceModel) error {
	filter, ok := gitTrigger.Filter.(*filters.GitTriggerFilter)
	if !ok {
		return fmt.Errorf("project trigger %s in space %s is not a Git trigger", gitTrigger.GetID(), gitTrigger.SpaceID)
	}
	action, ok := gitTrigger.Action.(*actions.CreateReleaseAction)
	if !ok {
		return fmt.Errorf("the Git trigger %s in space %s does not create a release, which this resource cannot manage", gitTrigger.GetID(), gitTrigger.SpaceID)
	}

	data.ID = types.StringValue(gitTrigger.GetID())
	data.Name = keepUntrimmedValue(data.Name, gitTrigger.Name)
	data.Description = keepUntrimmedValue(data.Description, gitTrigger.Description)
	data.ProjectId = types.StringValue(gitTrigger.ProjectID)
	data.SpaceId = types.StringValue(gitTrigger.SpaceID)
	data.IsDisabled = types.BoolValue(gitTrigger.IsDisabled)
	data.ChannelId = types.StringValue(action.ChannelID)
	data.Sources = convertGitTriggerSourcesToList(filter.Sources)
	return nil
}

// keepUntrimmedValue returns current when it differs from the value Octopus
// answered only in the surrounding white space. Octopus trims the name and the
// description, so a heredoc description would otherwise never match its
// configuration.
func keepUntrimmedValue(current types.String, answered string) types.String {
	if !current.IsNull() && !current.IsUnknown() && strings.TrimSpace(current.ValueString()) == answered {
		return current
	}
	return types.StringValue(answered)
}

func convertListToGitTriggerSources(list types.List) []filters.GitTriggerSource {
	gitTriggerSources := make([]filters.GitTriggerSource, 0, len(list.Elements()))

	for _, elem := range list.Elements() {
		obj := elem.(types.Object)
		attrs := obj.Attributes()

		deploymentActionSlug := attrs["deployment_action_slug"].(types.String).ValueString()
		gitDependencyName := attrs["git_dependency_name"].(types.String).ValueString()
		includeFilePaths := convertToStringSlice(attrs["include_file_paths"].(types.List))
		excludeFilePaths := convertToStringSlice(attrs["exclude_file_paths"].(types.List))

		gitTriggerSource := filters.GitTriggerSource{
			DeploymentActionSlug: deploymentActionSlug,
			GitDependencyName:    gitDependencyName,
			IncludeFilePaths:     includeFilePaths,
			ExcludeFilePaths:     excludeFilePaths,
		}

		gitTriggerSources = append(gitTriggerSources, gitTriggerSource)
	}

	return gitTriggerSources
}

// Returns an empty slice rather than nil, so an empty list is sent as [] rather than null
func convertToStringSlice(list types.List) []string {
	result := make([]string, 0, len(list.Elements()))
	for _, elem := range list.Elements() {
		result = append(result, elem.(types.String).ValueString())
	}
	return result
}

func convertGitTriggerSourcesToList(gitTriggerSources []filters.GitTriggerSource) types.List {
	var elements []attr.Value

	for _, source := range gitTriggerSources {
		attributes := map[string]attr.Value{
			"deployment_action_slug": types.StringValue(source.DeploymentActionSlug),
			"git_dependency_name":    types.StringValue(source.GitDependencyName),
			"include_file_paths":     convertStringSliceToList(source.IncludeFilePaths),
			"exclude_file_paths":     convertStringSliceToList(source.ExcludeFilePaths),
		}
		objectValue, _ := types.ObjectValue(sourcesObjectType(), attributes)
		elements = append(elements, objectValue)
	}

	listValue, _ := types.ListValue(types.ObjectType{AttrTypes: sourcesObjectType()}, elements)
	return listValue
}

func convertStringSliceToList(strings []string) types.List {
	var elements []attr.Value

	for _, str := range strings {
		elements = append(elements, types.StringValue(str))
	}

	listValue, _ := types.ListValue(types.StringType, elements)
	return listValue
}

func sourcesObjectType() map[string]attr.Type {
	return schemas.GitTriggerSourceObjectType()
}
