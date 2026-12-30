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

type openTelemetryTraceFileExportConfigurationResource struct {
	*Config
}

var _ resource.Resource = &openTelemetryTraceFileExportConfigurationResource{}
var _ resource.ResourceWithImportState = &openTelemetryTraceFileExportConfigurationResource{}
var _ resource.ResourceWithModifyPlan = &openTelemetryTraceFileExportConfigurationResource{}

func NewOpenTelemetryTraceFileExportConfigurationResource() resource.Resource {
	return &openTelemetryTraceFileExportConfigurationResource{}
}

func (r *openTelemetryTraceFileExportConfigurationResource) Metadata(_ context.Context, _ resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = util.GetTypeName(schemas.OpenTelemetryTraceFileExportConfigurationResourceName)
}

func (r *openTelemetryTraceFileExportConfigurationResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schemas.OpenTelemetryTraceFileExportConfigurationSchema{}.GetResourceSchema()
}

func (r *openTelemetryTraceFileExportConfigurationResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.Config = ResourceConfiguration(req, resp)

	if r.Config != nil {
		// The endpoints this resource reads and write were added to Octopus in
		// 2026.1; an older instance answers neither of them, and the read of a
		// resource that cannot reach them would drop it from the state.
		resp.Diagnostics.Append(r.Config.EnsureResourceCompatibilityByVersion("open_telemetry_trace_file_export_configuration", "2026.1")...)
	}
}

func (r *openTelemetryTraceFileExportConfigurationResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	if req.ID != schemas.OpenTelemetryTraceFileExportConfigurationID {
		resp.Diagnostics.AddError("unexpected ID for OpenTelemetry trace file export configuration",
			fmt.Sprintf("There is only one OpenTelemetry trace file export configuration per Octopus Server, and Octopus addresses it by its route rather than by an ID it allocates. Import it with the ID %q.", schemas.OpenTelemetryTraceFileExportConfigurationID))
		return
	}
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

// ModifyPlan refuses two resources that give the one trace file export
// configuration different settings before anything is written. The two resources
// would otherwise undo each other in every apply without an error: Octopus
// replaces all three settings with every write, checks no version of the
// configuration, and answers both of two overlapping writes with the settings it
// accepted last.
func (r *openTelemetryTraceFileExportConfigurationResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() || r.Config == nil {
		return
	}

	var configured schemas.OpenTelemetryTraceFileExportConfigurationResourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &configured)...)
	if resp.Diagnostics.HasError() {
		return
	}

	claim := func(name string, value string) {
		claimed, found := r.Config.openTelemetryTraceFileExportClaims.LoadOrStore(name, value)
		if found && claimed.(string) != value {
			resp.Diagnostics.AddError("conflicting OpenTelemetry trace file export configuration settings",
				fmt.Sprintf("another resource gives %s a different value. There is only one OpenTelemetry trace file export configuration per Octopus Server, so let one resource manage it", name))
		}
	}
	if !configured.Enabled.IsNull() && !configured.Enabled.IsUnknown() {
		claim("enabled", fmt.Sprintf("%t", configured.Enabled.ValueBool()))
	}
	if !configured.MaxStorageSizeMegabytes.IsNull() && !configured.MaxStorageSizeMegabytes.IsUnknown() {
		claim("max_storage_size_megabytes", fmt.Sprintf("%d", configured.MaxStorageSizeMegabytes.ValueInt64()))
	}
	if !configured.RetentionDays.IsNull() && !configured.RetentionDays.IsUnknown() {
		claim("retention_days", fmt.Sprintf("%d", configured.RetentionDays.ValueInt64()))
	}
}

