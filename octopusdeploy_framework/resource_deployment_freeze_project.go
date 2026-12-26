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

var freezeProjectID = regexp.MustCompile(`^(?i:projects)-[0-9]+$`)

type deploymentFreezeProjectResource struct {
	*Config
}

const description = "deployment freeze project scope"
const deploymentFreezeProjectResourceName = "deployment_freeze_project"

var _ resource.Resource = &deploymentFreezeProjectResource{}
var _ resource.ResourceWithConfigure = &deploymentFreezeProjectResource{}
var _ resource.ResourceWithModifyPlan = &deploymentFreezeProjectResource{}
var _ resource.ResourceWithImportState = &deploymentFreezeProjectResource{}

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

// ModifyPlan refuses two resources that give one project different environments, and warns about what the plan does not show.
func (d *deploymentFreezeProjectResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if d.Config == nil || d.Client == nil {
		return
	}
	var plan, state schemas.DeploymentFreezeProjectResourceModel
	if !req.State.Raw.IsNull() {
		resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	}
	if resp.Diagnostics.HasError() {
		return
	}
	if req.Plan.Raw.IsNull() {
		resp.Diagnostics.Append(d.warnAboutRemovedDuplicate(state.DeploymentFreezeID.ValueString(), state.ProjectID.ValueString(), false)...)
		return
	}
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	freezeID, projectID := plan.DeploymentFreezeID.ValueString(), plan.ProjectID.ValueString()
	sameFreeze := !plan.DeploymentFreezeID.IsUnknown() && strings.EqualFold(freezeID, state.DeploymentFreezeID.ValueString())
	sameProject := !plan.ProjectID.IsUnknown() && strings.EqualFold(projectID, state.ProjectID.ValueString())

	id := types.StringUnknown()
	if !plan.DeploymentFreezeID.IsUnknown() && !plan.ProjectID.IsUnknown() {
		id = types.StringValue(util.BuildCompositeId(freezeID, projectID))
	}
	resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("id"), id)...)

	environmentIDs, known := knownStrings(plan.EnvironmentIDs)
	if !known {
		return
	}
	if !id.IsUnknown() {
		if err := d.claimProjectScope(freezeID, projectID, environmentIDs); err != nil {
			resp.Diagnostics.AddError("Conflicting scopes of a deployment freeze", err.Error())
			return
		}
		if !sameFreeze || !sameProject {
			resp.Diagnostics.Append(d.warnAboutReplacedScope(freezeID, projectID, environmentIDs)...)
		} else if resp.Plan.Raw.Equal(req.State.Raw) {
			resp.Diagnostics.Append(d.warnAboutRemovedDuplicate(freezeID, projectID, true)...)
		}
	}
	if !plan.ProjectID.IsUnknown() && (!sameProject || !sameIDs(environmentIDs, util.StringElements(state.EnvironmentIDs))) {
		resp.Diagnostics.Append(d.warnAboutOtherSpace(projectID, environmentIDs)...)
	}
}

func (d *deploymentFreezeProjectResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	util.Create(ctx, description)

	var plan schemas.DeploymentFreezeProjectResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	freezeID, projectID := plan.DeploymentFreezeID.ValueString(), plan.ProjectID.ValueString()
	if err := d.writeProjectScope(ctx, freezeID, projectID, "", util.StringElements(plan.EnvironmentIDs)); err != nil {
		resp.Diagnostics.AddError("cannot add the project to the deployment freeze", err.Error())
		return
	}

	plan.ID = types.StringValue(util.BuildCompositeId(freezeID, projectID))
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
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
	freezeID, projectID := bits[0], bits[1]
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

	heldID, environmentIDs, found := projectFreezeScope(freeze, projectID)
	if isImport {
		if !found {
			resp.Diagnostics.AddError("Cannot import non-existent remote object",
				fmt.Sprintf("The deployment freeze %q (%s) has no scope for project %s, or the user of the provider cannot view it.", freeze.Name, freeze.ID, projectID))
			return
		}
		data.ID = types.StringValue(util.BuildCompositeId(freeze.ID, heldID))
		data.DeploymentFreezeID, data.ProjectID = types.StringValue(freeze.ID), types.StringValue(heldID)
	}
	// A scope that is missing stays in the state without environments. Octopus also hides it from a user who cannot view the
	// project, and a destroy would then report success and leave the project frozen.
	if !sameIDs(util.StringElements(data.EnvironmentIDs), environmentIDs) || data.EnvironmentIDs.IsNull() {
		data.EnvironmentIDs = util.FlattenStringList(environmentIDs)
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
	util.Read(ctx, description)
}

func (d *deploymentFreezeProjectResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	util.Update(ctx, description)

	var plan, state schemas.DeploymentFreezeProjectResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	freezeID, projectID := plan.DeploymentFreezeID.ValueString(), plan.ProjectID.ValueString()
	previousID := state.ProjectID.ValueString()
	if strings.EqualFold(previousID, projectID) {
		previousID = ""
	}
	if err := d.writeProjectScope(ctx, freezeID, projectID, previousID, util.StringElements(plan.EnvironmentIDs)); err != nil {
		resp.Diagnostics.AddError("cannot update the project in the deployment freeze", err.Error())
		return
	}

	plan.ID = types.StringValue(util.BuildCompositeId(freezeID, projectID))
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	util.Updated(ctx, description)
}

func (d *deploymentFreezeProjectResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	util.Delete(ctx, description)

	var data schemas.DeploymentFreezeProjectResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	freezeID, projectID := data.DeploymentFreezeID.ValueString(), data.ProjectID.ValueString()
	writtenByThisRun := func() bool {
		_, written := d.freezeScopeWrites.Load(freezeScopeKey(freezeID, projectID))
		return written
	}
	if writtenByThisRun() {
		return
	}
	freeze, err := changeDeploymentFreeze(ctx, d.Client, freezeID, freezeChange{
		edit:    func(freeze *deploymentFreezeDocument) { d.releaseProjectScope(freeze, projectID) },
		written: func() {},
		holds: func(freeze *deploymentFreezeDocument) bool {
			_, _, found := projectFreezeScope(freeze, projectID)
			return !found || writtenByThisRun()
		},
	})
	switch {
	case err == nil || errors.IsNotFound(err):
	case isUnusableDeploymentFreeze(err):
		resp.Diagnostics.Append(warnAboutUnusableFreeze(freezeID, "The scope stays in Octopus until the freeze is removed", err))
	case isEndedDeploymentFreeze(err):
		resp.Diagnostics.Append(warnAboutKeptFreezeScope(freeze))
	default:
		resp.Diagnostics.AddError(fmt.Sprintf("cannot remove project scope (%s) from deployment freeze (%s)", projectID, freezeID), explainFreezeRefusal(freezeID, freeze, err).Error())
		return
	}
	util.Deleted(ctx, description)
}

func (d *deploymentFreezeProjectResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	freezeID, projectID, _ := strings.Cut(req.ID, ":")
	if !deploymentFreezeID.MatchString(freezeID) || !freezeProjectID.MatchString(projectID) {
		resp.Diagnostics.AddError("Incorrect Import Identifier",
			fmt.Sprintf("Expected <deployment-freeze-id>:<project-id>, such as DeploymentFreezes-1:Projects-2. Got: %q", req.ID))
		return
	}
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
