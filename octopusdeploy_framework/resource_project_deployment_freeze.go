package octopusdeploy_framework

import (
	"context"
	"fmt"
	"time"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/deploymentfreezes"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal/errors"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework-timetypes/timetypes"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
)

const projectDeploymentFreezeResourceName = "project_deployment_freeze"

type projectDeploymentFreezeModel struct {
	OwnerID        types.String `tfsdk:"owner_id"`
	EnvironmentIDs types.List   `tfsdk:"environment_ids"`
	deploymentFreezeModel
}

type projectDeploymentFreezeResource struct {
	*Config
}

var _ resource.Resource = &projectDeploymentFreezeResource{}
var _ resource.ResourceWithModifyPlan = &projectDeploymentFreezeResource{}
var _ resource.ResourceWithImportState = &projectDeploymentFreezeResource{}

func NewProjectDeploymentFreezeResource() resource.Resource {
	return &projectDeploymentFreezeResource{}
}

func (f *projectDeploymentFreezeResource) Metadata(_ context.Context, _ resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = util.GetTypeName(projectDeploymentFreezeResourceName)
}

func (f *projectDeploymentFreezeResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schemas.ProjectDeploymentFreezeSchema{}.GetResourceSchema()
}

func (f *projectDeploymentFreezeResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	f.Config = ResourceConfiguration(req, resp)
	if f.Config != nil {
		resp.Diagnostics.Append(f.Config.EnsureResourceCompatibilityByVersion(projectDeploymentFreezeResourceName, "2025.1")...)
	}
}

