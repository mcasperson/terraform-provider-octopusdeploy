package octopusdeploy_framework

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal/errors"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var freezeTenantImportID = regexp.MustCompile(`^(?i:deploymentfreezes)-[0-9]+:(?i:tenants)-[0-9]+:(?i:projects)-[0-9]+:(?i:environments)-[0-9]+$`)

type deploymentFreezeTenantResource struct {
	*Config
}

const tenantDescription = "deployment freeze tenant scope"
const deploymentFreezeTenantResourceName = "deployment_freeze_tenant"

var _ resource.Resource = &deploymentFreezeTenantResource{}
var _ resource.ResourceWithConfigure = &deploymentFreezeTenantResource{}
var _ resource.ResourceWithModifyPlan = &deploymentFreezeTenantResource{}
var _ resource.ResourceWithImportState = &deploymentFreezeTenantResource{}

func NewDeploymentFreezeTenantResource() resource.Resource {
	return &deploymentFreezeTenantResource{}
}

func (d *deploymentFreezeTenantResource) Metadata(_ context.Context, _ resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = util.GetTypeName(deploymentFreezeTenantResourceName)
}

func (d *deploymentFreezeTenantResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schemas.DeploymentFreezeTenantSchema{}.GetResourceSchema()
}

func (d *deploymentFreezeTenantResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	d.Config = ResourceConfiguration(req, resp)

	if d.Config != nil {
		resp.Diagnostics.Append(d.Config.EnsureResourceCompatibilityByVersion(deploymentFreezeTenantResourceName, "2025.1")...)
	}
}

func plannedTenantScope(model schemas.DeploymentFreezeTenantResourceModel) freezeTenantScope {
	return freezeTenantScope{TenantId: model.TenantID.ValueString(), ProjectId: model.ProjectID.ValueString(), EnvironmentId: model.EnvironmentID.ValueString()}
}

// storedTenantScope takes the scope from the ID, because the environment is null in the state when Octopus did not answer the scope.
func storedTenantScope(model schemas.DeploymentFreezeTenantResourceModel) (freezeID string, scope freezeTenantScope, err error) {
	bits, err := util.SplitCompositeId(model.ID.ValueString(), "DeploymentFreezeID", "TenantID", "ProjectID", "EnvironmentID")
	if err != nil {
		return "", scope, err
	}
	return bits[0], freezeTenantScope{TenantId: bits[1], ProjectId: bits[2], EnvironmentId: bits[3]}, nil
}

// ModifyPlan plans the ID, and warns about what the plan does not show.
func (d *deploymentFreezeTenantResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if d.Config == nil || d.Client == nil {
		return
	}
	if req.Plan.Raw.IsNull() {
		var state schemas.DeploymentFreezeTenantResourceModel
		resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
		if freezeID, scope, err := storedTenantScope(state); err == nil {
			resp.Diagnostics.Append(d.warnAboutRemovedDuplicate(freezeID, scope.id(), false)...)
		}
		return
	}
	var plan schemas.DeploymentFreezeTenantResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(d.warnAboutUncheckedTenants()...)
	if plan.DeploymentFreezeID.IsUnknown() || plan.TenantID.IsUnknown() || plan.ProjectID.IsUnknown() || plan.EnvironmentID.IsUnknown() {
		return
	}
	freezeID, scope := plan.DeploymentFreezeID.ValueString(), plannedTenantScope(plan)
	resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("id"), util.BuildCompositeId(freezeID, scope.id()))...)
	if resp.Plan.Raw.Equal(req.State.Raw) {
		resp.Diagnostics.Append(d.warnAboutRemovedDuplicate(freezeID, scope.id(), true)...)
	}
}

func (d *deploymentFreezeTenantResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	util.Create(ctx, tenantDescription)

	var plan schemas.DeploymentFreezeTenantResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	freezeID, scope := plan.DeploymentFreezeID.ValueString(), plannedTenantScope(plan)
	if err := d.writeTenantScope(ctx, freezeID, scope, nil); err != nil {
		resp.Diagnostics.AddError("cannot add the tenant to the deployment freeze", err.Error())
		return
	}

	plan.ID = types.StringValue(util.BuildCompositeId(freezeID, scope.id()))
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	util.Created(ctx, tenantDescription)
}

