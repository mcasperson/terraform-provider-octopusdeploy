package octopusdeploy_framework

import (
	"context"
	"fmt"
	"math"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/newclient"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/resources"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal/errors"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type insightsReportResource struct {
	*Config
}

var _ resource.Resource = &insightsReportResource{}
var _ resource.ResourceWithImportState = &insightsReportResource{}
var _ resource.ResourceWithModifyPlan = &insightsReportResource{}

func NewInsightsReportResource() resource.Resource {
	return &insightsReportResource{}
}

func (r *insightsReportResource) Metadata(_ context.Context, _ resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = util.GetTypeName(schemas.InsightsReportResourceName)
}

func (r *insightsReportResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schemas.InsightsReportSchema{}.GetResourceSchema()
}

func (r *insightsReportResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.Config = ResourceConfiguration(req, resp)
}

func (r *insightsReportResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

// ModifyPlan plans the lists that the configuration leaves out. Terraform takes left-out environment groups for removed
// ones, because their attributes are required, and would plan an update every time.
func (r *insightsReportResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.State.Raw.IsNull() || req.Plan.Raw.IsNull() {
		return
	}

	var plan, prior schemas.InsightsReportResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &prior)...)
	if resp.Diagnostics.HasError() || plan.TenantMode.IsUnknown() {
		return
	}

	var config schemas.InsightsReportResourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	for _, list := range []struct{ planned, configured *types.List }{
		{&plan.ProjectGroupIDs, &config.ProjectGroupIDs},
		{&plan.ProjectIDs, &config.ProjectIDs},
		{&plan.ChannelIDs, &config.ChannelIDs},
		{&plan.TenantIDs, &config.TenantIDs},
		{&plan.TenantTags, &config.TenantTags},
		{&plan.EnvironmentGroups, &config.EnvironmentGroups},
	} {
		if list.configured.IsNull() {
			*list.planned = types.ListUnknown(list.planned.ElementType(ctx))
		}
	}

	keepUnmanagedInsightsReportLists(&plan, prior)
	resp.Diagnostics.Append(resp.Plan.Set(ctx, &plan)...)
}

// keepUnmanagedInsightsReportLists fills in the lists that the configuration does not name, because an update replaces the
// whole report. An untenanted report cannot name tenants, so changing the mode removes the ones it had.
func keepUnmanagedInsightsReportLists(plan *schemas.InsightsReportResourceModel, prior schemas.InsightsReportResourceModel) {
	if plan.TenantMode.ValueString() == "Untenanted" {
		none := types.ListValueMust(types.StringType, []attr.Value{})
		prior.TenantIDs, prior.TenantTags = none, none
	}

	keepUnmanagedList(&plan.ProjectGroupIDs, prior.ProjectGroupIDs)
	keepUnmanagedList(&plan.ProjectIDs, prior.ProjectIDs)
	keepUnmanagedList(&plan.ChannelIDs, prior.ChannelIDs)
	keepUnmanagedList(&plan.TenantIDs, prior.TenantIDs)
	keepUnmanagedList(&plan.TenantTags, prior.TenantTags)
	keepUnmanagedList(&plan.EnvironmentGroups, prior.EnvironmentGroups)
}

func (r *insightsReportResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	util.Create(ctx, schemas.InsightsReportResourceDescription)

	var plan schemas.InsightsReportResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	payload, diags := expandInsightsReport(ctx, &plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	report, err := createInsightsReport(r.Client, resolveInsightsReportSpaceID(r.Client, plan.SpaceID), payload)
	if err != nil {
		resp.Diagnostics.AddError("unable to create insights report", err.Error())
		return
	}

	var state schemas.InsightsReportResourceModel
	flattenInsightsReport(report, &state)

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *insightsReportResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state schemas.InsightsReportResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	report, err := getInsightsReport(r.Client, resolveInsightsReportSpaceID(r.Client, state.SpaceID), state.GetID())
	if err != nil {
		if err := errors.ProcessApiErrorV2(ctx, resp, state, err, schemas.InsightsReportResourceDescription); err != nil {
			resp.Diagnostics.AddError("unable to load insights report", err.Error())
		}
		return
	}

	var refreshed schemas.InsightsReportResourceModel
	flattenInsightsReport(report, &refreshed)

	resp.Diagnostics.Append(resp.State.Set(ctx, &refreshed)...)
}

func (r *insightsReportResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	util.Update(ctx, schemas.InsightsReportResourceDescription)

	var plan, prior schemas.InsightsReportResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &prior)...)
	if resp.Diagnostics.HasError() {
		return
	}

	keepUnmanagedInsightsReportLists(&plan, prior)

	payload, diags := expandInsightsReport(ctx, &plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	report, err := updateInsightsReport(r.Client, resolveInsightsReportSpaceID(r.Client, plan.SpaceID), plan.GetID(), payload)
	if err != nil {
		resp.Diagnostics.AddError("unable to update insights report", err.Error())
		return
	}

	var state schemas.InsightsReportResourceModel
	flattenInsightsReport(report, &state)

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *insightsReportResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	util.Delete(ctx, schemas.InsightsReportResourceDescription)

	var state schemas.InsightsReportResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := deleteInsightsReport(r.Client, resolveInsightsReportSpaceID(r.Client, state.SpaceID), state.GetID()); err != nil {
		resp.Diagnostics.AddError("unable to delete insights report", err.Error())
	}
}