func (f *projectDeploymentFreezeResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	internal.Mutex.Lock()
	defer internal.Mutex.Unlock()

	var state *projectDeploymentFreezeModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	deploymentFreeze, err := getDeploymentFreeze(f.Config.Client, state.GetID())
	if isUnusableDeploymentFreeze(err) && !state.Name.IsNull() {
		resp.Diagnostics.Append(warnAboutUnusableFreeze(state.GetID(), "The freeze keeps the values of the last apply", err))
		return
	}
	if err != nil {
		if err := errors.ProcessApiErrorV2(ctx, resp, state, err, "project deployment freeze"); err != nil {
			resp.Diagnostics.AddError("unable to load project deployment freeze", err.Error())
		}
		return
	}

	resp.Diagnostics.Append(mapFromProjectDeploymentFreezeToState(ctx, state, deploymentFreeze)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if _, _, found := projectFreezeScope(deploymentFreeze, state.OwnerID.ValueString()); !found {
		resp.Diagnostics.AddWarning("The freeze blocks nothing for its project",
			fmt.Sprintf("Octopus reports no scope for project %s in the freeze %q (%s), so it stops no deployment for that project.", state.OwnerID.ValueString(), deploymentFreeze.Name, deploymentFreeze.ID))
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (f *projectDeploymentFreezeResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	internal.Mutex.Lock()
	defer internal.Mutex.Unlock()

	var plan *projectDeploymentFreezeModel
	diags := req.Plan.Get(ctx, &plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	deploymentFreeze, diags := mapFromStateToProjectDeploymentFreeze(plan)
	if diags.HasError() {
		resp.Diagnostics.Append(diags...)
		return
	}

	createdFreeze, err := addDeploymentFreeze(f.Config.Client, deploymentFreeze)
	if err != nil {
		resp.Diagnostics.AddError("error while creating project deployment freeze", err.Error())
		return
	}

	resp.Diagnostics.Append(mapFromProjectDeploymentFreezeToState(ctx, plan, createdFreeze)...)
	resp.Diagnostics.Append(warnAboutFinishedSchedule(createdFreeze)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)
}

func (f *projectDeploymentFreezeResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	internal.Mutex.Lock()
	defer internal.Mutex.Unlock()

	var plan *projectDeploymentFreezeModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	existingFreeze, err := getDeploymentFreeze(f.Config.Client, plan.ID.ValueString())
	if isUnusableDeploymentFreeze(err) {
		resp.Diagnostics.AddError("Octopus can no longer evaluate the project deployment freeze", fmt.Sprintf("It cannot be updated, because Octopus does not answer its scopes. "+
			"Replace it with terraform apply -replace.\n\n%s", err))
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("unable to load project deployment freeze", err.Error())
		return
	}

	updatedFreeze, diags := mapFromStateToProjectDeploymentFreeze(plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Octopus only allows scopes for the owner project on a project freeze, so only the owner scope
	// is sent; any other project scope would make the write fail. Tenant scopes are preserved,
	// because a write that leaves them out would remove them.
	updatedFreeze.TenantProjectEnvironmentScope = existingFreeze.TenantProjectEnvironmentScope
	updatedFreeze.OwnerId = plan.OwnerID.ValueString()
	updatedFreeze.ID = existingFreeze.ID

	updatedFreeze, err = updateDeploymentFreeze(f.Config.Client, existingFreeze, updatedFreeze)
	if err != nil {
		resp.Diagnostics.AddError("error while updating project deployment freeze", err.Error())
		return
	}

	diags.Append(mapFromProjectDeploymentFreezeToState(ctx, plan, updatedFreeze)...)
	if diags.HasError() {
		resp.Diagnostics.Append(diags...)
	}
	resp.Diagnostics.Append(warnAboutFinishedSchedule(updatedFreeze)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)
}

func (f *projectDeploymentFreezeResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	internal.Mutex.Lock()
	defer internal.Mutex.Unlock()

	var state *projectDeploymentFreezeModel
	diags := req.State.Get(ctx, &state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	// The freeze is not read first, because that fails for one that Octopus can no longer evaluate,
	// and Octopus refuses to change a freeze that has ended.
	freeze := &deploymentfreezes.DeploymentFreeze{}
	freeze.ID = state.GetID()
	if err := deploymentfreezes.Delete(f.Config.Client, freeze); err != nil && !errors.IsNotFound(err) {
		resp.Diagnostics.AddError("unable to delete project deployment freeze", err.Error())
	}
}

func (f *projectDeploymentFreezeResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	if !deploymentFreezeID.MatchString(req.ID) {
		resp.Diagnostics.AddError("Incorrect Import Identifier", fmt.Sprintf("%q is not the ID of a deployment freeze, such as DeploymentFreezes-1.", req.ID))
		return
	}
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

func (f *projectDeploymentFreezeResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() {
		return
	}
	var start, end timetypes.RFC3339
	var configured types.Object
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("start"), &start)...)
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("end"), &end)...)
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("recurring_schedule"), &configured)...)
	if resp.Diagnostics.HasError() {
		return
	}

	from, startErr := time.Parse(time.RFC3339, start.ValueString())
	until, endErr := time.Parse(time.RFC3339, end.ValueString())
	if startErr == nil && endErr == nil && !until.After(from) {
		resp.Diagnostics.AddAttributeError(path.Root("end"), "Invalid deployment freeze", "end must be after start.")
		return
	}
	if configured.IsNull() || configured.IsUnknown() {
		if startErr == nil && endErr == nil && !until.After(time.Now()) {
			resp.Diagnostics.AddAttributeError(path.Root("end"), "Invalid deployment freeze", "Without a recurring_schedule, end must be in the future.")
		}
		return
	}

	var schedule recurringScheduleModel
	resp.Diagnostics.Append(configured.As(ctx, &schedule, basetypes.ObjectAsOptions{})...)
	if resp.Diagnostics.HasError() {
		return
	}
	if schedule.UtcOffsetInMinutes.IsNull() {
		schedule.UtcOffsetInMinutes = types.Int64Unknown()
		if startErr == nil {
			_, seconds := from.Zone()
			schedule.UtcOffsetInMinutes = types.Int64Value(int64(seconds / 60))
		}
		resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("recurring_schedule").AtName("utc_offset_in_minutes"), schedule.UtcOffsetInMinutes)...)
	}
	if startErr != nil || endErr != nil || schedule.UtcOffsetInMinutes.IsUnknown() {
		return
	}
	zone := time.FixedZone("", int(schedule.UtcOffsetInMinutes.ValueInt64())*60)
	for _, warning := range deploymentFreezeWarnings(schedule, from.In(zone), until.In(zone)) {
		resp.Diagnostics.AddAttributeWarning(path.Root("recurring_schedule"), "Check when the deployment freeze applies", warning)
	}
}

