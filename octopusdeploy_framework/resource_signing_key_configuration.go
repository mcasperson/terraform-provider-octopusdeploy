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

type signingKeyConfigurationResource struct {
	*Config
}

var _ resource.Resource = &signingKeyConfigurationResource{}
var _ resource.ResourceWithImportState = &signingKeyConfigurationResource{}
var _ resource.ResourceWithModifyPlan = &signingKeyConfigurationResource{}

func NewSigningKeyConfigurationResource() resource.Resource {
	return &signingKeyConfigurationResource{}
}

func (r *signingKeyConfigurationResource) Metadata(_ context.Context, _ resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = util.GetTypeName(schemas.SigningKeyConfigurationResourceName)
}

func (r *signingKeyConfigurationResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schemas.SigningKeyConfigurationSchema{}.GetResourceSchema()
}

func (r *signingKeyConfigurationResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.Config = ResourceConfiguration(req, resp)
}

func (r *signingKeyConfigurationResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	if req.ID != schemas.SigningKeyConfigurationID {
		resp.Diagnostics.AddError("unexpected ID for signing key configuration",
			fmt.Sprintf("There is only one signing key configuration per Octopus Server, and Octopus addresses it by its route rather than by an ID it allocates. Import it with the ID %q.", schemas.SigningKeyConfigurationID))
		return
	}
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

// ModifyPlan refuses two resources that give the one signing key
// configuration different settings, before anything is written. The two
// resources would otherwise undo each other in every apply, without an
// error: Octopus replaces the whole configuration with every write.
func (r *signingKeyConfigurationResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() || r.Config == nil {
		return
	}

	var configured schemas.SigningKeyConfigurationResourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &configured)...)
	if resp.Diagnostics.HasError() {
		return
	}

	claim := func(name, value string) {
		claimed, found := r.Config.signingKeyConfigurationClaims.LoadOrStore(name, value)
		if found && claimed.(string) != value {
			resp.Diagnostics.AddError("conflicting signing key configuration settings",
				fmt.Sprintf("another resource gives %s a different value. There is only one signing key configuration per Octopus Server, so let one resource manage it", name))
		}
	}
	if !configured.ExpireAfterDays.IsNull() && !configured.ExpireAfterDays.IsUnknown() {
		claim("expire_after_days", fmt.Sprintf("%d", configured.ExpireAfterDays.ValueInt64()))
	}
	if !configured.RevokeAfterDays.IsNull() && !configured.RevokeAfterDays.IsUnknown() {
		claim("revoke_after_days", fmt.Sprintf("%d", configured.RevokeAfterDays.ValueInt64()))
	}
	if !configured.PublicKeyHostingLocation.IsNull() && !configured.PublicKeyHostingLocation.IsUnknown() {
		claim("public_key_hosting_location", configured.PublicKeyHostingLocation.ValueString())
	}
}

