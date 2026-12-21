package octopusdeploy_framework

import (
	"context"
	"fmt"
	"net/http"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/newclient"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type dashboardConfigurationResource struct {
	*Config
}

var _ resource.Resource = &dashboardConfigurationResource{}
var _ resource.ResourceWithImportState = &dashboardConfigurationResource{}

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

// ImportState addresses the configuration by its space, which is how Octopus
// refers to it: the ID it allocates for the stored document is not one the API
// reports anywhere a user can read it from.
func (r *dashboardConfigurationResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), req.ID)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("space_id"), req.ID)...)
}

func (r *dashboardConfigurationResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	util.Create(ctx, schemas.DashboardConfigurationResourceDescription)

	var plan schemas.DashboardConfigurationResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	configuration, err := modifyDashboardConfiguration(r.Client, resolveDashboardConfigurationSpaceID(r.Client, plan.SpaceID), expandDashboardConfiguration(&plan))
	if err != nil {
		resp.Diagnostics.AddError("unable to create dashboard configuration", err.Error())
		return
	}

	var state schemas.DashboardConfigurationResourceModel
	flattenDashboardConfiguration(configuration, &state)

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *dashboardConfigurationResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state schemas.DashboardConfigurationResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	configuration, err := getDashboardConfiguration(r.Client, resolveDashboardConfigurationSpaceID(r.Client, state.SpaceID))
	if err != nil {
		if apiError, ok := err.(*core.APIError); ok && apiError.StatusCode == http.StatusNotFound {
			resp.State.RemoveResource(ctx)
			return
		}

		resp.Diagnostics.AddError("unable to load dashboard configuration", err.Error())
		return
	}

	flattenDashboardConfiguration(configuration, &state)

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// Update writes the whole configuration, because the modify endpoint replaces
// every filter of it rather than the ones the request happens to carry.
func (r *dashboardConfigurationResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	util.Update(ctx, schemas.DashboardConfigurationResourceDescription)

	var plan schemas.DashboardConfigurationResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	configuration, err := modifyDashboardConfiguration(r.Client, resolveDashboardConfigurationSpaceID(r.Client, plan.SpaceID), expandDashboardConfiguration(&plan))
	if err != nil {
		resp.Diagnostics.AddError("unable to update dashboard configuration", err.Error())
		return
	}

	var state schemas.DashboardConfigurationResourceModel
	flattenDashboardConfiguration(configuration, &state)

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// Delete leaves the configuration where it is. Octopus holds the document for
// the dashboard of the user it belongs to and offers nothing that removes it,
// so the only thing this resource can do is stop managing it.
func (r *dashboardConfigurationResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	util.Delete(ctx, schemas.DashboardConfigurationResourceDescription)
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

// flattenDashboardConfiguration copies what Octopus reports into a resource
// model. Every attribute is written back from the answer so that the values
// Octopus derives - the canonical casing of a tag, and a filter without
// duplicates - are the ones stored in the state.
func flattenDashboardConfiguration(configuration *dashboardConfiguration, model *schemas.DashboardConfigurationResourceModel) {
	model.ID = types.StringValue(configuration.SpaceID)
	model.SpaceID = types.StringValue(configuration.SpaceID)
	model.HideInactiveProjects = types.BoolValue(configuration.HideInactiveProjects)
	model.IncludedEnvironmentIDs = util.FlattenStringList(configuration.IncludedEnvironmentIDs)
	model.IncludedEnvironmentTags = util.FlattenStringList(configuration.IncludedEnvironmentTags)
	model.IncludedProjectGroupIDs = util.FlattenStringList(configuration.IncludedProjectGroupIDs)
	model.IncludedProjectIDs = util.FlattenStringList(configuration.IncludedProjectIDs)
	model.IncludedProjectTags = util.FlattenStringList(configuration.IncludedProjectTags)
	model.IncludedTenantIDs = util.FlattenStringList(configuration.IncludedTenantIDs)
	model.IncludedTenantTags = util.FlattenStringList(configuration.IncludedTenantTags)

	if configuration.ProjectLimit == nil {
		model.ProjectLimit = types.Int64Null()
	} else {
		model.ProjectLimit = types.Int64Value(*configuration.ProjectLimit)
	}
}