func (d *deploymentFreezeTenantResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	util.Reading(ctx, tenantDescription)

	var data schemas.DeploymentFreezeTenantResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	freezeID, scope, err := storedTenantScope(data)
	if err != nil {
		resp.Diagnostics.AddError("unable to load deployment freeze tenant scope", err.Error())
		return
	}
	isImport := data.DeploymentFreezeID.IsNull()

	freeze, err := getDeploymentFreeze(d.Client, freezeID)
	if isUnusableDeploymentFreeze(err) && !isImport {
		resp.Diagnostics.Append(warnAboutUnusableFreeze(freezeID, "This scope keeps the values of the last apply", err))
		return
	}
	if errors.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("unable to load deployment freeze", err.Error())
		return
	}

	found := scope.isIn(freeze)
	switch {
	case isImport && !found:
		resp.Diagnostics.AddError("Cannot import non-existent remote object",
			fmt.Sprintf("The deployment freeze %q (%s) has no scope for %s, or the user of the provider cannot view it.", freeze.Name, freeze.ID, scope.id()))
		return
	case isImport:
		for _, held := range freeze.TenantProjectEnvironmentScope {
			if scope.matches(held) {
				scope = freezeTenantScope(held)
			}
		}
		data.ID = types.StringValue(util.BuildCompositeId(freeze.ID, scope.id()))
		data.DeploymentFreezeID, data.TenantID = types.StringValue(freeze.ID), types.StringValue(scope.TenantId)
		data.ProjectID, data.EnvironmentID = types.StringValue(scope.ProjectId), types.StringValue(scope.EnvironmentId)
	case !found:
		// A scope that is missing stays in the state without its environment, so that the next plan adds it again. Octopus also hides
		// it from a user who cannot view the tenant, and a destroy would then report success and leave the tenant frozen.
		data.EnvironmentID = types.StringNull()
	case data.EnvironmentID.IsNull():
		data.EnvironmentID = types.StringValue(scope.EnvironmentId)
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
	util.Read(ctx, tenantDescription)
}

func (d *deploymentFreezeTenantResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	util.Update(ctx, tenantDescription)

	var plan, state schemas.DeploymentFreezeTenantResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	_, previous, err := storedTenantScope(state)
	if err != nil {
		resp.Diagnostics.AddError("unable to load deployment freeze tenant scope", err.Error())
		return
	}
	freezeID, scope := plan.DeploymentFreezeID.ValueString(), plannedTenantScope(plan)
	if err := d.writeTenantScope(ctx, freezeID, scope, &previous); err != nil {
		resp.Diagnostics.AddError("cannot update the tenant in the deployment freeze", err.Error())
		return
	}

	plan.ID = types.StringValue(util.BuildCompositeId(freezeID, scope.id()))
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	util.Updated(ctx, tenantDescription)
}

func (d *deploymentFreezeTenantResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	util.Delete(ctx, tenantDescription)

	var data schemas.DeploymentFreezeTenantResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	freezeID, scope, err := storedTenantScope(data)
	if err != nil {
		resp.Diagnostics.AddError("unable to load deployment freeze tenant scope", err.Error())
		return
	}
	resp.Diagnostics.Append(d.removeTenantScope(ctx, freezeID, scope)...)
	if !resp.Diagnostics.HasError() {
		util.Deleted(ctx, tenantDescription)
	}
}

func (d *deploymentFreezeTenantResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	if !freezeTenantImportID.MatchString(req.ID) {
		resp.Diagnostics.AddError("Incorrect Import Identifier",
			fmt.Sprintf("Expected <deployment-freeze-id>:<tenant-id>:<project-id>:<environment-id>, such as DeploymentFreezes-1:Tenants-2:Projects-3:Environments-4. Got: %q", strings.TrimSpace(req.ID)))
		return
	}
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