func (r *signingKeyConfigurationResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	util.Create(ctx, schemas.SigningKeyConfigurationResourceDescription)

	var plan schemas.SigningKeyConfigurationResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Octopus requires both day counts with every request it accepts, and
	// reads a request naming no hosting location as the internal one it
	// defaults to, so a configuration naming none of them is written what
	// the instance already holds rather than a value - or a location - of
	// the provider's own.
	if plan.ExpireAfterDays.IsNull() || plan.ExpireAfterDays.IsUnknown() ||
		plan.RevokeAfterDays.IsNull() || plan.RevokeAfterDays.IsUnknown() ||
		plan.PublicKeyHostingLocation.IsNull() || plan.PublicKeyHostingLocation.IsUnknown() {
		held, err := getSigningKeyConfiguration(r.Client)
		if err != nil {
			resp.Diagnostics.AddError("unable to load signing key configuration", err.Error())
			return
		}

		if plan.ExpireAfterDays.IsNull() || plan.ExpireAfterDays.IsUnknown() {
			plan.ExpireAfterDays = types.Int64Value(int64(held.ExpireAfterDays))
		}

		if plan.RevokeAfterDays.IsNull() || plan.RevokeAfterDays.IsUnknown() {
			plan.RevokeAfterDays = types.Int64Value(int64(held.RevokeAfterDays))
		}

		if plan.PublicKeyHostingLocation.IsNull() || plan.PublicKeyHostingLocation.IsUnknown() {
			plan.PublicKeyHostingLocation = types.StringValue(held.PublicKeyHostingLocation)
		}
	}

	configuration, err := modifySigningKeyConfiguration(r.Client, signingKeyConfigurationRequest(&plan))
	if err != nil {
		resp.Diagnostics.AddError("unable to create signing key configuration", err.Error())
		return
	}

	state := plan
	flattenSigningKeyConfiguration(configuration, &state)

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *signingKeyConfigurationResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state schemas.SigningKeyConfigurationResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	configuration, err := getSigningKeyConfiguration(r.Client)
	if err != nil {
		if apiError, ok := err.(*core.APIError); ok && apiError.StatusCode == http.StatusNotFound {
			resp.State.RemoveResource(ctx)
			return
		}

		resp.Diagnostics.AddError("unable to load signing key configuration", err.Error())
		return
	}

	flattenSigningKeyConfiguration(configuration, &state)

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// Update writes the whole configuration, which is what Octopus replaces with
// every request: it holds no way of changing one attribute of the singleton
// without naming the others, so a plan that leaves an attribute out of its own
// configuration carries the value the state already holds for it.
func (r *signingKeyConfigurationResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	util.Update(ctx, schemas.SigningKeyConfigurationResourceDescription)

	var plan schemas.SigningKeyConfigurationResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// An attribute the plan leaves unknown (rather than carrying the
	// state's value) must not be written as 0 or "" — Octopus requires
	// both day counts and would read "" as the internal location.
	if plan.ExpireAfterDays.IsNull() || plan.ExpireAfterDays.IsUnknown() ||
		plan.RevokeAfterDays.IsNull() || plan.RevokeAfterDays.IsUnknown() ||
		plan.PublicKeyHostingLocation.IsNull() || plan.PublicKeyHostingLocation.IsUnknown() {
		var state schemas.SigningKeyConfigurationResourceModel
		resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
		if resp.Diagnostics.HasError() {
			return
		}
		if plan.ExpireAfterDays.IsNull() || plan.ExpireAfterDays.IsUnknown() {
			plan.ExpireAfterDays = state.ExpireAfterDays
		}
		if plan.RevokeAfterDays.IsNull() || plan.RevokeAfterDays.IsUnknown() {
			plan.RevokeAfterDays = state.RevokeAfterDays
		}
		if plan.PublicKeyHostingLocation.IsNull() || plan.PublicKeyHostingLocation.IsUnknown() {
			plan.PublicKeyHostingLocation = state.PublicKeyHostingLocation
		}
	}

	configuration, err := modifySigningKeyConfiguration(r.Client, signingKeyConfigurationRequest(&plan))
	if err != nil {
		resp.Diagnostics.AddError("unable to update signing key configuration", err.Error())
		return
	}

	next := plan
	flattenSigningKeyConfiguration(configuration, &next)

	resp.Diagnostics.Append(resp.State.Set(ctx, &next)...)
}

// Delete leaves the configuration alone, because Octopus offers no way of
// removing it: the instance keeps the rotation policy this resource wrote until
// something else writes it, which is why the policy is reported as held by an
// instance a configuration of this type was destroyed on.
func (r *signingKeyConfigurationResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	util.Delete(ctx, schemas.SigningKeyConfigurationResourceDescription)
}

// signingKeyConfiguration is the SigningKeyConfigurationResource the signing key
// configuration endpoints read and write. The resource is a singleton addressed
// by a fixed ID rather than one Octopus allocates, and it is system wide, so
// unlike most Octopus documents it belongs to no space.
//
// Every property is reported and read as a plain value rather than a pointer
// because Octopus answers all three of them whatever the instance holds: the
// configuration is created with its defaults when an instance is installed, so
// unlike the properties of a document that may hold nothing at all, none of them
// is ever reported as null.
type signingKeyConfiguration struct {
	ExpireAfterDays          int    `json:"ExpireAfterDays"`
	RevokeAfterDays          int    `json:"RevokeAfterDays"`
	PublicKeyHostingLocation string `json:"PublicKeyHostingLocation"`
}

func signingKeyConfigurationPath() string {
	return "/api/signingkeyconfiguration"
}

// getSigningKeyConfiguration reads the signing key configuration of the
// instance, which Octopus answers whether or not a signing key has ever been
// rotated on it.
func getSigningKeyConfiguration(client newclient.Client) (*signingKeyConfiguration, error) {
	return newclient.Get[signingKeyConfiguration](client.HttpSession(), signingKeyConfigurationPath())
}

// modifySigningKeyConfiguration writes the configuration, which Octopus
// replaces whole: the two day counts are required of every request and the
// hosting location of a request naming none is read as the internal one.
func modifySigningKeyConfiguration(client newclient.Client, configuration *signingKeyConfiguration) (*signingKeyConfiguration, error) {
	return newclient.Put[signingKeyConfiguration](client.HttpSession(), signingKeyConfigurationPath(), configuration)
}

// signingKeyConfigurationRequest composes the configuration a write makes from
// what the resource holds, which is everything Octopus reports of the singleton,
// so a write always names the day counts Octopus requires and the location a
// request naming none would otherwise settle on as internal.
func signingKeyConfigurationRequest(plan *schemas.SigningKeyConfigurationResourceModel) *signingKeyConfiguration {
	return &signingKeyConfiguration{
		ExpireAfterDays:          int(plan.ExpireAfterDays.ValueInt64()),
		RevokeAfterDays:          int(plan.RevokeAfterDays.ValueInt64()),
		PublicKeyHostingLocation: plan.PublicKeyHostingLocation.ValueString(),
	}
}

// flattenSigningKeyConfiguration copies what Octopus reports into a resource
// model. The configuration holds nothing Octopus is told rather than reports, so
// everything the model holds comes back from the instance.
func flattenSigningKeyConfiguration(configuration *signingKeyConfiguration, model *schemas.SigningKeyConfigurationResourceModel) {
	model.ID = types.StringValue(schemas.SigningKeyConfigurationID)
	model.ExpireAfterDays = types.Int64Value(int64(configuration.ExpireAfterDays))
	model.RevokeAfterDays = types.Int64Value(int64(configuration.RevokeAfterDays))
	model.PublicKeyHostingLocation = types.StringValue(configuration.PublicKeyHostingLocation)
}

// flattenSigningKeyConfigurationDataSource copies what Octopus reports into the
// model of a data source, which holds the same three values a resource does
// because the configuration of the instance reports nothing else.
func flattenSigningKeyConfigurationDataSource(configuration *signingKeyConfiguration) schemas.SigningKeyConfigurationDataSourceModel {
	return schemas.SigningKeyConfigurationDataSourceModel{
		ID:                       types.StringValue(schemas.SigningKeyConfigurationID),
		ExpireAfterDays:          types.Int64Value(int64(configuration.ExpireAfterDays)),
		RevokeAfterDays:          types.Int64Value(int64(configuration.RevokeAfterDays)),
		PublicKeyHostingLocation: types.StringValue(configuration.PublicKeyHostingLocation),
	}
}
