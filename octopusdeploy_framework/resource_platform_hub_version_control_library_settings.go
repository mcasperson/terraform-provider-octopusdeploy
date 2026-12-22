package octopusdeploy_framework

import (
	"context"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal/errors"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

type platformHubVersionControlLibrarySettingsResource struct {
	*Config
}

var _ resource.Resource = &platformHubVersionControlLibrarySettingsResource{}
var _ resource.ResourceWithImportState = &platformHubVersionControlLibrarySettingsResource{}

func NewPlatformHubVersionControlLibrarySettingsResource() resource.Resource {
	return &platformHubVersionControlLibrarySettingsResource{}
}

func (r *platformHubVersionControlLibrarySettingsResource) Metadata(_ context.Context, _ resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = util.GetTypeName(schemas.PlatformHubVersionControlLibrarySettingsResourceName)
}

func (r *platformHubVersionControlLibrarySettingsResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schemas.PlatformHubVersionControlLibrarySettingsSchema{}.GetResourceSchema()
}

func (r *platformHubVersionControlLibrarySettingsResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.Config = ResourceConfiguration(req, resp)
}

func (r *platformHubVersionControlLibrarySettingsResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan schemas.PlatformHubVersionControlLibrarySettingsResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Debug(ctx, "Creating platform hub version control library settings")

	updated, err := updatePlatformHubVersionControlSettings(r.Client, newPlatformHubVersionControlLibrarySettingsRequest(plan))
	if err != nil {
		resp.Diagnostics.AddError("Error creating platform hub version control settings", err.Error())
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, flattenPlatformHubVersionControlLibrarySettings(updated))...)
}

func (r *platformHubVersionControlLibrarySettingsResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state schemas.PlatformHubVersionControlLibrarySettingsResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	settings, err := getPlatformHubVersionControlSettings(r.Client)
	if err != nil {
		if err := errors.ProcessApiErrorV2(ctx, resp, state, err, "platform hub version control settings"); err != nil {
			resp.Diagnostics.AddError("unable to load platform hub version control settings", err.Error())
		}
		return
	}

	// Another credential type, or no configuration at all, means these settings no longer exist.
	if !isPlatformHubVersionControlConfiguredWith(settings, platformHubVersionControlCredentialTypeReference) {
		resp.State.RemoveResource(ctx)
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, flattenPlatformHubVersionControlLibrarySettings(settings))...)
}

func (r *platformHubVersionControlLibrarySettingsResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan schemas.PlatformHubVersionControlLibrarySettingsResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Debug(ctx, "Updating platform hub version control library settings")

	updated, err := updatePlatformHubVersionControlSettings(r.Client, newPlatformHubVersionControlLibrarySettingsRequest(plan))
	if err != nil {
		resp.Diagnostics.AddError("Error updating platform hub version control settings", err.Error())
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, flattenPlatformHubVersionControlLibrarySettings(updated))...)
}

// Delete only forgets the settings, like the other Platform Hub version control resources: the
// server has no endpoint that removes the configuration.
func (r *platformHubVersionControlLibrarySettingsResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state schemas.PlatformHubVersionControlLibrarySettingsResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.AddWarning(
		"Platform Hub version control settings removed from state",
		"The configuration remains on the server and must be manually removed if needed.",
	)
}

func (r *platformHubVersionControlLibrarySettingsResource) ImportState(ctx context.Context, _ resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	settings, err := getPlatformHubVersionControlSettings(r.Client)
	if err != nil {
		resp.Diagnostics.AddError("Error importing platform hub version control settings", err.Error())
		return
	}

	if !isPlatformHubVersionControlConfiguredWith(settings, platformHubVersionControlCredentialTypeReference) {
		resp.Diagnostics.AddError("Invalid credentials type", "Platform hub version control settings do not use a Platform Hub Git credential from the library")
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, flattenPlatformHubVersionControlLibrarySettings(settings))...)
}

func newPlatformHubVersionControlLibrarySettingsRequest(plan schemas.PlatformHubVersionControlLibrarySettingsResourceModel) *platformHubVersionControlSettings {
	return newPlatformHubVersionControlSettingsRequest(plan.PlatformHubVersionControlSettingsCommonModel, platformHubVersionControlCredentials{
		Type: platformHubVersionControlCredentialTypeReference,
		ID:   plan.GitCredentialID.ValueString(),
	})
}

func flattenPlatformHubVersionControlLibrarySettings(settings *platformHubVersionControlSettings) *schemas.PlatformHubVersionControlLibrarySettingsResourceModel {
	model := &schemas.PlatformHubVersionControlLibrarySettingsResourceModel{
		GitCredentialID: types.StringValue(settings.Credentials.ID),
		PlatformHubVersionControlSettingsCommonModel: flattenPlatformHubVersionControlSettingsCommon(settings),
	}
	model.ID = types.StringValue(schemas.PlatformHubVersionControlSettingsID)
	return model
}