// insightsReportEnvironmentGroup is one entry of the EnvironmentGroups property
// of an insights report. The API names the environment IDs 'Environments'.
type insightsReportEnvironmentGroup struct {
	Name         string   `json:"Name"`
	Environments []string `json:"Environments"`
}

// insightsReport is the InsightsReportResource returned by the insights report
// endpoints. The report logo is managed through separate endpoints, so the
// IconId and IconColor properties are not modelled here.
type insightsReport struct {
	ID                string                           `json:"Id"`
	SpaceID           string                           `json:"SpaceId"`
	Name              string                           `json:"Name"`
	Description       string                           `json:"Description"`
	ProjectGroupIDs   []string                         `json:"ProjectGroupIds"`
	ProjectIDs        []string                         `json:"ProjectIds"`
	ChannelIDs        []string                         `json:"ChannelIds"`
	TenantIDs         []string                         `json:"TenantIds"`
	TenantTags        []string                         `json:"TenantTags"`
	TenantMode        string                           `json:"TenantMode"`
	AllTenants        bool                             `json:"AllTenants"`
	EnvironmentGroups []insightsReportEnvironmentGroup `json:"EnvironmentGroups"`
	TimeZone          string                           `json:"TimeZone"`
}

// insightsReportRequest is the body accepted by the create and modify endpoints.
// The space and the report ID come from the URL, so neither is sent here.
type insightsReportRequest struct {
	Name              string                           `json:"Name"`
	Description       string                           `json:"Description"`
	ProjectGroupIDs   []string                         `json:"ProjectGroupIds"`
	ProjectIDs        []string                         `json:"ProjectIds"`
	ChannelIDs        []string                         `json:"ChannelIds"`
	TenantIDs         []string                         `json:"TenantIds"`
	TenantTags        []string                         `json:"TenantTags"`
	TenantMode        string                           `json:"TenantMode"`
	AllTenants        bool                             `json:"AllTenants"`
	EnvironmentGroups []insightsReportEnvironmentGroup `json:"EnvironmentGroups"`
	TimeZone          string                           `json:"TimeZone"`
}

// resolveInsightsReportSpaceID falls back to the space the provider client is
// bound to, which Octopus resolves to the default space when the provider has
// no space configured.
func resolveInsightsReportSpaceID(client newclient.Client, spaceID types.String) string {
	if !spaceID.IsNull() && !spaceID.IsUnknown() && spaceID.ValueString() != "" {
		return spaceID.ValueString()
	}

	return client.GetSpaceID()
}

func insightsReportsPath(spaceID string) string {
	return fmt.Sprintf("/api/%s/insights/reports", spaceID)
}

func insightsReportPath(spaceID string, id string) string {
	return fmt.Sprintf("%s/%s", insightsReportsPath(spaceID), id)
}

func createInsightsReport(client newclient.Client, spaceID string, request *insightsReportRequest) (*insightsReport, error) {
	return newclient.Post[insightsReport](client.HttpSession(), insightsReportsPath(spaceID), request)
}

func getInsightsReport(client newclient.Client, spaceID string, id string) (*insightsReport, error) {
	return newclient.Get[insightsReport](client.HttpSession(), insightsReportPath(spaceID, id))
}

func updateInsightsReport(client newclient.Client, spaceID string, id string, request *insightsReportRequest) (*insightsReport, error) {
	return newclient.Put[insightsReport](client.HttpSession(), insightsReportPath(spaceID, id), request)
}

func deleteInsightsReport(client newclient.Client, spaceID string, id string) error {
	return newclient.Delete(client.HttpSession(), insightsReportPath(spaceID, id))
}

// listInsightsReports reads the reports of a space. The collection endpoint only
// accepts skip and take - its link template is {?skip,take} - so callers
// requesting any other filter read every report and filter it locally.
func listInsightsReports(client newclient.Client, spaceID string) ([]*insightsReport, error) {
	path := fmt.Sprintf("%s?skip=0&take=%d", insightsReportsPath(spaceID), math.MaxInt32)

	response, err := newclient.Get[resources.Resources[*insightsReport]](client.HttpSession(), path)
	if err != nil {
		return nil, err
	}

	return response.Items, nil
}

