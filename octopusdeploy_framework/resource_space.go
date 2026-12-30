package octopusdeploy_framework

import (
	"context"
	"fmt"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"regexp"
	"strings"
	"time"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/spaces"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal/errors"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

const spaceManagersTeamIDPrefix = "teams-spacemanagers-"

type spaceResource struct {
	*Config
}

var _ resource.Resource = &spaceResource{}
var _ resource.ResourceWithImportState = &spaceResource{}

func NewSpaceResource() resource.Resource {
	return &spaceResource{}
}

func (s *spaceResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schemas.SpaceSchema{}.GetResourceSchema()
}

func (s *spaceResource) Metadata(_ context.Context, _ resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = util.GetTypeName("space")
}

func (s *spaceResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	s.Config = ResourceConfiguration(req, resp)
}

func (s *spaceResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data schemas.SpaceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	util.Create(ctx, "space", data)

	newSpace := spaces.NewSpace(data.Name.ValueString())
	newSpace.Slug = data.Slug.ValueString()
	newSpace.Description = data.Description.ValueString()
	newSpace.IsDefault = data.IsDefault.ValueBool()
	newSpace.TaskQueueStopped = data.IsTaskQueueStopped.ValueBool()

	convertedTeams, diags := util.SetToStringArray(ctx, data.SpaceManagersTeams)
	if diags.HasError() {
		resp.Diagnostics.Append(diags...)
		return
	}
	newSpace.SpaceManagersTeams = convertedTeams

	convertedTeamMembers, diags := util.SetToStringArray(ctx, data.SpaceManagersTeamMembers)
	if diags.HasError() {
		resp.Diagnostics.Append(diags...)
		return
	}
	newSpace.SpaceManagersTeamMembers = convertedTeamMembers

	// Octopus refuses a space with no managers at all; fail before the API
	// call rather than letting apply surface a 400.
	if len(convertedTeams) == 0 && len(convertedTeamMembers) == 0 {
		resp.Diagnostics.AddError("space requires at least one manager", "Set at least one of space_managers_teams or space_managers_team_members; Octopus refuses to create a space with no managers.")
		return
	}
	if err := validateSpaceManagerIDs(convertedTeams, "teams"); err != nil {
		resp.Diagnostics.AddError("invalid space manager team", err.Error())
		return
	}
	if err := validateSpaceManagerIDs(convertedTeamMembers, "users"); err != nil {
		resp.Diagnostics.AddError("invalid space manager member", err.Error())
		return
	}

	tflog.Debug(ctx, fmt.Sprintf("creating space %#v", newSpace))

	createdSpace, err := s.Client.Spaces.Add(newSpace)
	if err != nil {
		resp.Diagnostics.AddError("unable to create new space", err.Error())
		return
	}

	tflog.Debug(ctx, fmt.Sprintf("resulting space %#v", createdSpace))
	recordCreatedEntity(ctx, resp, createdSpace.ID, "")

	// the result of a space add operation seems to not return the correct values for teams, but the get does
	createdSpace, err = spaces.GetByID(s.Client, createdSpace.ID)
	if err != nil {
		resp.Diagnostics.AddError("unable to read created space", err.Error())
		return
	}

	if data.IsTaskQueueStopped.ValueBool() == true {
		// a space can't have a stopped task queue via the create, need to do a subsequent update
		createdSpace.TaskQueueStopped = true
		_, err = spaces.Update(s.Client, createdSpace)
		if err != nil {
			resp.Diagnostics.AddError("Error updating space task queue", err.Error())
			return
		}
		createdSpace, err = spaces.GetByID(s.Client, createdSpace.ID)
		if err != nil {
			resp.Diagnostics.AddError("unable to read created space", err.Error())
			return
		}
		tflog.Debug(ctx, fmt.Sprintf("resulting space after setting task queue stopped %#v", createdSpace))
	}

	data.ID = types.StringValue(createdSpace.ID)
	data.Description = types.StringValue(createdSpace.Description)
	data.Slug = types.StringValue(createdSpace.Slug)
	data.IsTaskQueueStopped = types.BoolValue(createdSpace.TaskQueueStopped)
	data.IsDefault = types.BoolValue(createdSpace.IsDefault)

	data.SpaceManagersTeamMembers, diags = types.SetValueFrom(ctx, types.StringType, createdSpace.SpaceManagersTeamMembers)
	if diags.HasError() {
		resp.Diagnostics.Append(diags...)
		return
	}

	effectiveTeams := s.getEffectiveTeams(ctx, createdSpace)
	data.SpaceManagersTeams = types.SetValueMust(types.StringType, effectiveTeams)

	tflog.Debug(ctx, fmt.Sprintf("state space %#v", data))
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
	util.Created(ctx, "space")
}

func (s *spaceResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data schemas.SpaceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Info(ctx, fmt.Sprintf("reading space (%s)", data.ID))

	spaceResult, err := spaces.GetByID(s.Client, data.ID.ValueString())

	if err != nil {
		if err := errors.ProcessApiErrorV2(ctx, resp, data, err, "space"); err != nil {
			resp.Diagnostics.AddError("unable to query spaces", err.Error())
		}
		return
	}

	data.Name = types.StringValue(spaceResult.Name)
	data.Description = types.StringValue(spaceResult.Description)
	data.Slug = types.StringValue(spaceResult.Slug)
	data.IsTaskQueueStopped = types.BoolValue(spaceResult.TaskQueueStopped)
	data.IsDefault = types.BoolValue(spaceResult.IsDefault)
	data.SpaceManagersTeamMembers, _ = types.SetValueFrom(ctx, types.StringType, spaceResult.SpaceManagersTeamMembers)

	effectiveTeams := s.getEffectiveTeams(ctx, spaceResult)
	data.SpaceManagersTeams = types.SetValueMust(types.StringType, effectiveTeams)

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
	tflog.Info(ctx, fmt.Sprintf("space read (%s)", data.ID))
}

func (s *spaceResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	// read plan and state
	var plan, state schemas.SpaceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// get existing resource from api
	spaceResult, err := spaces.GetByID(s.Client, state.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("unable to query spaces", err.Error())
		return
	}

	// update the api resource
	spaceResult.Name = plan.Name.ValueString()
	spaceResult.Slug = plan.Slug.ValueString()
	spaceResult.Description = plan.Description.ValueString()
	spaceResult.IsDefault = plan.IsDefault.ValueBool()
	spaceResult.TaskQueueStopped = plan.IsTaskQueueStopped.ValueBool()

	convertedTeams, diags := util.SetToStringArray(ctx, plan.SpaceManagersTeams)
	if diags.HasError() {
		resp.Diagnostics.Append(diags...)
		return
	}
	spaceResult.SpaceManagersTeams = addSpaceManagers(spaceResult.ID, convertedTeams)

	convertedTeamMembers, diags := util.SetToStringArray(ctx, plan.SpaceManagersTeamMembers)
	if diags.HasError() {
		resp.Diagnostics.Append(diags...)
		return
	}
	spaceResult.SpaceManagersTeamMembers = convertedTeamMembers

	if err := validateSpaceManagerIDs(convertedTeams, "teams"); err != nil {
		resp.Diagnostics.AddError("invalid space manager team", err.Error())
		return
	}
	if err := validateSpaceManagerIDs(convertedTeamMembers, "users"); err != nil {
		resp.Diagnostics.AddError("invalid space manager member", err.Error())
		return
	}

	// push to api
	tflog.Debug(ctx, fmt.Sprintf("update: spaceResult before update: %#v", spaceResult))
	_, err = spaces.Update(s.Client, spaceResult)
	if err != nil {
		resp.Diagnostics.AddError("unable to update space", err.Error())
		return
	}

	// refresh from the api
	updatedSpace, err := spaces.GetByID(s.Client, state.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("unable to read updated space", err.Error())
		return
	}
	tflog.Debug(ctx, fmt.Sprintf("Update: updatedSpace: %+v", updatedSpace))

	// update the plan for the managers teams
	plan.ID = types.StringValue(spaceResult.ID)
	plan.Name = types.StringValue(spaceResult.Name)
	plan.Description = types.StringValue(spaceResult.Description)
	plan.Slug = types.StringValue(spaceResult.Slug)
	plan.IsTaskQueueStopped = types.BoolValue(spaceResult.TaskQueueStopped)
	plan.IsDefault = types.BoolValue(spaceResult.IsDefault)
	plan.SpaceManagersTeamMembers, _ = types.SetValueFrom(ctx, types.StringType, spaceResult.SpaceManagersTeamMembers)

	effectiveTeams := s.getEffectiveTeams(ctx, updatedSpace)
	plan.SpaceManagersTeams = types.SetValueMust(types.StringType, effectiveTeams)

	// save plan to state
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (s *spaceResource) getEffectiveTeams(ctx context.Context, updatedSpace *spaces.Space) []attr.Value {
	effectiveTeamMembers := make([]attr.Value, 0)
	for _, t := range removeSpaceManagers(ctx, updatedSpace.SpaceManagersTeams) {
		effectiveTeamMembers = append(effectiveTeamMembers, types.StringValue(t))
	}
	return effectiveTeamMembers
}

func (s *spaceResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data schemas.SpaceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Info(ctx, fmt.Sprintf("deleting space (%s)", data.ID.ValueString()))

	space, err := spaces.GetByID(s.Client, data.ID.ValueString())
	if errors.IsNotFound(err) {
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("unable to read space", err.Error())
		return
	}

	space.TaskQueueStopped = true

	_, err = spaces.Update(s.Client, space)
	if err != nil {
		resp.Diagnostics.AddError("unable to stop task queue", err.Error())
		return
	}

	deleteSpace := func() error { return s.Client.Spaces.DeleteByID(data.ID.ValueString()) }
	if err := deleteSpaceWhenTasksFinish(ctx, deleteSpace, spaceRunningTasksTimeout, spaceRunningTasksPollInterval); err != nil {
		resp.Diagnostics.AddError("unable to delete space", err.Error())
		return
	}

	tflog.Info(ctx, "space deleted ")
}

// spaceRunningTasksMessage is how Octopus refuses to delete a space while one
// of its tasks is executing or cancelling.
const spaceRunningTasksMessage = "Cannot delete a space which contains running tasks"

var (
	spaceRunningTasksTimeout      = 5 * time.Minute
	spaceRunningTasksPollInterval = 5 * time.Second
)

// deleteSpaceWhenTasksFinish deletes a space, waiting for tasks that are
// already running in it. Stopping the task queue keeps new tasks from
// starting, but one that was executing carries on, and Octopus refuses the
// delete until it finishes. A new space is open to every per-space scheduled
// job (retention, built-in repository index sync, health checks), so one of
// them can be running whenever Terraform destroys a space. The tasks are left
// to finish rather than cancelled: the provider did not queue them.
func deleteSpaceWhenTasksFinish(ctx context.Context, deleteSpace func() error, timeout time.Duration, interval time.Duration) error {
	deadline := time.Now().Add(timeout)
	for {
		err := deleteSpace()
		if err == nil || !strings.Contains(err.Error(), spaceRunningTasksMessage) {
			return err
		}
		if !time.Now().Add(interval).Before(deadline) {
			return fmt.Errorf("%w (still running after waiting %s; cancel the space's running tasks and destroy again)", err, timeout)
		}
		tflog.Info(ctx, fmt.Sprintf("space has running tasks, retrying the delete in %s", interval))
		select {
		case <-ctx.Done():
			return err
		case <-time.After(interval):
		}
	}
}

func (s *spaceResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

// spaceManagerIDPattern covers team/user IDs Octopus accepts as space
// managers: Teams-N / Users-N, plus the built-ins teams-managers and
// teams-spacemanagers-Spaces-N. Empty or malformed entries otherwise reach
// Octopus as a 400/404 (or a 500 for empty strings).
var spaceManagerIDPattern = regexp.MustCompile(`^(?i)(teams|users)-[a-z0-9]+(?:-[a-z0-9]+)*$`)

func validateSpaceManagerIDs(ids []string, kind string) error {
	for _, id := range ids {
		if !spaceManagerIDPattern.MatchString(id) {
			return fmt.Errorf("%s manager ID %q is not a valid %s ID (expected e.g. Teams-1, Users-1, or teams-managers)", kind, id, kind)
		}
	}
	return nil
}

func removeSpaceManagers(ctx context.Context, teamIDs []string) []string {
	if len(teamIDs) == 0 {
		return teamIDs
	}
	var newSlice []string

	for _, v := range teamIDs {
		if !strings.Contains(v, spaceManagersTeamIDPrefix) {
			newSlice = append(newSlice, v)
		}
	}
	return newSlice
}

func addSpaceManagers(spaceID string, teamIDs []string) []string {
	var newSlice []string
	if util.GetStringOrEmpty(spaceID) != "" {
		newSlice = append(newSlice, spaceManagersTeamIDPrefix+spaceID)
	}
	newSlice = append(newSlice, teamIDs...)
	return newSlice
}
