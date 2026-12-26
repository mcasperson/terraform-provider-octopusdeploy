package octopusdeploy_framework

import (
	"context"
	"errors"
	"fmt"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
	"github.com/hashicorp/terraform-plugin-log/tflog"
	"net/http"
)

type deploymentFreezeProjectResource struct {
	*Config
}

const description = "deployment freeze project scope"
const deploymentFreezeProjectResourceName = "deployment_freeze_project"

var _ resource.Resource = &deploymentFreezeProjectResource{}
var _ resource.ResourceWithConfigure = &deploymentFreezeProjectResource{}

func NewDeploymentFreezeProjectResource() resource.Resource {
	return &deploymentFreezeProjectResource{}
}

func (d *deploymentFreezeProjectResource) Metadata(_ context.Context, _ resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = util.GetTypeName(deploymentFreezeProjectResourceName)
}

func (d *deploymentFreezeProjectResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schemas.DeploymentFreezeProjectSchema{}.GetResourceSchema()
}

func (d *deploymentFreezeProjectResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	d.Config = ResourceConfiguration(req, resp)

	if d.Config != nil {
		resp.Diagnostics.Append(d.Config.EnsureResourceCompatibilityByVersion(deploymentFreezeProjectResourceName, "2025.1")...)
	}
}

func (d *deploymentFreezeProjectResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	internal.Mutex.Lock()
	defer internal.Mutex.Unlock()

	util.Create(ctx, description)

	var plan schemas.DeploymentFreezeProjectResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Debug(ctx, fmt.Sprintf("adding project (%s) to deployment freeze (%s)", plan.ProjectID.ValueString(), plan.DeploymentFreezeID.ValueString()))
	freeze, err := getDeploymentFreeze(d.Client, plan.DeploymentFreezeID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("cannot load deployment freeze", err.Error())
		return
	}
	if freeze.ProjectEnvironmentScope == nil {
		freeze.ProjectEnvironmentScope = map[string][]string{}
	}
	freeze.ProjectEnvironmentScope[plan.ProjectID.ValueString()] = util.ExpandStringList(plan.EnvironmentIDs)

	freeze, err = updateDeploymentFreeze(d.Client, freeze, freeze)
	if err != nil {
		resp.Diagnostics.AddError("error while updating deployment freeze", err.Error())
		return
	}

	plan.ID = types.StringValue(util.BuildCompositeId(plan.DeploymentFreezeID.ValueString(), plan.ProjectID.ValueString()))
	plan.EnvironmentIDs = mapEnvironmentIds(freeze.ProjectEnvironmentScope[plan.ProjectID.ValueString()])
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	tflog.Debug(ctx, fmt.Sprintf("scope for project (%s) added to deployment freeze (%s)", plan.ProjectID, plan.DeploymentFreezeID))
	util.Created(ctx, description)
}

func (d *deploymentFreezeProjectResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	util.Reading(ctx, description)
	var data schemas.DeploymentFreezeProjectResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	bits, err := util.SplitCompositeId(data.ID.ValueString(), "DeploymentFreezeID", "ProjectID")
	if err != nil {
		resp.Diagnostics.AddError("unable to load deployment freeze project scope", err.Error())
		return
	}
	freezeId := bits[0]
	projectId := bits[1]

	freeze, err := getDeploymentFreeze(d.Client, freezeId)
	if isUnusableDeploymentFreeze(err) {
		resp.Diagnostics.Append(warnAboutUnusableFreeze(freezeId, "This scope keeps the values of the last apply", err))
		return
	}
	if err != nil {
		var apiError *core.APIError
		if errors.As(err, &apiError) && apiError.StatusCode == http.StatusNotFound {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("unable to load deployment freeze", err.Error())
		return
	}

	data.EnvironmentIDs = mapEnvironmentIds(freeze.ProjectEnvironmentScope[projectId])
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
	util.Read(ctx, description)
}

func (d *deploymentFreezeProjectResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	internal.Mutex.Lock()
	defer internal.Mutex.Unlock()

	util.Update(ctx, description)

	var plan, state schemas.DeploymentFreezeProjectResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	freeze, err := getDeploymentFreeze(d.Client, state.DeploymentFreezeID.ValueString())
	if err != nil {
		var apiError *core.APIError
		if errors.As(err, &apiError) && apiError.StatusCode == http.StatusNotFound {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("unable to load deployment freeze", err.Error())
		return
	}

	tflog.Debug(ctx, fmt.Sprintf("updating project (%s) to deployment freeze (%s)", plan.ProjectID.ValueString(), plan.DeploymentFreezeID.ValueString()))
	if freeze.ProjectEnvironmentScope == nil {
		freeze.ProjectEnvironmentScope = map[string][]string{}
	}
	freeze.ProjectEnvironmentScope[plan.ProjectID.ValueString()] = util.ExpandStringList(plan.EnvironmentIDs)
	_, err = updateDeploymentFreeze(d.Client, freeze, freeze)
	if err != nil {
		resp.Diagnostics.AddError("error while updating deployment freeze", err.Error())
		return
	}

	plan.ID = types.StringValue(util.BuildCompositeId(plan.DeploymentFreezeID.ValueString(), plan.ProjectID.ValueString()))
	plan.EnvironmentIDs = mapEnvironmentIds(freeze.ProjectEnvironmentScope[plan.ProjectID.ValueString()])

	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	tflog.Debug(ctx, fmt.Sprintf("updated project (%s) to deployment freeze (%s)", plan.ProjectID.ValueString(), plan.DeploymentFreezeID.ValueString()))
	util.Updated(ctx, description)
}

func (d *deploymentFreezeProjectResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	internal.Mutex.Lock()
	defer internal.Mutex.Unlock()

	util.Delete(ctx, description)

	var data schemas.DeploymentFreezeProjectResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	freeze, err := getDeploymentFreeze(d.Client, data.DeploymentFreezeID.ValueString())
	if isUnusableDeploymentFreeze(err) {
		resp.Diagnostics.Append(warnAboutUnusableFreeze(data.DeploymentFreezeID.ValueString(), "The scope stays in Octopus until the freeze is removed", err))
		return
	}
	if err != nil {
		var apiError *core.APIError
		if errors.As(err, &apiError) && apiError.StatusCode == http.StatusNotFound {
			return
		}
		resp.Diagnostics.AddError("unable to load deployment freeze", err.Error())
		return
	}

	delete(freeze.ProjectEnvironmentScope, data.ProjectID.ValueString())
	_, err = updateDeploymentFreeze(d.Client, freeze, freeze)
	if isEndedDeploymentFreeze(err) {
		resp.Diagnostics.Append(warnAboutKeptFreezeScope(freeze))
		return
	}
	if err != nil {
		resp.Diagnostics.AddError(fmt.Sprintf("cannot remove project scope (%s) from deployment freeze (%s)", data.ProjectID.ValueString(), data.DeploymentFreezeID.ValueString()), err.Error())
	}

	tflog.Debug(ctx, fmt.Sprintf("scope for project (%s) removed from deployment freeze (%s)", data.ProjectID.ValueString(), data.DeploymentFreezeID.ValueString()))
	util.Deleted(ctx, description)
}

func mapEnvironmentIds(ids []string) basetypes.ListValue {
	environmentIDs := make([]attr.Value, len(ids))
	for i, envID := range ids {
		environmentIDs[i] = types.StringValue(envID)
	}
	environmentIdList, _ := types.ListValue(types.StringType, environmentIDs)
	return environmentIdList
}