func expandInsightsReport(ctx context.Context, model *schemas.InsightsReportResourceModel) (*insightsReportRequest, diag.Diagnostics) {
	request := &insightsReportRequest{
		Name:              model.Name.ValueString(),
		Description:       model.Description.ValueString(),
		ProjectGroupIDs:   util.ExpandStringList(model.ProjectGroupIDs),
		ProjectIDs:        util.ExpandStringList(model.ProjectIDs),
		ChannelIDs:        util.ExpandStringList(model.ChannelIDs),
		TenantIDs:         util.ExpandStringList(model.TenantIDs),
		TenantTags:        util.ExpandStringList(model.TenantTags),
		TenantMode:        model.TenantMode.ValueString(),
		AllTenants:        model.AllTenants.ValueBool(),
		TimeZone:          model.TimeZone.ValueString(),
		EnvironmentGroups: []insightsReportEnvironmentGroup{},
	}

	// Unknown when the configuration leaves the groups out
	if model.EnvironmentGroups.IsNull() || model.EnvironmentGroups.IsUnknown() {
		return request, nil
	}

	var groups []schemas.InsightsReportEnvironmentGroupModel
	diags := model.EnvironmentGroups.ElementsAs(ctx, &groups, false)
	for _, group := range groups {
		request.EnvironmentGroups = append(request.EnvironmentGroups, insightsReportEnvironmentGroup{
			Name:         group.Name.ValueString(),
			Environments: util.ExpandStringList(group.EnvironmentIDs),
		})
	}

	return request, diags
}

// flattenInsightsReport copies a report read from the API into a Terraform
// model. Optional attributes are always written back so that the values Octopus
// derives - the normalised time zone in particular - are the ones stored in
// state.
func flattenInsightsReport(report *insightsReport, model *schemas.InsightsReportResourceModel) {
	model.ID = types.StringValue(report.ID)
	model.SpaceID = types.StringValue(report.SpaceID)
	model.Name = types.StringValue(report.Name)
	model.Description = types.StringValue(report.Description)
	model.TenantMode = types.StringValue(report.TenantMode)
	model.AllTenants = types.BoolValue(report.AllTenants)
	model.TimeZone = types.StringValue(report.TimeZone)

	model.ProjectGroupIDs = util.FlattenStringList(report.ProjectGroupIDs)
	model.ProjectIDs = util.FlattenStringList(report.ProjectIDs)
	model.ChannelIDs = util.FlattenStringList(report.ChannelIDs)
	model.TenantIDs = util.FlattenStringList(report.TenantIDs)
	model.TenantTags = util.FlattenStringList(report.TenantTags)

	environmentGroups := make([]attr.Value, 0, len(report.EnvironmentGroups))
	for _, group := range report.EnvironmentGroups {
		environmentGroups = append(environmentGroups, util.ObjectValue(schemas.InsightsReportEnvironmentGroupObjectType(), map[string]attr.Value{
			"name":            types.StringValue(group.Name),
			"environment_ids": util.FlattenStringList(group.Environments),
		}))
	}
	model.EnvironmentGroups = types.ListValueMust(types.ObjectType{AttrTypes: schemas.InsightsReportEnvironmentGroupObjectType()}, environmentGroups)
}

func flattenInsightsReportForDataSource(ctx context.Context, report *insightsReport) (attr.Value, diag.Diagnostics) {
	var diags diag.Diagnostics

	environmentGroups := make([]attr.Value, 0, len(report.EnvironmentGroups))
	for _, group := range report.EnvironmentGroups {
		environmentGroup, groupDiags := types.ObjectValue(schemas.InsightsReportEnvironmentGroupObjectType(), map[string]attr.Value{
			"name":            types.StringValue(group.Name),
			"environment_ids": util.FlattenStringList(group.Environments),
		})
		diags.Append(groupDiags...)
		if groupDiags.HasError() {
			return nil, diags
		}

		environmentGroups = append(environmentGroups, environmentGroup)
	}

	environmentGroupsList, listDiags := types.ListValue(
		types.ObjectType{AttrTypes: schemas.InsightsReportEnvironmentGroupObjectType()},
		environmentGroups,
	)
	diags.Append(listDiags...)
	if listDiags.HasError() {
		return nil, diags
	}

	value, valueDiags := types.ObjectValue(schemas.InsightsReportObjectType(), map[string]attr.Value{
		"id":                 types.StringValue(report.ID),
		"all_tenants":        types.BoolValue(report.AllTenants),
		"channel_ids":        util.FlattenStringList(report.ChannelIDs),
		"description":        types.StringValue(report.Description),
		"environment_groups": environmentGroupsList,
		"name":               types.StringValue(report.Name),
		"project_group_ids":  util.FlattenStringList(report.ProjectGroupIDs),
		"project_ids":        util.FlattenStringList(report.ProjectIDs),
		"space_id":           types.StringValue(report.SpaceID),
		"tenant_ids":         util.FlattenStringList(report.TenantIDs),
		"tenant_mode":        types.StringValue(report.TenantMode),
		"tenant_tags":        util.FlattenStringList(report.TenantTags),
		"time_zone":          types.StringValue(report.TimeZone),
	})
	diags.Append(valueDiags...)

	return value, diags
}
