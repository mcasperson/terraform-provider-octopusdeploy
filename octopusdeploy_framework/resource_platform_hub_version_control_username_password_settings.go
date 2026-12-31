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

type platformHubVersionControlUsernamePasswordSettingsResource struct {
	*Config
}

var _ resource.Resource = &platformHubVersionControlUsernamePasswordSettingsResource{}
var _ resource.ResourceWithImportState = &platformHubVersionControlUsernamePasswordSettingsResource{}

func NewPlatformHubVersionControlUsernamePasswordSettingsResource() resource.Resource {
	return &platformHubVersionControlUsernamePasswordSettingsResource{}
}

func (r *platformHubVersionControlUsernamePasswordSettingsResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = util.GetTypeName("platform_hub_version_control_username_password_settings")
}

func (r *platformHubVersionControlUsernamePasswordSettingsResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schemas.PlatformHubVersionControlUsernamePasswordSettingsSchema{}.GetResourceSchema()
}

func (r *platformHubVersionControlUsernamePasswordSettingsResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.Config = ResourceConfiguration(req, resp)
}

func (r *platformHubVersionControlUsernamePasswordSettingsResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan schemas.PlatformHubVersionControlUsernamePasswordSettingsResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Debug(ctx, "Creating platform hub version control username password settings")

	updated, err := updatePlatformHubVersionControlSettings(r.Client, newPlatformHubVersionControlUsernamePasswordSettingsRequest(plan))
	if err != nil {
		resp.Diagnostics.AddError("Error creating platform hub version control settings", err.Error())
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, flattenPlatformHubVersionControlUsernamePasswordSettings(updated, plan))...)
}

func (r *platformHubVersionControlUsernamePasswordSettingsResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state schemas.PlatformHubVersionControlUsernamePasswordSettingsResourceModel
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
	if !isPlatformHubVersionControlConfiguredWith(settings, platformHubVersionControlCredentialTypeUsernamePassword) {
		resp.State.RemoveResource(ctx)
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, flattenPlatformHubVersionControlUsernamePasswordSettings(settings, state))...)
}

func (r *platformHubVersionControlUsernamePasswordSettingsResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan schemas.PlatformHubVersionControlUsernamePasswordSettingsResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Debug(ctx, "Updating platform hub version control username password settings")

	updated, err := updatePlatformHubVersionControlSettings(r.Client, newPlatformHubVersionControlUsernamePasswordSettingsRequest(plan))
	if err != nil {
		resp.Diagnostics.AddError("Error updating platform hub version control settings", err.Error())
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, flattenPlatformHubVersionControlUsernamePasswordSettings(updated, plan))...)
}

// Delete only forgets the settings, like the other Platform Hub version control resources: the
// server has no endpoint that removes the configuration.
func (r *platformHubVersionControlUsernamePasswordSettingsResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state schemas.PlatformHubVersionControlUsernamePasswordSettingsResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.AddWarning(
		"Platform Hub version control settings removed from state",
		"The configuration remains on the server and must be manually removed if needed.",
	)
}

func (r *platformHubVersionControlUsernamePasswordSettingsResource) ImportState(ctx context.Context, _ resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	settings, err := getPlatformHubVersionControlSettings(r.Client)
	if err != nil {
		resp.Diagnostics.AddError("Error importing platform hub version control settings", err.Error())
		return
	}

	if !isPlatformHubVersionControlConfiguredWith(settings, platformHubVersionControlCredentialTypeUsernamePassword) {
		resp.Diagnostics.AddError("Invalid credentials type", "Platform hub version control settings do not use username/password credentials")
		return
	}

	// Octopus never returns the password, so it stays null until one apply writes it back.
	model := flattenPlatformHubVersionControlUsernamePasswordSettings(settings, schemas.PlatformHubVersionControlUsernamePasswordSettingsResourceModel{})
	model.Password = types.StringNull()
	resp.Diagnostics.Append(resp.State.Set(ctx, model)...)
}

func newPlatformHubVersionControlUsernamePasswordSettingsRequest(plan schemas.PlatformHubVersionControlUsernamePasswordSettingsResourceModel) *platformHubVersionControlSettings {
	password := plan.Password.ValueString()
	return newPlatformHubVersionControlSettingsRequest(plan.PlatformHubVersionControlSettingsCommonModel, platformHubVersionControlCredentials{
		Type:     platformHubVersionControlCredentialTypeUsernamePassword,
		Username: plan.Username.ValueString(),
		Password: &platformHubVersionControlSensitiveValue{HasValue: true, NewValue: &password},
	})
}

// flattenPlatformHubVersionControlUsernamePasswordSettings carries the password over from the
// previous state or plan, because Octopus never returns it.
func flattenPlatformHubVersionControlUsernamePasswordSettings(settings *platformHubVersionControlSettings, previous schemas.PlatformHubVersionControlUsernamePasswordSettingsResourceModel) *schemas.PlatformHubVersionControlUsernamePasswordSettingsResourceModel {
	model := &schemas.PlatformHubVersionControlUsernamePasswordSettingsResourceModel{
		Username: types.StringValue(settings.Credentials.Username),
		Password: previous.Password,
		PlatformHubVersionControlSettingsCommonModel: flattenPlatformHubVersionControlSettingsCommon(settings),
	}
	model.ID = types.StringValue(schemas.PlatformHubVersionControlSettingsID)
	return model
}