func mapFromStateToProjectDeploymentFreeze(state *projectDeploymentFreezeModel) (*deploymentFreezeDocument, diag.Diagnostics) {
	var diags diag.Diagnostics
	start, startDiags := state.Start.ValueRFC3339Time()
	diags.Append(startDiags...)
	end, endDiags := state.End.ValueRFC3339Time()
	diags.Append(endDiags...)
	if diags.HasError() {
		return nil, diags
	}

	freeze := &deploymentFreezeDocument{}
	freeze.OwnerId = state.OwnerID.ValueString()
	freeze.Name = state.Name.ValueString()
	freeze.Start = utcTime(start)
	freeze.End = utcTime(end)
	if state.EnvironmentIDs.IsNull() || state.EnvironmentIDs.IsUnknown() {
		diags.AddError("environment_ids is required", "Set at least one environment ID; Octopus accepts a freeze without them, but the apply then fails with an inconsistent result.")
		return nil, diags
	}
	freeze.ProjectEnvironmentScope = map[string][]string{
		state.OwnerID.ValueString(): util.ExpandStringList(state.EnvironmentIDs),
	}

	if state.RecurringSchedule != nil {
		var daysOfWeek []string
		if !state.RecurringSchedule.DaysOfWeek.IsNull() {
			diags.Append(state.RecurringSchedule.DaysOfWeek.ElementsAs(context.TODO(), &daysOfWeek, false)...)
			if diags.HasError() {
				return nil, diags
			}
		}
		utcOffsetInMinutes, offsetDiags := recurringScheduleOffset(state.Start, state.RecurringSchedule.UtcOffsetInMinutes)
		diags.Append(offsetDiags...)
		if diags.HasError() {
			return nil, diags
		}
		freeze.RecurringSchedule = &deploymentFreezeSchedule{RecurringSchedule: deploymentfreezes.RecurringSchedule{
			Type:                   deploymentfreezes.RecurringScheduleType(state.RecurringSchedule.Type.ValueString()),
			Unit:                   int(state.RecurringSchedule.Unit.ValueInt64()),
			UserUtcOffsetInMinutes: int(utcOffsetInMinutes.ValueInt64()),
			EndType:                deploymentfreezes.RecurringScheduleEndType(state.RecurringSchedule.EndType.ValueString()),
			EndAfterOccurrences:    util.GetOptionalIntValue(state.RecurringSchedule.EndAfterOccurrences),
			MonthlyScheduleType:    util.GetOptionalString(state.RecurringSchedule.MonthlyScheduleType),
			DateOfMonth:            util.GetOptionalString(state.RecurringSchedule.DateOfMonth),
			DayNumberOfMonth:       util.GetOptionalString(state.RecurringSchedule.DayNumberOfMonth),
			DaysOfWeek:             daysOfWeek,
			DayOfWeek:              util.GetOptionalString(state.RecurringSchedule.DayOfWeek),
		}}
		if !state.RecurringSchedule.EndOnDate.IsNull() {
			date, diagsDate := state.RecurringSchedule.EndOnDate.ValueRFC3339Time()
			diags.Append(diagsDate...)
			if diags.HasError() {
				return nil, diags
			}
			freeze.RecurringSchedule.EndOnDate = &date
		}
	}

	freeze.ID = state.ID.ValueString()
	return freeze, nil
}

