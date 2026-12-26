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
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const deploymentFreezeResourceName = "deployment_freeze"

type recurringScheduleModel struct {
	Type                types.String      `tfsdk:"type"`
	Unit                types.Int64       `tfsdk:"unit"`
	UtcOffsetInMinutes  types.Int64       `tfsdk:"utc_offset_in_minutes"`
	EndType             types.String      `tfsdk:"end_type"`
	EndOnDate           timetypes.RFC3339 `tfsdk:"end_on_date"`
	EndAfterOccurrences types.Int64       `tfsdk:"end_after_occurrences"`
	MonthlyScheduleType types.String      `tfsdk:"monthly_schedule_type"`
	DateOfMonth         types.String      `tfsdk:"date_of_month"`
	DayNumberOfMonth    types.String      `tfsdk:"day_number_of_month"`
	DaysOfWeek          types.List        `tfsdk:"days_of_week"`
	DayOfWeek           types.String      `tfsdk:"day_of_week"`
}

type deploymentFreezeModel struct {
	Name              types.String            `tfsdk:"name"`
	Start             timetypes.RFC3339       `tfsdk:"start"`
	End               timetypes.RFC3339       `tfsdk:"end"`
	RecurringSchedule *recurringScheduleModel `tfsdk:"recurring_schedule"`
	schemas.ResourceModel
}

type deploymentFreezeResource struct {
	*Config
}

var _ resource.Resource = &deploymentFreezeResource{}
var _ resource.ResourceWithModifyPlan = &deploymentFreezeResource{}
var _ resource.ResourceWithImportState = &deploymentFreezeResource{}

func NewDeploymentFreezeResource() resource.Resource {
	return &deploymentFreezeResource{}
}

func (f *deploymentFreezeResource) Metadata(_ context.Context, _ resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = util.GetTypeName(deploymentFreezeResourceName)
}

func (f *deploymentFreezeResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schemas.DeploymentFreezeSchema{}.GetResourceSchema()
}

func (f *deploymentFreezeResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	f.Config = ResourceConfiguration(req, resp)

	if f.Config != nil {
		diags := f.Config.EnsureResourceCompatibilityByVersion(deploymentFreezeResourceName, "2025.1")
		resp.Diagnostics.Append(diags...)
	}
}

