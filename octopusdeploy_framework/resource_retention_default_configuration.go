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

type retentionDefaultConfigurationResource struct {
	*Config
}

var _ resource.Resource = &retentionDefaultConfigurationResource{}
var _ resource.ResourceWithImportState = &retentionDefaultConfigurationResource{}
var _ resource.ResourceWithModifyPlan = &retentionDefaultConfigurationResource{}

func NewRetentionDefaultConfigurationResource() resource.Resource {
	return &retentionDefaultConfigurationResource{}
}

func (r *retentionDefaultConfigurationResource) Metadata(_ context.Context, _ resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = util.GetTypeName(schemas.RetentionDefaultConfigurationResourceName)
}

func (r *retentionDefaultConfigurationResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schemas.RetentionDefaultConfigurationSchema{}.GetResourceSchema()
}

func (r *retentionDefaultConfigurationResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.Config = ResourceConfiguration(req, resp)
}

// ImportState refuses any ID but the fixed one the instance's single retention
// default configuration carries. The read ignores the ID and fetches the
// configuration whatever ID it is given, so any other ID would silently adopt
// the instance's configuration and rewrite the ID in the state.
func (r *retentionDefaultConfigurationResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	if req.ID != schemas.RetentionDefaultConfigurationID {
		resp.Diagnostics.AddError("unexpected ID for retention default configuration",
			fmt.Sprintf("There is only one retention default configuration per Octopus Deploy instance, and Octopus addresses it by its route rather than by an ID it allocates. Import it with the ID %q.", schemas.RetentionDefaultConfigurationID))
		return
	}
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

// ModifyPlan refuses two resources that give the one retention default
// configuration different retention_days. The two resources would otherwise undo
// each other in every apply, without an error: Octopus replaces the whole
// configuration with every write, and holds no version of it to refuse a stale
// one. Omitting the attribute is a claim of no default, distinct from any count.
func (r *retentionDefaultConfigurationResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() || r.Config == nil {
		return
	}

	var configured schemas.RetentionDefaultConfigurationResourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &configured)...)
	if resp.Diagnostics.HasError() {
		return
	}

	value := "<no default>"
	if !configured.RetentionDays.IsNull() && !configured.RetentionDays.IsUnknown() {
		value = fmt.Sprintf("%d", configured.RetentionDays.ValueInt64())
	}

	claimed, found := r.Config.retentionDefaultConfigurationClaims.LoadOrStore("retention_days", value)
	if found && claimed.(string) != value {
		resp.Diagnostics.AddError("conflicting retention default configuration settings",
			"another resource gives retention_days a different value. There is only one retention default configuration per Octopus Deploy instance, so let one resource manage it")
	}
}

func (r *retentionDefaultConfigurationResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	util.Create(ctx, schemas.RetentionDefaultConfigurationResourceDescription)

	var plan schemas.RetentionDefaultConfigurationResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := modifyRetentionDefaultConfiguration(r.Client, retentionDefaultConfigurationRequest(&plan)); err != nil {
		resp.Diagnostics.AddError("unable to create retention default configuration", err.Error())
		return
	}

	configuration, err := getRetentionDefaultConfiguration(r.Client)
	if err != nil {
		resp.Diagnostics.AddError("unable to create retention default configuration", err.Error())
		return
	}

	state := plan
	flattenRetentionDefaultConfiguration(configuration, &state)

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *retentionDefaultConfigurationResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state schemas.RetentionDefaultConfigurationResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	configuration, err := getRetentionDefaultConfiguration(r.Client)
	if err != nil {
		if apiError, ok := err.(*core.APIError); ok && apiError.StatusCode == http.StatusNotFound {
			resp.State.RemoveResource(ctx)
			return
		}

		resp.Diagnostics.AddError("unable to load retention default configuration", err.Error())
		return
	}

	flattenRetentionDefaultConfiguration(configuration, &state)

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// Update writes the default retention policy of the instance, which Octopus
// replaces whole with every request it accepts: this configuration holds one
// setting, and a request naming none of them leaves the instance with no default
// rather than with the default it held.
func (r *retentionDefaultConfigurationResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	util.Update(ctx, schemas.RetentionDefaultConfigurationResourceDescription)

	var plan schemas.RetentionDefaultConfigurationResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := modifyRetentionDefaultConfiguration(r.Client, retentionDefaultConfigurationRequest(&plan)); err != nil {
		resp.Diagnostics.AddError("unable to update retention default configuration", err.Error())
		return
	}

	configuration, err := getRetentionDefaultConfiguration(r.Client)
	if err != nil {
		resp.Diagnostics.AddError("unable to update retention default configuration", err.Error())
		return
	}

	state := plan
	flattenRetentionDefaultConfiguration(configuration, &state)

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// Delete leaves the configuration alone, because Octopus offers no way of
// removing it: the instance keeps the default this resource wrote until something
// else writes it, which is why a configuration of this type is destroyed without
// the retention of the instance changing.
func (r *retentionDefaultConfigurationResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	util.Delete(ctx, schemas.RetentionDefaultConfigurationResourceDescription)
}

// retentionDefaultConfiguration is the RetentionDefaultConfigurationResource the
// retention default configuration endpoints read and write. The resource is a
// singleton addressed by the fixed ID the singleton carries rather than one
// Octopus allocates, and it is system wide, so unlike most Octopus documents it
// belongs to no space.
//
// The days are read as a pointer because Octopus reports an instance holding no
// default as null - which is where it keeps everything forever - and a resource
// has to tell that apart from a default of no days at all. The ID is read because
// Octopus reports it, though it reports only the fixed ID of the singleton.
type retentionDefaultConfiguration struct {
	ID            string `json:"Id"`
	RetentionDays *int64 `json:"RetentionDays"`
}

func retentionDefaultConfigurationPath() string {
	return "/api/configuration/retention-default"
}

// getRetentionDefaultConfiguration reads the retention default configuration of
// the instance, which Octopus answers whether or not anything has ever set a
// default on it.
func getRetentionDefaultConfiguration(client newclient.Client) (*retentionDefaultConfiguration, error) {
	return newclient.Get[retentionDefaultConfiguration](client.HttpSession(), retentionDefaultConfigurationPath())
}

// modifyRetentionDefaultConfiguration writes the default retention policy of the
// instance, which Octopus replaces whole. Octopus answers this request with
// nothing at all, so what the instance holds afterwards has to be asked for
// rather than read from the answer, and a refusal - a count below zero, or one
// above the limit the licence of the instance allows - arrives as an error of the
// request rather than as a configuration that says so.
func modifyRetentionDefaultConfiguration(client newclient.Client, configuration *retentionDefaultConfiguration) error {
	_, err := newclient.Put[retentionDefaultConfiguration](client.HttpSession(), retentionDefaultConfigurationPath(), configuration)
	return err
}

// retentionDefaultConfigurationRequest composes the configuration a write makes
// from what the resource holds. The days of a configuration naming none are sent
// as nothing at all, which is what clearing the default of the instance is.
func retentionDefaultConfigurationRequest(model *schemas.RetentionDefaultConfigurationResourceModel) *retentionDefaultConfiguration {
	return &retentionDefaultConfiguration{
		RetentionDays: retentionDefaultConfigurationDays(model.RetentionDays),
	}
}

// flattenRetentionDefaultConfiguration copies what Octopus reports into a resource
// model. The ID is taken from the fixed ID of the singleton rather than from what
// a write answered, because a write of this configuration answers nothing at all,
// and the days are taken from the answer, which is the only place the default of
// the instance is known.
func flattenRetentionDefaultConfiguration(configuration *retentionDefaultConfiguration, model *schemas.RetentionDefaultConfigurationResourceModel) {
	model.ID = types.StringValue(schemas.RetentionDefaultConfigurationID)
	model.RetentionDays = flattenOptionalInt64(configuration.RetentionDays)
}

// flattenRetentionDefaultConfigurationDataSource copies what Octopus reports into
// the model of a data source, which holds the same settings a resource does
// because the configuration of the instance reports nothing else.
func flattenRetentionDefaultConfigurationDataSource(configuration *retentionDefaultConfiguration) schemas.RetentionDefaultConfigurationDataSourceModel {
	return schemas.RetentionDefaultConfigurationDataSourceModel{
		ID:            types.StringValue(schemas.RetentionDefaultConfigurationID),
		RetentionDays: flattenOptionalInt64(configuration.RetentionDays),
	}
}

// retentionDefaultConfigurationDays reads the configured days, answering nil for
// the null and unknown values of a configuration naming no default, which is how
// Octopus is told to hold none.
func retentionDefaultConfigurationDays(value types.Int64) *int64 {
	if value.IsNull() || value.IsUnknown() {
		return nil
	}

	days := value.ValueInt64()
	return &days
}
