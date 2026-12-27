package octopusdeploy_framework

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/environments"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/extensions"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal/errors"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ resource.ResourceWithImportState = &environmentTypeResource{}
var _ resource.ResourceWithModifyPlan = &environmentTypeResource{}

type environmentTypeResource struct {
	*Config
}

const (
	environmentEmptySpaceID = "Attribute space_id is empty. Octopus creates the environment in the provider's space and answers the space's real ID, so the configuration would never match. Leave space_id out to use the provider's space."

	environmentZeroSortOrderOnCreate = "Attribute sort_order is 0. On create, Octopus replaces it with the number of environments the space holds, which appends the environment to the end of the list, so the configured value would never match. Leave sort_order out to append to the end, or give a positive position."
)

// environmentImportID is an environment ID, or a space ID and an environment ID. The client escapes
// the path segments, but a strict shape keeps an ID that names another collection out.
var environmentImportID = regexp.MustCompile(`^((?i:spaces)-\d+:)?(?i:environments)-\d+$`)

func NewEnvironmentResource() resource.Resource {
	return &environmentTypeResource{}
}

func (r *environmentTypeResource) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = util.GetTypeName("environment")
}

func (r *environmentTypeResource) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schemas.EnvironmentSchema{}.GetResourceSchema()
}

func (r *environmentTypeResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.Config = ResourceConfiguration(req, resp)
}

// ImportState accepts the ID of an environment in the provider's space, or <space-id>:<environment-id>.
func (*environmentTypeResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	if !environmentImportID.MatchString(req.ID) {
		resp.Diagnostics.AddError("Incorrect Import Identifier",
			fmt.Sprintf("%q is not an environment ID, such as Environments-1, or <space-id>:<environment-id>, such as Spaces-1:Environments-1.", req.ID))
		return
	}
	importFromTriggerSpace(ctx, req, resp, "id", "EnvironmentId", "Environments-1")
}

// ModifyPlan refuses the values Octopus replaces as it stores them, and replaces an environment that
// moves to another space, which an update cannot do.
func (r *environmentTypeResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() {
		return
	}

	var plan schemas.EnvironmentTypeResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if !plan.SpaceID.IsNull() && !plan.SpaceID.IsUnknown() && plan.SpaceID.ValueString() == "" {
		resp.Diagnostics.AddAttributeError(path.Root("space_id"), "Invalid Space ID", environmentEmptySpaceID)
	}

	if req.State.Raw.IsNull() {
		if !plan.SortOrder.IsNull() && !plan.SortOrder.IsUnknown() && plan.SortOrder.ValueInt64() == 0 {
			resp.Diagnostics.AddAttributeError(path.Root("sort_order"), "Invalid Sort Order", environmentZeroSortOrderOnCreate)
		}
		return
	}

	var state schemas.EnvironmentTypeResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// An update cannot move an environment between spaces. Octopus answers a space ID in its own
	// case, so only a change beyond the case replaces the environment.
	if state.SpaceID.ValueString() != "" && !plan.SpaceID.IsUnknown() && !strings.EqualFold(plan.SpaceID.ValueString(), state.SpaceID.ValueString()) {
		resp.RequiresReplace = append(resp.RequiresReplace, path.Root("space_id"))
	}
}

