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

type maintenanceConfigurationResource struct {
	*Config
}

var _ resource.Resource = &maintenanceConfigurationResource{}
var _ resource.ResourceWithImportState = &maintenanceConfigurationResource{}
var _ resource.ResourceWithModifyPlan = &maintenanceConfigurationResource{}

func NewMaintenanceConfigurationResource() resource.Resource {
	return &maintenanceConfigurationResource{}
}

func (r *maintenanceConfigurationResource) Metadata(_ context.Context, _ resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = util.GetTypeName(schemas.MaintenanceConfigurationResourceName)
}

func (r *maintenanceConfigurationResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schemas.MaintenanceConfigurationSchema{}.GetResourceSchema()
}

func (r *maintenanceConfigurationResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.Config = ResourceConfiguration(req, resp)
}

// ImportState refuses any ID but the fixed one the instance's single maintenance
// configuration carries. The read ignores the ID and fetches the configuration
// whatever ID it is given, so any other ID would silently adopt the
// instance's configuration and rewrite the ID in the state.
func (r *maintenanceConfigurationResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	if req.ID != schemas.MaintenanceConfigurationID {
		resp.Diagnostics.AddError("unexpected ID for maintenance configuration",
			fmt.Sprintf("There is only one maintenance configuration per Octopus Deploy instance, and Octopus addresses it by its route rather than by an ID it allocates. Import it with the ID %q.", schemas.MaintenanceConfigurationID))
		return
	}
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

// ModifyPlan refuses two resources that give the one maintenance configuration
// different modes. The two resources would otherwise undo each other in every
// apply, without an error: Octopus replaces the whole configuration with every
// write, and holds no version of it to refuse a stale one.
func (r *maintenanceConfigurationResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() || r.Config == nil {
		return
	}

	var configured schemas.MaintenanceConfigurationResourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &configured)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if !configured.IsInMaintenanceMode.IsNull() && !configured.IsInMaintenanceMode.IsUnknown() {
		value := fmt.Sprintf("%t", configured.IsInMaintenanceMode.ValueBool())
		claimed, found := r.Config.maintenanceConfigurationClaims.LoadOrStore("is_in_maintenance_mode", value)
		if found && claimed.(string) != value {
			resp.Diagnostics.AddError("conflicting maintenance configuration settings",
				"another resource gives is_in_maintenance_mode a different value. There is only one maintenance configuration per Octopus Deploy instance, so let one resource manage it")
		}
	}
}