func (f *deploymentFreezeResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	internal.Mutex.Lock()
	defer internal.Mutex.Unlock()

	var state *deploymentFreezeModel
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
		if err := errors.ProcessApiErrorV2(ctx, resp, state, err, "deployment freeze"); err != nil {
			resp.Diagnostics.AddError("unable to load deployment freeze", err.Error())
		}
		return
	}

	resp.Diagnostics.Append(mapToState(ctx, state, deploymentFreeze)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if len(deploymentFreeze.ProjectEnvironmentScope) == 0 && len(deploymentFreeze.TenantProjectEnvironmentScope) == 0 {
		resp.Diagnostics.AddWarning("The deployment freeze blocks nothing", fmt.Sprintf("Octopus reports no scope for the freeze %q (%s), so it stops no deployment. "+
			"Add an octopusdeploy_deployment_freeze_project or octopusdeploy_deployment_freeze_tenant.", deploymentFreeze.Name, deploymentFreeze.ID))
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (f *deploymentFreezeResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	internal.Mutex.Lock()
	defer internal.Mutex.Unlock()

	var plan *deploymentFreezeModel
	diags := req.Plan.Get(ctx, &plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	deploymentFreeze, diags := mapFromState(plan)
	if diags.HasError() {
		resp.Diagnostics.Append(diags...)
		return
	}

	createdFreeze, err := addDeploymentFreeze(f.Config.Client, deploymentFreeze)
	if err != nil {
		resp.Diagnostics.AddError("error while creating deployment freeze", err.Error())
		return
	}

	resp.Diagnostics.Append(mapToState(ctx, plan, createdFreeze)...)
	resp.Diagnostics.Append(warnAboutFinishedSchedule(createdFreeze)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)
}

func (f *deploymentFreezeResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	internal.Mutex.Lock()
	defer internal.Mutex.Unlock()

	var plan *deploymentFreezeModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	existingFreeze, err := getDeploymentFreeze(f.Config.Client, plan.ID.ValueString())
	if isUnusableDeploymentFreeze(err) {
		resp.Diagnostics.AddError("Octopus can no longer evaluate the deployment freeze", fmt.Sprintf("It cannot be updated, because Octopus does not answer its scopes. "+
			"Replace it with terraform apply -replace.\n\n%s", err))
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("unable to load deployment freeze", err.Error())
		return
	}

	updatedFreeze, diags := mapFromState(plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	// The scopes and the owner are managed elsewhere, and a write that leaves them out would remove them.
	updatedFreeze.ID = existingFreeze.ID
	updatedFreeze.OwnerId = existingFreeze.OwnerId
	updatedFreeze.ProjectEnvironmentScope = existingFreeze.ProjectEnvironmentScope
	updatedFreeze.TenantProjectEnvironmentScope = existingFreeze.TenantProjectEnvironmentScope

	updatedFreeze, err = updateDeploymentFreeze(f.Config.Client, existingFreeze, updatedFreeze)
	if err != nil {
		resp.Diagnostics.AddError("error while updating deployment freeze", err.Error())
		return
	}

	resp.Diagnostics.Append(mapToState(ctx, plan, updatedFreeze)...)
	resp.Diagnostics.Append(warnAboutFinishedSchedule(updatedFreeze)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)
}

func (f *deploymentFreezeResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	internal.Mutex.Lock()
	defer internal.Mutex.Unlock()

	var state *deploymentFreezeModel
	diags := req.State.Get(ctx, &state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	// The freeze is not read first, because that fails for one that Octopus can no longer evaluate.
	freeze := &deploymentfreezes.DeploymentFreeze{}
	freeze.ID = state.GetID()
	if err := deploymentfreezes.Delete(f.Config.Client, freeze); err != nil && !errors.IsNotFound(err) {
		resp.Diagnostics.AddError("unable to delete deployment freeze", err.Error())
	}
}

func mapFromState(state *deploymentFreezeModel) (*deploymentFreezeDocument, diag.Diagnostics) {
	var diags diag.Diagnostics

	start, startDiags := state.Start.ValueRFC3339Time()
	diags.Append(startDiags...)
	if diags.HasError() {
		return nil, diags
	}

	end, endDiags := state.End.ValueRFC3339Time()
	diags.Append(endDiags...)
	if diags.HasError() {
		return nil, diags
	}

	freeze := &deploymentFreezeDocument{}
	freeze.Name = state.Name.ValueString()
	freeze.Start = utcTime(start)
	freeze.End = utcTime(end)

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
			if diagsDate.HasError() {
				diags.Append(diagsDate...)
				return nil, diags
			}
			freeze.RecurringSchedule.EndOnDate = &date
		}
	}

	freeze.ID = state.ID.ValueString()
	return freeze, nil
}

func utcTime(value time.Time) *time.Time {
	utc := value.UTC()
	return &utc
}

// recurringScheduleOffset is the UTC offset in which a recurring schedule repeats: the configured one, or else the one
// written into start.
func recurringScheduleOffset(start timetypes.RFC3339, configured types.Int64) (types.Int64, diag.Diagnostics) {
	if !configured.IsNull() && !configured.IsUnknown() {
		return configured, nil
	}

	startTime, diags := start.ValueRFC3339Time()
	if diags.HasError() {
		return types.Int64Null(), diags
	}

	_, offsetInSeconds := startTime.Zone()
	return types.Int64Value(int64(offsetInSeconds / 60)), nil
}

func mapToState(ctx context.Context, state *deploymentFreezeModel, deploymentFreeze *deploymentFreezeDocument) diag.Diagnostics {
	state.ID = types.StringValue(deploymentFreeze.ID)
	state.Name = types.StringValue(deploymentFreeze.Name)

	if deploymentFreeze.Start == nil || deploymentFreeze.End == nil {
		return diag.Diagnostics{diag.NewErrorDiagnostic("unable to read deployment freeze",
			fmt.Sprintf("Octopus answered deployment freeze '%s' without a start or an end.", deploymentFreeze.ID))}
	}

	// An import has no times yet. They are then written in the offset of the schedule.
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

		// Octopus answers end_on_date in UTC, and the offset only as part of the next occurrence.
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