func (r *environmentTypeResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data schemas.EnvironmentTypeResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// The plan refuses these, but a value that was only known during the apply reaches here.
	if !data.SpaceID.IsNull() && !data.SpaceID.IsUnknown() && data.SpaceID.ValueString() == "" {
		resp.Diagnostics.AddAttributeError(path.Root("space_id"), "Invalid Space ID", environmentEmptySpaceID)
		return
	}
	if !data.SortOrder.IsNull() && !data.SortOrder.IsUnknown() && data.SortOrder.ValueInt64() == 0 {
		resp.Diagnostics.AddAttributeError(path.Root("sort_order"), "Invalid Sort Order", environmentZeroSortOrderOnCreate)
		return
	}

	newEnvironment := environments.NewEnvironment(data.Name.ValueString())
	newEnvironment.SpaceID = data.SpaceID.ValueString()
	newEnvironment.Slug = data.Slug.ValueString()
	newEnvironment.Description = data.Description.ValueString()
	newEnvironment.AllowDynamicInfrastructure = data.AllowDynamicInfrastructure.ValueBool()
	newEnvironment.UseGuidedFailure = data.UseGuidedFailure.ValueBool()
	newEnvironment.SortOrder = util.GetNumber(data.SortOrder)

	if !data.EnvironmentTags.IsNull() && !data.EnvironmentTags.IsUnknown() {
		newEnvironment.EnvironmentTags = util.ExpandStringSet(data.EnvironmentTags)
	}
	if len(data.JiraExtensionSettings.Elements()) > 0 {
		jiraExtensionSettings := mapJiraExtensionSettings(data.JiraExtensionSettings)
		if jiraExtensionSettings != nil {
			newEnvironment.ExtensionSettings = append(newEnvironment.ExtensionSettings, jiraExtensionSettings)
		}
	}
	if len(data.JiraServiceManagementExtensionSettings.Elements()) > 0 {
		jiraServiceManagementExtensionSettings := mapJiraServiceManagementExtensionSettings(data.JiraServiceManagementExtensionSettings)
		if jiraServiceManagementExtensionSettings != nil {
			newEnvironment.ExtensionSettings = append(newEnvironment.ExtensionSettings, jiraServiceManagementExtensionSettings)
		}
	}
	if len(data.ServiceNowExtensionSettings.Elements()) > 0 {
		serviceNowExtensionSettings := mapServiceNowExtensionSettings(data.ServiceNowExtensionSettings)
		if serviceNowExtensionSettings != nil {
			newEnvironment.ExtensionSettings = append(newEnvironment.ExtensionSettings, serviceNowExtensionSettings)
		}
	}

	env, err := environments.Add(r.Config.Client, newEnvironment)
	if err != nil {
		resp.Diagnostics.AddError("unable to create environment", err.Error())
		return
	}

	updateEnvironment(ctx, &data, env)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *environmentTypeResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data schemas.EnvironmentTypeResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	environment, err := environments.GetByID(r.Config.Client, data.SpaceID.ValueString(), data.ID.ValueString())
	if err != nil {
		if err := errors.ProcessApiErrorV2(ctx, resp, data, err, "environment"); err != nil {
			resp.Diagnostics.AddError("unable to load environment", err.Error())
		}
		return
	}

	updateEnvironment(ctx, &data, environment)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *environmentTypeResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var data, state schemas.EnvironmentTypeResourceModel

	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	env, err := environments.GetByID(r.Config.Client, state.SpaceID.ValueString(), state.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("unable to load environment", err.Error())
		return
	}

	updatedEnv := environments.NewEnvironment(data.Name.ValueString())
	updatedEnv.ID = env.ID
	updatedEnv.SpaceID = env.SpaceID
	updatedEnv.Slug = env.Slug
	if slug := data.Slug.ValueString(); slug != "" {
		updatedEnv.Slug = slug
	}
	updatedEnv.Description = data.Description.ValueString()
	updatedEnv.AllowDynamicInfrastructure = data.AllowDynamicInfrastructure.ValueBool()
	updatedEnv.UseGuidedFailure = data.UseGuidedFailure.ValueBool()
	updatedEnv.SortOrder = env.SortOrder
	if !data.SortOrder.IsNull() && !data.SortOrder.IsUnknown() {
		updatedEnv.SortOrder = util.GetNumber(data.SortOrder)
	}
	// The configuration leaves the tags to Octopus when it does not name them, and a request
	// without them would remove the ones it holds.
	updatedEnv.EnvironmentTags = env.EnvironmentTags
	if !data.EnvironmentTags.IsNull() && !data.EnvironmentTags.IsUnknown() {
		updatedEnv.EnvironmentTags = util.ExpandStringSet(data.EnvironmentTags)
	}
	// An update cannot move an environment between spaces; the plan replaces it when the
	// configuration names another one. Keep the space Octopus holds, in its own case.
	updatedEnv.SpaceID = env.SpaceID
	if len(data.JiraExtensionSettings.Elements()) > 0 {
		jiraExtensionSettings := mapJiraExtensionSettings(data.JiraExtensionSettings)
		if jiraExtensionSettings != nil {
			updatedEnv.ExtensionSettings = append(updatedEnv.ExtensionSettings, jiraExtensionSettings)
		}
	}
	if len(data.JiraServiceManagementExtensionSettings.Elements()) > 0 {
		jiraServiceManagementExtensionSettings := mapJiraServiceManagementExtensionSettings(data.JiraServiceManagementExtensionSettings)
		if jiraServiceManagementExtensionSettings != nil {
			updatedEnv.ExtensionSettings = append(updatedEnv.ExtensionSettings, jiraServiceManagementExtensionSettings)
		}
	}
	if len(data.ServiceNowExtensionSettings.Elements()) > 0 {
		serviceNowExtensionSettings := mapServiceNowExtensionSettings(data.ServiceNowExtensionSettings)
		if serviceNowExtensionSettings != nil {
			updatedEnv.ExtensionSettings = append(updatedEnv.ExtensionSettings, serviceNowExtensionSettings)
		}
	}

	updatedEnvironment, err := environments.Update(r.Config.Client, updatedEnv)
	if err != nil {
		resp.Diagnostics.AddError("unable to update environment", err.Error())
		return
	}

	updateEnvironment(ctx, &data, updatedEnvironment)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *environmentTypeResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data schemas.EnvironmentTypeResourceModel

	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// An environment that is already gone is deleted from the state, like a failed read of one.
	err := errors.RetryDelete(ctx, "deleting environment "+data.ID.ValueString(), func() error {
		return environments.DeleteByID(r.Config.Client, data.SpaceID.ValueString(), data.ID.ValueString())
	})
	if err != nil && !errors.IsNotFound(err) {
		resp.Diagnostics.AddError("unable to delete environment", err.Error())
		return
	}
}

