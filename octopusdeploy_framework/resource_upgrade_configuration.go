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

type upgradeConfigurationResource struct {
	*Config
}

var _ resource.Resource = &upgradeConfigurationResource{}
var _ resource.ResourceWithImportState = &upgradeConfigurationResource{}
var _ resource.ResourceWithModifyPlan = &upgradeConfigurationResource{}

func NewUpgradeConfigurationResource() resource.Resource {
	return &upgradeConfigurationResource{}
}

func (r *upgradeConfigurationResource) Metadata(_ context.Context, _ resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = util.GetTypeName(schemas.UpgradeConfigurationResourceName)
}

func (r *upgradeConfigurationResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schemas.UpgradeConfigurationSchema{}.GetResourceSchema()
}

func (r *upgradeConfigurationResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.Config = ResourceConfiguration(req, resp)
}

func (r *upgradeConfigurationResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	if req.ID != schemas.UpgradeConfigurationID {
		resp.Diagnostics.AddError("unexpected ID for upgrade configuration",
			fmt.Sprintf("There is only one upgrade configuration per Octopus Server, and Octopus addresses it by its route rather than by an ID it allocates. Import it with the ID %q.", schemas.UpgradeConfigurationID))
		return
	}
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

// ModifyPlan refuses two resources that give the one upgrade configuration
// different settings. The two resources would otherwise undo each other in
// every apply, without an error: Octopus replaces the whole configuration
// with every write.
func (r *upgradeConfigurationResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() || r.Config == nil {
		return
	}

	var configured schemas.UpgradeConfigurationResourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &configured)...)
	if resp.Diagnostics.HasError() {
		return
	}

	claim := func(name string, value string) {
		claimed, found := r.Config.upgradeConfigurationClaims.LoadOrStore(name, value)
		if found && claimed.(string) != value {
			resp.Diagnostics.AddError("conflicting upgrade configuration settings",
				fmt.Sprintf("another resource gives %s a different value. There is only one upgrade configuration per Octopus Server, so let one resource manage it", name))
		}
	}
	if !configured.AllowChecking.IsNull() && !configured.AllowChecking.IsUnknown() {
		claim("allow_checking", fmt.Sprintf("%t", configured.AllowChecking.ValueBool()))
	}
	if !configured.IncludeStatistics.IsNull() && !configured.IncludeStatistics.IsUnknown() {
		claim("include_statistics", fmt.Sprintf("%t", configured.IncludeStatistics.ValueBool()))
	}
	if !configured.NotificationMode.IsNull() && !configured.NotificationMode.IsUnknown() {
		claim("notification_mode", configured.NotificationMode.ValueString())
	}
}

