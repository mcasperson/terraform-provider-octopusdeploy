package octopusdeploy_framework

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/newclient"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type telemetryConfigurationResource struct {
	*Config
}

var _ resource.Resource = &telemetryConfigurationResource{}
var _ resource.ResourceWithImportState = &telemetryConfigurationResource{}
var _ resource.ResourceWithModifyPlan = &telemetryConfigurationResource{}

func NewTelemetryConfigurationResource() resource.Resource {
	return &telemetryConfigurationResource{}
}

func (r *telemetryConfigurationResource) Metadata(_ context.Context, _ resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = util.GetTypeName(schemas.TelemetryConfigurationResourceName)
}

func (r *telemetryConfigurationResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schemas.TelemetryConfigurationSchema{}.GetResourceSchema()
}

func (r *telemetryConfigurationResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.Config = ResourceConfiguration(req, resp)
}

func (r *telemetryConfigurationResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	if req.ID != schemas.TelemetryConfigurationID {
		resp.Diagnostics.AddError("unexpected ID for telemetry configuration",
			fmt.Sprintf("There is only one telemetry configuration per Octopus Server, and Octopus addresses it by its route rather than by an ID it allocates. Import it with the ID %q.", schemas.TelemetryConfigurationID))
		return
	}
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

// ModifyPlan refuses two resources that give the one telemetry configuration
// different settings, and refuses a setting a licence-enforced instance
// would reject, before anything is written. The two resources would
// otherwise undo each other in every apply, without an error: Octopus
// replaces the whole configuration with every write.
func (r *telemetryConfigurationResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() || r.Config == nil {
		return
	}

	var configured schemas.TelemetryConfigurationResourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &configured)...)
	if resp.Diagnostics.HasError() {
		return
	}

	claim := func(name string, value string) {
		claimed, found := r.Config.telemetryConfigurationClaims.LoadOrStore(name, value)
		if found && claimed.(string) != value {
			resp.Diagnostics.AddError("conflicting telemetry configuration settings",
				fmt.Sprintf("another resource gives %s a different value. There is only one telemetry configuration per Octopus Server, so let one resource manage it", name))
		}
	}
	if !configured.Enabled.IsNull() && !configured.Enabled.IsUnknown() {
		claim("enabled", fmt.Sprintf("%t", configured.Enabled.ValueBool()))
	}
	if !configured.Mode.IsNull() && !configured.Mode.IsUnknown() {
		claim("mode", configured.Mode.ValueString())
	}

	if r.Client != nil &&
		((!configured.Enabled.IsNull() && !configured.Enabled.IsUnknown() && !configured.Enabled.ValueBool()) ||
			(!configured.Mode.IsNull() && !configured.Mode.IsUnknown() && configured.Mode.ValueString() != "All")) {
		if held, err := getTelemetryConfiguration(r.Client); err == nil && held.IsTelemetryEnforced {
			resp.Diagnostics.AddError("telemetry is enforced by the licence",
				"The licence this instance runs under enforces telemetry reporting, so Octopus refuses a configuration that turns reporting off or reports in a mode short of All. Set enabled = true and mode = \"All\".")
		}
	}
}