func updateEnvironment(ctx context.Context, data *schemas.EnvironmentTypeResourceModel, environment *environments.Environment) {
	// Octopus answers an ID in its own case. Keep the case the configuration writes when both
	// mean the same ID, so a configuration that spells a space or environment ID differently
	// still reaches an empty plan.
	data.ID = keepIDCase(data.ID, environment.ID)
	data.SpaceID = keepIDCase(data.SpaceID, environment.SpaceID)
	data.Slug = types.StringValue(environment.Slug)
	data.Name = types.StringValue(environment.Name)
	data.Description = types.StringValue(environment.Description)
	// Both attributes carry a default, so a configuration never holds null; an import does, and
	// the imported state should hold what Octopus holds.
	data.AllowDynamicInfrastructure = types.BoolValue(environment.AllowDynamicInfrastructure)
	data.UseGuidedFailure = types.BoolValue(environment.UseGuidedFailure)
	data.SortOrder = types.Int64Value(int64(environment.SortOrder))

	// Octopus answers the canonical spelling of every tag, but resolves a tag name without regard
	// to case. Keep the spelling the configuration writes while the tags are the same ones. An
	// environment without tags holds an empty set, so an imported state matches a created one.
	if tags := util.BuildStringSetOrEmpty(environment.EnvironmentTags); !sameStringSet(data.EnvironmentTags, tags) {
		data.EnvironmentTags = tags
	}
	if len(environment.ExtensionSettings) != 0 {
		for _, extensionSettings := range environment.ExtensionSettings {
			switch extensionSettings.ExtensionID() {
			case extensions.JiraExtensionID:
				if jiraExtensionSettings, ok := extensionSettings.(*environments.JiraExtensionSettings); ok {
					data.JiraExtensionSettings, _ = types.ListValueFrom(
						ctx,
						types.ObjectType{AttrTypes: schemas.JiraExtensionSettingsObjectType()},
						[]any{schemas.MapJiraExtensionSettings(jiraExtensionSettings)},
					)
				}
			case extensions.JiraServiceManagementExtensionID:
				if jiraServiceManagementExtensionSettings, ok := extensionSettings.(*environments.JiraServiceManagementExtensionSettings); ok {
					data.JiraServiceManagementExtensionSettings, _ = types.ListValueFrom(
						ctx,
						types.ObjectType{AttrTypes: schemas.JiraServiceManagementExtensionSettingsObjectType()},
						[]any{schemas.MapJiraServiceManagementExtensionSettings(jiraServiceManagementExtensionSettings)},
					)
				}
			case extensions.ServiceNowExtensionID:
				if serviceNowExtensionSettings, ok := extensionSettings.(*environments.ServiceNowExtensionSettings); ok {
					data.ServiceNowExtensionSettings, _ = types.ListValueFrom(
						ctx,
						types.ObjectType{AttrTypes: schemas.ServiceNowExtensionSettingsObjectType()},
						[]any{schemas.MapServiceNowExtensionSettings(serviceNowExtensionSettings)},
					)
				}
			}
		}
	}
}

func mapJiraExtensionSettings(jiraExtensionSettings types.List) *environments.JiraExtensionSettings {
	obj := jiraExtensionSettings.Elements()[0].(types.Object)
	attrs := obj.Attributes()
	if environmentType, ok := attrs[schemas.EnvironmentJiraExtensionSettingsEnvironmentType].(types.String); ok && !environmentType.IsNull() {
		return environments.NewJiraExtensionSettings(environmentType.ValueString())
	}
	return nil
}

func mapJiraServiceManagementExtensionSettings(jiraServiceManagementExtensionSettings types.List) *environments.JiraServiceManagementExtensionSettings {
	obj := jiraServiceManagementExtensionSettings.Elements()[0].(types.Object)
	attrs := obj.Attributes()
	if isEnabled, ok := attrs[schemas.EnvironmentJiraServiceManagementExtensionSettingsIsEnabled].(types.Bool); ok && !isEnabled.IsNull() {
		return environments.NewJiraServiceManagementExtensionSettings(isEnabled.ValueBool())
	}
	return nil
}

func mapServiceNowExtensionSettings(serviceNowExtensionSettings types.List) *environments.ServiceNowExtensionSettings {
	obj := serviceNowExtensionSettings.Elements()[0].(types.Object)
	attrs := obj.Attributes()
	if isEnabled, ok := attrs[schemas.EnvironmentJiraServiceManagementExtensionSettingsIsEnabled].(types.Bool); ok && !isEnabled.IsNull() {
		return environments.NewServiceNowExtensionSettings(isEnabled.ValueBool())
	}
	return nil
}
