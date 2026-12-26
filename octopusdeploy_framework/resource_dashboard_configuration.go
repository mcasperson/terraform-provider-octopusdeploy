package octopusdeploy_framework

import (
	"context"
	"fmt"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/newclient"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal/errors"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type dashboardConfigurationResource struct {
	*Config
}

var (
	_ resource.ResourceWithImportState = &dashboardConfigurationResource{}
	_ resource.ResourceWithModifyPlan  = &dashboardConfigurationResource{}
)

func NewDashboardConfigurationResource() resource.Resource {
	return &dashboardConfigurationResource{}
}

func (r *dashboardConfigurationResource) Metadata(_ context.Context, _ resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = util.GetTypeName(schemas.DashboardConfigurationResourceName)
}

func (r *dashboardConfigurationResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schemas.DashboardConfigurationSchema{}.GetResourceSchema()
}

func (r *dashboardConfigurationResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.Config = ResourceConfiguration(req, resp)
}

func (r *dashboardConfigurationResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	util.Create(ctx, schemas.DashboardConfigurationResourceDescription)

	var plan schemas.DashboardConfigurationResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := r.write(ctx, &plan); err != nil {
		resp.Diagnostics.AddError("unable to create dashboard configuration", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *dashboardConfigurationResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state schemas.DashboardConfigurationResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	imported := state.HideInactiveProjects.IsNull()
	configuration, err := getDashboardConfiguration(r.Client, resolveDashboardConfigurationSpaceID(r.Client, state.SpaceID))
	if isUnreadableDashboardConfiguration(err) && !imported {
		nothing := types.ListNull(types.StringType)
		state.IncludedEnvironmentTags, state.IncludedProjectTags, state.IncludedTenantTags = nothing, nothing, nothing
		resp.Diagnostics.AddWarning("Octopus cannot read the dashboard configuration",
			"It holds a free text tag with a | in it, which Octopus stores but cannot read. The dashboard stays broken until the next apply writes the filters again.")
		resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
		return
	}
	if err != nil {
		if err := errors.ProcessApiErrorV2(ctx, resp, state, err, schemas.DashboardConfigurationResourceDescription); err != nil {
			resp.Diagnostics.AddError("unable to load dashboard configuration", err.Error())
		}
		return
	}

	hidden := dashboardConfigurationHiddenTags(&state, configuration)
	if imported {
		state.SpaceID = types.StringValue(configuration.SpaceID)
		hidden = nil
	}
	flattenDashboardConfiguration(configuration, &state)
	for _, tags := range hidden {
		*tags = types.ListNull(types.StringType)
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// Update writes the whole configuration, because Octopus clears every filter that a write leaves out.
func (r *dashboardConfigurationResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	util.Update(ctx, schemas.DashboardConfigurationResourceDescription)

	var plan schemas.DashboardConfigurationResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := r.write(ctx, &plan); err != nil {
		resp.Diagnostics.AddError("unable to update dashboard configuration", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

// Delete clears the filters. Octopus cannot delete the configuration, and filters by projects and tags that the same
// destroy deletes would leave the dashboard empty.
func (r *dashboardConfigurationResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	util.Delete(ctx, schemas.DashboardConfigurationResourceDescription)

	var state schemas.DashboardConfigurationResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := r.clear(ctx, state.SpaceID.ValueString()); err != nil && !errors.IsNotFound(err) {
		resp.Diagnostics.AddError("unable to clear dashboard configuration", err.Error())
	}
}

// dashboardConfiguration is the DashboardConfigurationResource the dashboard
// configuration endpoints read and write. Octopus answers it whether or not the
// space has a stored configuration, reporting the defaults it applies to a space
// that has none.
type dashboardConfiguration struct {
	ID                      string   `json:"Id"`
	SpaceID                 string   `json:"SpaceId"`
	HideInactiveProjects    bool     `json:"HideInactiveProjects"`
	IncludedEnvironmentIDs  []string `json:"IncludedEnvironmentIds"`
	IncludedEnvironmentTags []string `json:"IncludedEnvironmentTags"`
	IncludedProjectGroupIDs []string `json:"IncludedProjectGroupIds"`
	IncludedProjectIDs      []string `json:"IncludedProjectIds"`
	IncludedProjectTags     []string `json:"IncludedProjectTags"`
	IncludedTenantIDs       []string `json:"IncludedTenantIds"`
	IncludedTenantTags      []string `json:"IncludedTenantTags"`
	ProjectLimit            *int64   `json:"ProjectLimit"`
}

// dashboardConfigurationRequest is the ModifyDashboardConfigurationCommand the
// modify endpoint writes. The space comes from the URL, so it is not sent here,
// and every filter is: Octopus replaces the whole configuration, and treats a
// filter it is not given as one to clear - except the flag for inactive projects,
// which it leaves alone when no value for it is given, which is why the schema
// always supplies one.
type dashboardConfigurationRequest struct {
	HideInactiveProjects    bool     `json:"HideInactiveProjects"`
	IncludedEnvironmentIDs  []string `json:"IncludedEnvironmentIds"`
	IncludedEnvironmentTags []string `json:"IncludedEnvironmentTags"`
	IncludedProjectGroupIDs []string `json:"IncludedProjectGroupIds"`
	IncludedProjectIDs      []string `json:"IncludedProjectIds"`
	IncludedProjectTags     []string `json:"IncludedProjectTags"`
	IncludedTenantIDs       []string `json:"IncludedTenantIds"`
	IncludedTenantTags      []string `json:"IncludedTenantTags"`
	ProjectLimit            *int64   `json:"ProjectLimit"`
}

// resolveDashboardConfigurationSpaceID falls back to the space the provider
// client is bound to, which Octopus resolves to the default space when the
// provider has no space configured.
func resolveDashboardConfigurationSpaceID(client newclient.Client, spaceID types.String) string {
	if !spaceID.IsNull() && !spaceID.IsUnknown() && spaceID.ValueString() != "" {
		return spaceID.ValueString()
	}

	return client.GetSpaceID()
}

func dashboardConfigurationPath(spaceID string) string {
	return fmt.Sprintf("/api/%s/dashboardconfiguration", spaceID)
}

// getDashboardConfiguration reads the configuration of a space, which Octopus
// answers for a space that has no stored configuration as well as for one that
// has.
func getDashboardConfiguration(client newclient.Client, spaceID string) (*dashboardConfiguration, error) {
	return newclient.Get[dashboardConfiguration](client.HttpSession(), dashboardConfigurationPath(spaceID))
}

// modifyDashboardConfiguration writes a whole configuration, which is the only
// change Octopus offers for this document: it creates the configuration of a
// space that has none and replaces the filters of one that has.
func modifyDashboardConfiguration(client newclient.Client, spaceID string, request *dashboardConfigurationRequest) (*dashboardConfiguration, error) {
	return newclient.Put[dashboardConfiguration](client.HttpSession(), dashboardConfigurationPath(spaceID), request)
}

// expandDashboardConfiguration composes the whole configuration a resource asks
// for. An attribute that names no filter is sent as an empty one, which is how
// Octopus is told to clear it.
func expandDashboardConfiguration(model *schemas.DashboardConfigurationResourceModel) *dashboardConfigurationRequest {
	return &dashboardConfigurationRequest{
		HideInactiveProjects:    model.HideInactiveProjects.ValueBool(),
		IncludedEnvironmentIDs:  dashboardConfigurationFilter(model.IncludedEnvironmentIDs),
		IncludedEnvironmentTags: dashboardConfigurationFilter(model.IncludedEnvironmentTags),
		IncludedProjectGroupIDs: dashboardConfigurationFilter(model.IncludedProjectGroupIDs),
		IncludedProjectIDs:      dashboardConfigurationFilter(model.IncludedProjectIDs),
		IncludedProjectTags:     dashboardConfigurationFilter(model.IncludedProjectTags),
		IncludedTenantIDs:       dashboardConfigurationFilter(model.IncludedTenantIDs),
		IncludedTenantTags:      dashboardConfigurationFilter(model.IncludedTenantTags),
		ProjectLimit:            dashboardConfigurationProjectLimit(model.ProjectLimit),
	}
}

// dashboardConfigurationFilter reads a configured filter as the list Octopus
// expects. A null or unknown list is sent as an empty one rather than as
// nothing at all, because Octopus reads nothing as a filter to leave alone and
// an empty list as a filter to clear.
func dashboardConfigurationFilter(value types.List) []string {
	filter := util.ExpandStringList(value)
	if filter == nil {
		return []string{}
	}

	return filter
}

// dashboardConfigurationProjectLimit reads the configured limit as the pointer
// Octopus reads an absent limit from.
func dashboardConfigurationProjectLimit(value types.Int64) *int64 {
	if value.IsNull() || value.IsUnknown() {
		return nil
	}

	limit := value.ValueInt64()
	return &limit
}

// flattenDashboardConfiguration copies what Octopus reports into a resource model. It keeps the spelling and the order
// of the values the model already has.
func flattenDashboardConfiguration(configuration *dashboardConfiguration, model *schemas.DashboardConfigurationResourceModel) {
	model.ID = types.StringValue(configuration.SpaceID)
	model.SpaceID = keepIDCase(model.SpaceID, configuration.SpaceID)
	model.HideInactiveProjects = types.BoolValue(configuration.HideInactiveProjects)
	model.IncludedEnvironmentIDs = flattenDashboardFilter(model.IncludedEnvironmentIDs, configuration.IncludedEnvironmentIDs)
	model.IncludedEnvironmentTags = flattenDashboardFilter(model.IncludedEnvironmentTags, configuration.IncludedEnvironmentTags)
	model.IncludedProjectGroupIDs = flattenDashboardFilter(model.IncludedProjectGroupIDs, configuration.IncludedProjectGroupIDs)
	model.IncludedProjectIDs = flattenDashboardFilter(model.IncludedProjectIDs, configuration.IncludedProjectIDs)
	model.IncludedProjectTags = flattenDashboardFilter(model.IncludedProjectTags, configuration.IncludedProjectTags)
	model.IncludedTenantIDs = flattenDashboardFilter(model.IncludedTenantIDs, configuration.IncludedTenantIDs)
	model.IncludedTenantTags = flattenDashboardFilter(model.IncludedTenantTags, configuration.IncludedTenantTags)
	model.ProjectLimit = types.Int64PointerValue(configuration.ProjectLimit)
}

// flattenDashboardFilter never answers null, which stands for a list that has to be written again.
func flattenDashboardFilter(current types.List, answered []string) types.List {
	if len(answered) == 0 {
		return types.ListValueMust(types.StringType, []attr.Value{})
	}
	return keepEqualIDSet(current, answered)
}