func (r *telemetryConfigurationResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	util.Create(ctx, schemas.TelemetryConfigurationResourceDescription)

	var plan schemas.TelemetryConfigurationResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	request, err := r.telemetryConfigurationSettingsToWrite(&plan)
	if err != nil {
		resp.Diagnostics.AddError("unable to create telemetry configuration", err.Error())
		return
	}

	configuration, err := modifyTelemetryConfiguration(r.Client, request)
	if err != nil {
		resp.Diagnostics.AddError("unable to create telemetry configuration", err.Error())
		return
	}

	state := plan
	flattenTelemetryConfiguration(configuration, &state)

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *telemetryConfigurationResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state schemas.TelemetryConfigurationResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	configuration, err := getTelemetryConfiguration(r.Client)
	if err != nil {
		if apiError, ok := err.(*core.APIError); ok && apiError.StatusCode == http.StatusNotFound {
			resp.State.RemoveResource(ctx)
			return
		}

		resp.Diagnostics.AddError("unable to load telemetry configuration", err.Error())
		return
	}

	flattenTelemetryConfiguration(configuration, &state)

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// Update writes the reporting the instance is told to do, which is the whole of
// what Octopus reads of a request for these settings: it holds no way of turning
// reporting off and back on again without naming the mode it reports in, and
// reads a request naming no reporting flag as asking for reporting to stop, so a
// plan leaving either out carries the value the state already holds for it.
func (r *telemetryConfigurationResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	util.Update(ctx, schemas.TelemetryConfigurationResourceDescription)

	var plan schemas.TelemetryConfigurationResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	request, err := r.telemetryConfigurationSettingsToWrite(&plan)
	if err != nil {
		resp.Diagnostics.AddError("unable to update telemetry configuration", err.Error())
		return
	}

	configuration, err := modifyTelemetryConfiguration(r.Client, request)
	if err != nil {
		resp.Diagnostics.AddError("unable to update telemetry configuration", err.Error())
		return
	}

	next := plan
	flattenTelemetryConfiguration(configuration, &next)

	resp.Diagnostics.Append(resp.State.Set(ctx, &next)...)
}

// Delete leaves the configuration alone, because Octopus offers no way of
// removing it: the instance keeps the reporting this resource wrote until
// something else writes it, which is why the reporting is reported as held by an
// instance a configuration of this type was destroyed on.
func (r *telemetryConfigurationResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	util.Delete(ctx, schemas.TelemetryConfigurationResourceDescription)
}

// telemetryConfiguration is the TelemetryConfigurationResource the telemetry
// configuration endpoints read and write. The resource is a singleton addressed
// by the fixed ID of the singleton rather than one Octopus allocates, and it is
// system wide, so unlike most Octopus documents it belongs to no space.
//
// The reporting flag and the mode are read as plain values because Octopus
// answers both whatever the instance holds, the configuration being created with
// its defaults when an instance is installed. The enforcement flag and the date
// the configuration stopped being presented as new are read as plain values for
// the same reason, and are answered even though Octopus reads nothing for them of
// a request: the first comes from the licence the instance runs under and the
// second is moved by the instance itself.
//
// Octopus reports no modifier or modification date of this configuration, so
// neither is held here: it omits both of the fields its resource carries for
// them, whether the configuration has been written or not.
type telemetryConfiguration struct {
	Enabled             bool      `json:"Enabled"`
	ID                  string    `json:"Id"`
	IsTelemetryEnforced bool      `json:"IsTelemetryEnforced"`
	Mode                string    `json:"Mode"`
	ShowAsNewUntil      time.Time `json:"ShowAsNewUntil"`
}

func telemetryConfigurationPath() string {
	return "/api/telemetryconfiguration"
}

// getTelemetryConfiguration reads the telemetry configuration of the instance,
// which Octopus answers whether or not anything has ever written to it.
func getTelemetryConfiguration(client newclient.Client) (*telemetryConfiguration, error) {
	return newclient.Get[telemetryConfiguration](client.HttpSession(), telemetryConfigurationPath())
}

// modifyTelemetryConfiguration writes the reporting the instance is told to do,
// which Octopus reads whole: a request naming no reporting flag is read as
// asking for reporting to stop rather than as leaving it alone, so a request has
// to name both the flag and the mode to change one of them.
//
// Octopus reads nothing else of the request: the licence enforcement it reports
// comes from the licence rather than from what it is sent, and the date the
// configuration stops being presented as new is its own to move.
func modifyTelemetryConfiguration(client newclient.Client, configuration *telemetryConfiguration) (*telemetryConfiguration, error) {
	return newclient.Put[telemetryConfiguration](client.HttpSession(), telemetryConfigurationPath(), configuration)
}

// telemetryConfigurationRequest composes the configuration a write makes from
// what the resource holds, which is everything Octopus reads of a request apart
// from what it reports of its own accord.
func telemetryConfigurationRequest(plan *schemas.TelemetryConfigurationResourceModel) *telemetryConfiguration {
	return &telemetryConfiguration{
		Enabled: plan.Enabled.ValueBool(),
		Mode:    plan.Mode.ValueString(),
	}
}

// telemetryConfigurationSettingsToWrite composes the settings a write of the
// configuration makes, reading the instance for any setting the plan holds no
// value for.
//
// Octopus reads a request naming no reporting flag as asking for reporting to
// stop, and reads a request naming no mode as asking to keep the mode it holds,
// so the two settings do not default the same way and a plan naming neither
// would otherwise stop reporting while keeping the mode. The provider therefore
// writes both whenever the plan does not name them, taking them from the instance
// rather than settling on a value of its own, which is what keeps a change to the
// mode alone from turning reporting off. A plan normally names both: the
// attributes carry the settings of the state into the plan when a configuration
// leaves them out, so the instance is only asked when a configuration is created
// on an instance whose settings nothing in the state has ever recorded.
func (r *telemetryConfigurationResource) telemetryConfigurationSettingsToWrite(plan *schemas.TelemetryConfigurationResourceModel) (*telemetryConfiguration, error) {
	if !plan.Enabled.IsNull() && !plan.Enabled.IsUnknown() &&
		!plan.Mode.IsNull() && !plan.Mode.IsUnknown() {
		return telemetryConfigurationRequest(plan), nil
	}

	held, err := getTelemetryConfiguration(r.Client)
	if err != nil {
		return nil, fmt.Errorf("unable to load telemetry configuration: %w", err)
	}

	if plan.Enabled.IsNull() || plan.Enabled.IsUnknown() {
		plan.Enabled = types.BoolValue(held.Enabled)
	}

	if plan.Mode.IsNull() || plan.Mode.IsUnknown() {
		plan.Mode = types.StringValue(held.Mode)
	}

	return telemetryConfigurationRequest(plan), nil
}

// flattenTelemetryConfiguration copies what Octopus reports into a resource
// model. The mode and reporting flag of the configuration are what this resource
// writes, and the enforcement flag and the date it stopped being presented as
// new are what Octopus reports of the instance rather than what it is told, so
// everything the model holds comes back from the instance.
func flattenTelemetryConfiguration(configuration *telemetryConfiguration, model *schemas.TelemetryConfigurationResourceModel) {
	model.ID = types.StringValue(configuration.ID)
	model.Enabled = types.BoolValue(configuration.Enabled)
	model.IsTelemetryEnforced = types.BoolValue(configuration.IsTelemetryEnforced)
	model.Mode = types.StringValue(configuration.Mode)
	model.ShowAsNewUntil = types.StringValue(configuration.ShowAsNewUntil.Format(time.RFC3339))
}

// flattenTelemetryConfigurationDataSource copies what Octopus reports into the
// model of a data source, which holds the same settings a resource does because
// the configuration of the instance reports nothing else.
func flattenTelemetryConfigurationDataSource(configuration *telemetryConfiguration) schemas.TelemetryConfigurationDataSourceModel {
	return schemas.TelemetryConfigurationDataSourceModel{
		Enabled:             types.BoolValue(configuration.Enabled),
		ID:                  types.StringValue(configuration.ID),
		IsTelemetryEnforced: types.BoolValue(configuration.IsTelemetryEnforced),
		Mode:                types.StringValue(configuration.Mode),
		ShowAsNewUntil:      types.StringValue(configuration.ShowAsNewUntil.Format(time.RFC3339)),
	}
}