func (r *maintenanceConfigurationResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	util.Create(ctx, schemas.MaintenanceConfigurationResourceDescription)

	var plan schemas.MaintenanceConfigurationResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	request, err := r.maintenanceConfigurationSettingsToWrite(&plan)
	if err != nil {
		resp.Diagnostics.AddError("unable to create maintenance configuration", err.Error())
		return
	}

	configuration, err := modifyMaintenanceConfiguration(r.Client, request)
	if err != nil {
		resp.Diagnostics.AddError("unable to create maintenance configuration", err.Error())
		return
	}

	state := plan
	flattenMaintenanceConfiguration(configuration, &state)

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *maintenanceConfigurationResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state schemas.MaintenanceConfigurationResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	configuration, err := getMaintenanceConfiguration(r.Client)
	if err != nil {
		if apiError, ok := err.(*core.APIError); ok && apiError.StatusCode == http.StatusNotFound {
			resp.State.RemoveResource(ctx)
			return
		}

		resp.Diagnostics.AddError("unable to load maintenance configuration", err.Error())
		return
	}

	flattenMaintenanceConfiguration(configuration, &state)

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// Update puts the instance into maintenance mode or takes it out of one, which is
// the whole of what Octopus reads of a request for these settings: the mode is
// required of every request it accepts and a request naming nothing is refused
// rather than read as leaving the mode alone, so a plan holding no mode of its
// own is written the mode the instance already holds.
func (r *maintenanceConfigurationResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	util.Update(ctx, schemas.MaintenanceConfigurationResourceDescription)

	var plan schemas.MaintenanceConfigurationResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	request, err := r.maintenanceConfigurationSettingsToWrite(&plan)
	if err != nil {
		resp.Diagnostics.AddError("unable to update maintenance configuration", err.Error())
		return
	}

	configuration, err := modifyMaintenanceConfiguration(r.Client, request)
	if err != nil {
		resp.Diagnostics.AddError("unable to update maintenance configuration", err.Error())
		return
	}

	next := plan
	flattenMaintenanceConfiguration(configuration, &next)

	resp.Diagnostics.Append(resp.State.Set(ctx, &next)...)
}

// Delete leaves the configuration alone, because Octopus offers no way of
// removing it: the instance stays in whatever maintenance mode was last written
// to it, which is why a configuration of this type is destroyed leaving an
// instance that was put into maintenance mode by it still in that mode, refusing
// changes from anyone who cannot administer the instance until the mode is
// written off it again - by another configuration of this type, by the web
// interface of the instance, or by the API of the instance directly.
func (r *maintenanceConfigurationResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	util.Delete(ctx, schemas.MaintenanceConfigurationResourceDescription)
}

// maintenanceConfiguration is the MaintenanceConfigurationResource the
// maintenance configuration endpoints read and write. The configuration is a
// singleton addressed by the route it answers on rather than by an ID Octopus
// allocates, and it is system wide, so unlike most Octopus documents it belongs
// to no space.
//
// The mode is read as a plain value rather than a pointer because Octopus always
// answers with one: the configuration is created not being in maintenance mode
// when an instance is installed, and reports that whatever the request that wrote
// it held. The ID Octopus reports of this configuration is the fixed ID its
// singleton carries, so the ID of this resource is that ID rather than the one
// read back, which is what keeps the ID of the resource the same whatever a write
// answers.
type maintenanceConfiguration struct {
	ID                  string `json:"Id"`
	IsInMaintenanceMode bool   `json:"IsInMaintenanceMode"`
}

func maintenanceConfigurationPath() string {
	return "/api/maintenanceconfiguration"
}

// getMaintenanceConfiguration reads the maintenance configuration of the
// instance, which Octopus answers whether or not anything has ever written to it,
// and which it answers with the mode an instance is installed holding.
//
// This is the read that says which mode the instance is in rather than which mode
// its status reports, which matters because the mode of the status of a cluster is
// carried to the nodes of that cluster from the configuration rather than read off
// it for every request, so a node can report a mode the instance has already been
// moved out of, or the other way around, while that catch-up runs.
func getMaintenanceConfiguration(client newclient.Client) (*maintenanceConfiguration, error) {
	return newclient.Get[maintenanceConfiguration](client.HttpSession(), maintenanceConfigurationPath())
}

// modifyMaintenanceConfiguration puts the instance into maintenance mode or takes
// it out of one, which Octopus answers with the configuration as it now holds it.
//
// Octopus requires the mode of every request it accepts - naming none of it is a
// request refused with an error of the request rather than a mode of the
// provider's own - and reads anything else a request names as nothing at all. The
// route a write is made on is one of the routes Octopus keeps open while an
// instance is in maintenance mode, so an instance is always reachable to be taken
// out of it again.
func modifyMaintenanceConfiguration(client newclient.Client, configuration *maintenanceConfiguration) (*maintenanceConfiguration, error) {
	return newclient.Put[maintenanceConfiguration](client.HttpSession(), maintenanceConfigurationPath(), configuration)
}

// maintenanceConfigurationRequest composes the configuration a write makes from
// what the resource holds, which is the whole of what Octopus is asked for a
// maintenance mode besides the fixed ID it reports of itself, so a write always
// names the setting Octopus requires.
func maintenanceConfigurationRequest(plan *schemas.MaintenanceConfigurationResourceModel) *maintenanceConfiguration {
	return &maintenanceConfiguration{
		IsInMaintenanceMode: plan.IsInMaintenanceMode.ValueBool(),
	}
}

// maintenanceConfigurationSettingsToWrite composes the settings a write of the
// configuration makes, reading the instance for the setting the plan holds no
// value for.
//
// Octopus requires the mode with every request it accepts, so a plan naming
// nothing is written the mode the instance already holds rather than the mode an
// unset attribute settles on, which is what keeps a configuration naming no mode
// - one adopting an instance that was put into maintenance mode from its own web
// interface, for instance - from taking that instance out of maintenance mode. A
// plan normally names the mode: the attribute carries the mode of the state into
// the plan when a configuration leaves it out, so the instance is only asked when
// a configuration is created on an instance whose mode nothing in the state has
// ever recorded.
func (r *maintenanceConfigurationResource) maintenanceConfigurationSettingsToWrite(plan *schemas.MaintenanceConfigurationResourceModel) (*maintenanceConfiguration, error) {
	if !plan.IsInMaintenanceMode.IsNull() && !plan.IsInMaintenanceMode.IsUnknown() {
		return maintenanceConfigurationRequest(plan), nil
	}

	held, err := getMaintenanceConfiguration(r.Client)
	if err != nil {
		return nil, fmt.Errorf("unable to load maintenance configuration: %w", err)
	}

	plan.IsInMaintenanceMode = types.BoolValue(held.IsInMaintenanceMode)

	return maintenanceConfigurationRequest(plan), nil
}

// flattenMaintenanceConfiguration copies what Octopus reports into a resource
// model. The mode is the only setting this configuration has, so everything the
// model holds apart from the ID comes back from the instance: Octopus reports only
// the fixed ID of the singleton that stores these settings, so the ID is that ID
// rather than whatever a write answered with.
func flattenMaintenanceConfiguration(configuration *maintenanceConfiguration, model *schemas.MaintenanceConfigurationResourceModel) {
	model.ID = types.StringValue(schemas.MaintenanceConfigurationID)
	model.IsInMaintenanceMode = types.BoolValue(configuration.IsInMaintenanceMode)
}

// flattenMaintenanceConfigurationDataSource copies what Octopus reports into the
// model of a data source, which holds the same setting a resource does because the
// configuration of the instance reports nothing else.
func flattenMaintenanceConfigurationDataSource(configuration *maintenanceConfiguration) schemas.MaintenanceConfigurationDataSourceModel {
	return schemas.MaintenanceConfigurationDataSourceModel{
		ID:                  types.StringValue(schemas.MaintenanceConfigurationID),
		IsInMaintenanceMode: types.BoolValue(configuration.IsInMaintenanceMode),
	}
}