func mapFromProjectDeploymentFreezeToState(ctx context.Context, state *projectDeploymentFreezeModel, deploymentFreeze *deploymentFreezeDocument) diag.Diagnostics {
	state.ID = types.StringValue(deploymentFreeze.ID)
	state.OwnerID = types.StringValue(deploymentFreeze.OwnerId)
	state.Name = types.StringValue(deploymentFreeze.Name)

	if deploymentFreeze.Start == nil || deploymentFreeze.End == nil {
		return diag.Diagnostics{diag.NewErrorDiagnostic("unable to read project deployment freeze",
			fmt.Sprintf("Octopus answered deployment freeze '%s' without a start or an end.", deploymentFreeze.ID))}
	}

	if state.Start.IsNull() || state.End.IsNull() {
		offset, _ := deploymentFreeze.RecurringSchedule.offset()
		zone := time.FixedZone("", offset*60)
		state.Start = timetypes.NewRFC3339TimeValue(deploymentFreeze.Start.In(zone))
		state.End = timetypes.NewRFC3339TimeValue(deploymentFreeze.End.In(zone))
	}

	updatedStart, diags := util.CalculateStateTime(ctx, state.Start, *deploymentFreeze.Start)
	if diags.HasError() {
		return diags
	}
	state.Start = updatedStart

	updatedEnd, diags := util.CalculateStateTime(ctx, state.End, *deploymentFreeze.End)
	if diags.HasError() {
		return diags
	}
	state.End = updatedEnd

	if _, environments, found := projectFreezeScope(deploymentFreeze, state.OwnerID.ValueString()); found {
		state.EnvironmentIDs = util.FlattenStringList(environments)
	} else if state.EnvironmentIDs.IsNull() {
		state.EnvironmentIDs = types.ListValueMust(types.StringType, []attr.Value{})
	}

	if deploymentFreeze.RecurringSchedule != nil {
		var daysOfWeek types.List
		if len(deploymentFreeze.RecurringSchedule.DaysOfWeek) > 0 {
			elements := make([]attr.Value, len(deploymentFreeze.RecurringSchedule.DaysOfWeek))
			for i, day := range deploymentFreeze.RecurringSchedule.DaysOfWeek {
				elements[i] = types.StringValue(day)
			}
			var listDiags diag.Diagnostics
			daysOfWeek, listDiags = types.ListValue(types.StringType, elements)
			if listDiags.HasError() {
				diags.Append(listDiags...)
				return diags
			}
		} else {
			daysOfWeek = types.ListNull(types.StringType)
		}

		configuredOffset := types.Int64Null()
		configuredEndOnDate := timetypes.NewRFC3339Null()
		if state.RecurringSchedule != nil {
			configuredOffset = state.RecurringSchedule.UtcOffsetInMinutes
			configuredEndOnDate = state.RecurringSchedule.EndOnDate
		}
		if offset, known := deploymentFreeze.RecurringSchedule.offset(); known {
			configuredOffset = types.Int64Value(int64(offset))
		}
		utcOffsetInMinutes, offsetDiags := recurringScheduleOffset(state.Start, configuredOffset)
		diags.Append(offsetDiags...)
		if offsetDiags.HasError() {
			return diags
		}

		state.RecurringSchedule = &recurringScheduleModel{
			Type:                types.StringValue(string(deploymentFreeze.RecurringSchedule.Type)),
			Unit:                types.Int64Value(int64(deploymentFreeze.RecurringSchedule.Unit)),
			UtcOffsetInMinutes:  utcOffsetInMinutes,
			EndType:             types.StringValue(string(deploymentFreeze.RecurringSchedule.EndType)),
			DaysOfWeek:          daysOfWeek,
			MonthlyScheduleType: util.MapOptionalStringValue(deploymentFreeze.RecurringSchedule.MonthlyScheduleType),
		}
		if deploymentFreeze.RecurringSchedule.EndOnDate != nil {
			if !configuredEndOnDate.IsNull() && !configuredEndOnDate.IsUnknown() {
				updatedEndOnDate, endOnDateDiags := util.CalculateStateTime(ctx, configuredEndOnDate, *deploymentFreeze.RecurringSchedule.EndOnDate)
				diags.Append(endOnDateDiags...)
				if endOnDateDiags.HasError() {
					return diags
				}
				state.RecurringSchedule.EndOnDate = updatedEndOnDate
			} else {
				state.RecurringSchedule.EndOnDate = timetypes.NewRFC3339TimeValue(deploymentFreeze.RecurringSchedule.EndOnDate.In(time.FixedZone("", int(utcOffsetInMinutes.ValueInt64())*60)))
			}
		} else {
			state.RecurringSchedule.EndOnDate = timetypes.NewRFC3339Null()
		}
		state.RecurringSchedule.EndAfterOccurrences = util.MapOptionalIntValue(deploymentFreeze.RecurringSchedule.EndAfterOccurrences)
		state.RecurringSchedule.DateOfMonth = util.MapOptionalStringValue(deploymentFreeze.RecurringSchedule.DateOfMonth)
		state.RecurringSchedule.DayNumberOfMonth = util.MapOptionalStringValue(deploymentFreeze.RecurringSchedule.DayNumberOfMonth)
		state.RecurringSchedule.DayOfWeek = util.MapOptionalStringValue(deploymentFreeze.RecurringSchedule.DayOfWeek)
	} else {
		state.RecurringSchedule = nil
	}

	return nil
}