func (r *openTelemetryTraceFileExportConfigurationResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	util.Create(ctx, schemas.OpenTelemetryTraceFileExportConfigurationResourceDescription)

	var plan schemas.OpenTelemetryTraceFileExportConfigurationResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	request, err := r.openTelemetryTraceFileExportSettingsToWrite(&plan)
	if err != nil {
		resp.Diagnostics.AddError("unable to create OpenTelemetry trace file export configuration", err.Error())
		return
	}

	if _, err := modifyOpenTelemetryTraceFileExportConfiguration(r.Client, request); err != nil {
		resp.Diagnostics.AddError("unable to create OpenTelemetry trace file export configuration", err.Error())
		return
	}

	configuration, err := getOpenTelemetryTraceFileExportConfiguration(r.Client)
	if err != nil {
		resp.Diagnostics.AddError("unable to create OpenTelemetry trace file export configuration", err.Error())
		return
	}

	state := plan
	flattenOpenTelemetryTraceFileExportConfiguration(configuration, &state)

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *openTelemetryTraceFileExportConfigurationResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state schemas.OpenTelemetryTraceFileExportConfigurationResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	configuration, err := getOpenTelemetryTraceFileExportConfiguration(r.Client)
	if err != nil {
		if apiError, ok := err.(*core.APIError); ok && apiError.StatusCode == http.StatusNotFound {
			resp.State.RemoveResource(ctx)
			return
		}

		resp.Diagnostics.AddError("unable to load OpenTelemetry trace file export configuration", err.Error())
		return
	}

	flattenOpenTelemetryTraceFileExportConfiguration(configuration, &state)

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// Update writes what the instance is told about the traces it exports to files,
// which is the whole of what Octopus reads of a request for these settings: the
// export, the storage budget and the age limit are each required of a request, so
// a request naming one of them is refused rather than read as leaving the other
// two alone, and a request therefore has to name all three whatever the plan
// changes.
func (r *openTelemetryTraceFileExportConfigurationResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	util.Update(ctx, schemas.OpenTelemetryTraceFileExportConfigurationResourceDescription)

	var plan schemas.OpenTelemetryTraceFileExportConfigurationResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	request, err := r.openTelemetryTraceFileExportSettingsToWrite(&plan)
	if err != nil {
		resp.Diagnostics.AddError("unable to update OpenTelemetry trace file export configuration", err.Error())
		return
	}

	if _, err := modifyOpenTelemetryTraceFileExportConfiguration(r.Client, request); err != nil {
		resp.Diagnostics.AddError("unable to update OpenTelemetry trace file export configuration", err.Error())
		return
	}

	configuration, err := getOpenTelemetryTraceFileExportConfiguration(r.Client)
	if err != nil {
		resp.Diagnostics.AddError("unable to update OpenTelemetry trace file export configuration", err.Error())
		return
	}

	state := plan
	flattenOpenTelemetryTraceFileExportConfiguration(configuration, &state)

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// Delete leaves the configuration alone, because Octopus offers no way of
// removing it: the instance keeps the export this resource wrote until something
// else writes it, and the trace files that export has already written are left
// where they are, which is why a configuration of this type is destroyed without
// the traces of the instance moving or stopping.
func (r *openTelemetryTraceFileExportConfigurationResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	util.Delete(ctx, schemas.OpenTelemetryTraceFileExportConfigurationResourceDescription)
}

// openTelemetryTraceFileExportConfiguration is the OpenTelemetryTraceFileExport-
// Configuration the trace file export endpoints read and write. The
// configuration is a singleton addressed by the route it answers on rather than
// by an ID Octopus allocates, and it is system wide, so unlike most Octopus
// documents it belongs to no space.
//
// All three settings are read as plain values because Octopus answers all three of
// an instance whatever it has been told, the export it installs being off with a
// budget of 500 MB and no age limit. No ID is read because Octopus names none: the
// singleton that stores these settings carries a fixed ID internally but leaves it
// out of what it answers, so the ID of this resource is the provider's own.
type openTelemetryTraceFileExportConfiguration struct {
	Enabled                 bool  `json:"Enabled"`
	MaxStorageSizeMegabytes int64 `json:"MaxStorageSizeMegabytes"`
	RetentionDays           int64 `json:"RetentionDays"`
}

func openTelemetryTraceFileExportConfigurationPath() string {
	return "/api/configuration/open-telemetry-trace-file-export"
}

// getOpenTelemetryTraceFileExportConfiguration reads the trace file export
// configuration of the instance, which Octopus answers whether or not anything
// has ever written to it, and which it answers with the export it installs.
func getOpenTelemetryTraceFileExportConfiguration(client newclient.Client) (*openTelemetryTraceFileExportConfiguration, error) {
	return newclient.Get[openTelemetryTraceFileExportConfiguration](client.HttpSession(), openTelemetryTraceFileExportConfigurationPath())
}

// modifyOpenTelemetryTraceFileExportConfiguration writes what the instance is
// told about the traces it exports to files, which Octopus reads whole: the
// export, the storage budget and the age limit are each required of a request, so
// a request naming only some of them is refused rather than read as leaving the
// rest alone.
//
// Octopus answers an accepted request with the settings it has just stored, and
// refuses the rest as an error of the request rather than as a configuration
// saying so: a budget under 250 MB, an age below zero, and export switched on
// under an Octopus Cloud licence are each refused that way.
func modifyOpenTelemetryTraceFileExportConfiguration(client newclient.Client, configuration *openTelemetryTraceFileExportConfiguration) (*openTelemetryTraceFileExportConfiguration, error) {
	return newclient.Put[openTelemetryTraceFileExportConfiguration](client.HttpSession(), openTelemetryTraceFileExportConfigurationPath(), configuration)
}

// openTelemetryTraceFileExportConfigurationRequest composes the configuration a
// write makes from what the resource holds, which is everything Octopus reads of
// a request: the ID the resource carries is the fixed ID of the singleton and is
// read by no route at all, so it is sent nowhere.
func openTelemetryTraceFileExportConfigurationRequest(plan *schemas.OpenTelemetryTraceFileExportConfigurationResourceModel) *openTelemetryTraceFileExportConfiguration {
	return &openTelemetryTraceFileExportConfiguration{
		Enabled:                 plan.Enabled.ValueBool(),
		MaxStorageSizeMegabytes: plan.MaxStorageSizeMegabytes.ValueInt64(),
		RetentionDays:           plan.RetentionDays.ValueInt64(),
	}
}

// openTelemetryTraceFileExportSettingsToWrite composes the settings a write of
// the configuration makes, reading the instance for any setting the plan holds no
// value for.
//
// Octopus requires every setting of a request it accepts, so a plan naming one of
// them cannot be written as it stands, and a plan naming none would otherwise be
// a request refused outright rather than one adopting what the instance holds.
// The provider therefore writes all three whenever the plan does not name them,
// taking whatever the plan leaves out from the instance rather than settling on a
// value of its own, which is what keeps a change to the age limit alone from
// switching export off and a change to export alone from resetting the budget. A
// plan normally names all three: the attributes carry the settings of the state
// into the plan when a configuration leaves them out, so the instance is only
// asked when a configuration is created on an instance whose settings nothing in
// the state has ever recorded.
func (r *openTelemetryTraceFileExportConfigurationResource) openTelemetryTraceFileExportSettingsToWrite(plan *schemas.OpenTelemetryTraceFileExportConfigurationResourceModel) (*openTelemetryTraceFileExportConfiguration, error) {
	if !plan.Enabled.IsNull() && !plan.Enabled.IsUnknown() &&
		!plan.MaxStorageSizeMegabytes.IsNull() && !plan.MaxStorageSizeMegabytes.IsUnknown() &&
		!plan.RetentionDays.IsNull() && !plan.RetentionDays.IsUnknown() {
		return openTelemetryTraceFileExportConfigurationRequest(plan), nil
	}

	held, err := getOpenTelemetryTraceFileExportConfiguration(r.Client)
	if err != nil {
		return nil, fmt.Errorf("unable to load OpenTelemetry trace file export configuration: %w", err)
	}

	if plan.Enabled.IsNull() || plan.Enabled.IsUnknown() {
		plan.Enabled = types.BoolValue(held.Enabled)
	}

	if plan.MaxStorageSizeMegabytes.IsNull() || plan.MaxStorageSizeMegabytes.IsUnknown() {
		plan.MaxStorageSizeMegabytes = types.Int64Value(held.MaxStorageSizeMegabytes)
	}

	if plan.RetentionDays.IsNull() || plan.RetentionDays.IsUnknown() {
		plan.RetentionDays = types.Int64Value(held.RetentionDays)
	}

	return openTelemetryTraceFileExportConfigurationRequest(plan), nil
}

// flattenOpenTelemetryTraceFileExportConfiguration copies what Octopus reports
// into a resource model. The export, the storage budget and the age limit are
// what this resource writes and what the instance answers with, so everything the
// model holds apart from the ID comes back from the instance: Octopus names no ID
// of this configuration at all, so the ID is the fixed one of the singleton it
// stores.
func flattenOpenTelemetryTraceFileExportConfiguration(configuration *openTelemetryTraceFileExportConfiguration, model *schemas.OpenTelemetryTraceFileExportConfigurationResourceModel) {
	model.ID = types.StringValue(schemas.OpenTelemetryTraceFileExportConfigurationID)
	model.Enabled = types.BoolValue(configuration.Enabled)
	model.MaxStorageSizeMegabytes = types.Int64Value(configuration.MaxStorageSizeMegabytes)
	model.RetentionDays = types.Int64Value(configuration.RetentionDays)
}

// flattenOpenTelemetryTraceFileExportConfigurationDataSource copies what Octopus
// reports into the model of a data source, which holds the same settings a
// resource does because the configuration of the instance reports nothing else.
func flattenOpenTelemetryTraceFileExportConfigurationDataSource(configuration *openTelemetryTraceFileExportConfiguration) schemas.OpenTelemetryTraceFileExportConfigurationDataSourceModel {
	return schemas.OpenTelemetryTraceFileExportConfigurationDataSourceModel{
		Enabled:                 types.BoolValue(configuration.Enabled),
		ID:                      types.StringValue(schemas.OpenTelemetryTraceFileExportConfigurationID),
		MaxStorageSizeMegabytes: types.Int64Value(configuration.MaxStorageSizeMegabytes),
		RetentionDays:           types.Int64Value(configuration.RetentionDays),
	}
}