func (r *upgradeConfigurationResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	util.Create(ctx, schemas.UpgradeConfigurationResourceDescription)

	var plan schemas.UpgradeConfigurationResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	request, err := r.upgradeConfigurationSettingsToWrite(&plan)
	if err != nil {
		resp.Diagnostics.AddError("unable to create upgrade configuration", err.Error())
		return
	}

	configuration, err := modifyUpgradeConfiguration(r.Client, request)
	if err != nil {
		resp.Diagnostics.AddError("unable to create upgrade configuration", err.Error())
		return
	}

	state := plan
	flattenUpgradeConfiguration(configuration, &state)

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *upgradeConfigurationResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state schemas.UpgradeConfigurationResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	configuration, err := getUpgradeConfiguration(r.Client)
	if err != nil {
		if apiError, ok := err.(*core.APIError); ok && apiError.StatusCode == http.StatusNotFound {
			resp.State.RemoveResource(ctx)
			return
		}

		resp.Diagnostics.AddError("unable to load upgrade configuration", err.Error())
		return
	}

	flattenUpgradeConfiguration(configuration, &state)

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// Update writes the whole configuration, which is what Octopus replaces with
// every request: it holds no way of changing one setting of the singleton
// without naming the others, so a plan that leaves a setting out of its own
// configuration carries the value the state already holds for it.
func (r *upgradeConfigurationResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	util.Update(ctx, schemas.UpgradeConfigurationResourceDescription)

	var plan schemas.UpgradeConfigurationResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	request, err := r.upgradeConfigurationSettingsToWrite(&plan)
	if err != nil {
		resp.Diagnostics.AddError("unable to update upgrade configuration", err.Error())
		return
	}

	configuration, err := modifyUpgradeConfiguration(r.Client, request)
	if err != nil {
		resp.Diagnostics.AddError("unable to update upgrade configuration", err.Error())
		return
	}

	next := plan
	flattenUpgradeConfiguration(configuration, &next)

	resp.Diagnostics.Append(resp.State.Set(ctx, &next)...)
}

// Delete leaves the configuration alone, because Octopus offers no way of
// removing it: the instance keeps the upgrade policy this resource wrote until
// something else writes it, which is why the policy is reported as held by an
// instance a configuration of this type was destroyed on.
func (r *upgradeConfigurationResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	util.Delete(ctx, schemas.UpgradeConfigurationResourceDescription)
}

// upgradeConfiguration is the UpgradeConfigurationResource the upgrade
// configuration endpoints read and write. The resource is a singleton addressed
// by the fixed ID of the singleton rather than one Octopus allocates, and it is
// system wide, so unlike most Octopus documents it belongs to no space.
//
// Every setting is reported and read as a plain value rather than a pointer
// because Octopus answers all three of them whatever the instance holds: the
// configuration is created with its defaults when an instance is installed, so
// unlike the properties of a document that may hold nothing at all, none of them
// is ever reported as null.
type upgradeConfiguration struct {
	AllowChecking     bool   `json:"AllowChecking"`
	ID                string `json:"Id"`
	IncludeStatistics bool   `json:"IncludeStatistics"`
	NotificationMode  string `json:"NotificationMode"`
}

func upgradeConfigurationPath() string {
	return "/api/upgradeconfiguration"
}

// getUpgradeConfiguration reads the upgrade configuration of the instance, which
// Octopus answers whether or not the instance has ever asked for a newer version
// of itself.
func getUpgradeConfiguration(client newclient.Client) (*upgradeConfiguration, error) {
	return newclient.Get[upgradeConfiguration](client.HttpSession(), upgradeConfigurationPath())
}

// modifyUpgradeConfiguration writes the configuration, which Octopus replaces
// whole: all three settings are required of every request it accepts, so a
// request naming fewer than that is refused rather than defaulted.
func modifyUpgradeConfiguration(client newclient.Client, configuration *upgradeConfiguration) (*upgradeConfiguration, error) {
	return newclient.Put[upgradeConfiguration](client.HttpSession(), upgradeConfigurationPath(), configuration)
}

// upgradeConfigurationRequest composes the configuration a write makes from what
// the resource holds, which is everything Octopus reports of the singleton apart
// from the ID it carries, so a write always names the settings Octopus requires.
func upgradeConfigurationRequest(plan *schemas.UpgradeConfigurationResourceModel) *upgradeConfiguration {
	mode := plan.NotificationMode.ValueString()
	if canonical := schemas.CanonicalUpgradeNotificationMode(mode); canonical != "" {
		mode = canonical
	}
	return &upgradeConfiguration{
		AllowChecking:     plan.AllowChecking.ValueBool(),
		IncludeStatistics: plan.IncludeStatistics.ValueBool(),
		NotificationMode:  mode,
	}
}

// upgradeConfigurationSettingsToWrite composes the settings a write of the
// configuration makes, reading the instance for any setting the plan holds no
// value for.
//
// Octopus requires all three settings with every request it accepts and replaces
// the whole of the configuration with it, so a plan naming fewer than that is
// written the whole of what the instance already holds rather than the zero
// value each kind of attribute settles on, which is what keeps a change to one
// setting from resetting the other two. A plan normally names everything: the
// attributes carry the settings of the state into the plan when a configuration
// leaves them out, so the instance is only asked when a configuration is created
// on an instance whose settings nothing in the state has ever recorded.
func (r *upgradeConfigurationResource) upgradeConfigurationSettingsToWrite(plan *schemas.UpgradeConfigurationResourceModel) (*upgradeConfiguration, error) {
	if !plan.AllowChecking.IsNull() && !plan.AllowChecking.IsUnknown() &&
		!plan.IncludeStatistics.IsNull() && !plan.IncludeStatistics.IsUnknown() &&
		!plan.NotificationMode.IsNull() && !plan.NotificationMode.IsUnknown() {
		return upgradeConfigurationRequest(plan), nil
	}

	held, err := getUpgradeConfiguration(r.Client)
	if err != nil {
		return nil, fmt.Errorf("unable to load upgrade configuration: %w", err)
	}

	if plan.AllowChecking.IsNull() || plan.AllowChecking.IsUnknown() {
		plan.AllowChecking = types.BoolValue(held.AllowChecking)
	}

	if plan.IncludeStatistics.IsNull() || plan.IncludeStatistics.IsUnknown() {
		plan.IncludeStatistics = types.BoolValue(held.IncludeStatistics)
	}

	if plan.NotificationMode.IsNull() || plan.NotificationMode.IsUnknown() {
		plan.NotificationMode = types.StringValue(held.NotificationMode)
	}

	return upgradeConfigurationRequest(plan), nil
}

// flattenUpgradeConfiguration copies what Octopus reports into a resource model.
// The configuration holds nothing Octopus is told rather than reports, so
// everything the model holds comes back from the instance.
func flattenUpgradeConfiguration(configuration *upgradeConfiguration, model *schemas.UpgradeConfigurationResourceModel) {
	model.ID = types.StringValue(configuration.ID)
	model.AllowChecking = types.BoolValue(configuration.AllowChecking)
	model.IncludeStatistics = types.BoolValue(configuration.IncludeStatistics)
	model.NotificationMode = types.StringValue(configuration.NotificationMode)
}

// flattenUpgradeConfigurationDataSource copies what Octopus reports into the
// model of a data source, which holds the same settings a resource does because
// the configuration of the instance reports nothing else.
func flattenUpgradeConfigurationDataSource(configuration *upgradeConfiguration) schemas.UpgradeConfigurationDataSourceModel {
	return schemas.UpgradeConfigurationDataSourceModel{
		ID:                types.StringValue(configuration.ID),
		AllowChecking:     types.BoolValue(configuration.AllowChecking),
		IncludeStatistics: types.BoolValue(configuration.IncludeStatistics),
		NotificationMode:  types.StringValue(configuration.NotificationMode),
	}
}
