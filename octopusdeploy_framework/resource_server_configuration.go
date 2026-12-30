package octopusdeploy_framework

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/newclient"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type serverConfigurationResource struct {
	*Config
}

var _ resource.Resource = &serverConfigurationResource{}
var _ resource.ResourceWithImportState = &serverConfigurationResource{}

func NewServerConfigurationResource() resource.Resource {
	return &serverConfigurationResource{}
}

func (r *serverConfigurationResource) Metadata(_ context.Context, _ resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = util.GetTypeName(schemas.ServerConfigurationResourceName)
}

func (r *serverConfigurationResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schemas.ServerConfigurationSchema{}.GetResourceSchema()
}

func (r *serverConfigurationResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.Config = ResourceConfiguration(req, resp)
}

func (r *serverConfigurationResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	if req.ID != schemas.ServerConfigurationID {
		resp.Diagnostics.AddError("unexpected ID for server configuration",
			fmt.Sprintf("There is only one server configuration per Octopus Server, and Octopus addresses it by its route rather than by an ID it allocates. Import it with the ID %q.", schemas.ServerConfigurationID))
		return
	}
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

// ModifyPlan refuses two resources that give the one server configuration
// different URIs, before anything is written. The two resources would
// otherwise undo each other in every apply, without an error: Octopus
// replaces the whole configuration with every write. The claim is made on
// the trimmed URI, which is what Octopus stores, so spellings differing
// only in surrounding white space or trailing slashes do not conflict.
func (r *serverConfigurationResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() || r.Config == nil {
		return
	}

	var configured schemas.ServerConfigurationResourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &configured)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if configured.ServerUri.IsNull() || configured.ServerUri.IsUnknown() {
		return
	}
	claimed, found := r.Config.serverConfigurationClaims.LoadOrStore("server_uri", trimServerURI(configured.ServerUri.ValueString()))
	if found && claimed.(string) != trimServerURI(configured.ServerUri.ValueString()) {
		resp.Diagnostics.AddError("conflicting server configuration settings",
			"another resource gives server_uri a different value. There is only one server configuration per Octopus Server, so let one resource manage it")
	}
}

func (r *serverConfigurationResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	util.Create(ctx, schemas.ServerConfigurationResourceDescription)

	var plan schemas.ServerConfigurationResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	request, err := r.serverConfigurationSettingsToWrite(&plan)
	if err != nil {
		resp.Diagnostics.AddError("unable to create server configuration", err.Error())
		return
	}

	configuration, err := modifyServerConfiguration(r.Client, request)
	if err != nil {
		resp.Diagnostics.AddError("unable to create server configuration", err.Error())
		return
	}

	state := plan
	flattenServerConfiguration(configuration, &state)

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *serverConfigurationResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state schemas.ServerConfigurationResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	configuration, err := getServerConfiguration(r.Client)
	if err != nil {
		if apiError, ok := err.(*core.APIError); ok && apiError.StatusCode == http.StatusNotFound {
			resp.State.RemoveResource(ctx)
			return
		}

		resp.Diagnostics.AddError("unable to load server configuration", err.Error())
		return
	}

	flattenServerConfiguration(configuration, &state)

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// Update writes the URI of the instance, which Octopus replaces whole: the
// configuration holds one setting and a request naming none of it is refused
// rather than defaulted, so a plan leaving the setting out of its own
// configuration carries the value the state already holds for it.
func (r *serverConfigurationResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	util.Update(ctx, schemas.ServerConfigurationResourceDescription)

	var plan schemas.ServerConfigurationResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	request, err := r.serverConfigurationSettingsToWrite(&plan)
	if err != nil {
		resp.Diagnostics.AddError("unable to update server configuration", err.Error())
		return
	}

	configuration, err := modifyServerConfiguration(r.Client, request)
	if err != nil {
		resp.Diagnostics.AddError("unable to update server configuration", err.Error())
		return
	}

	next := plan
	flattenServerConfiguration(configuration, &next)

	resp.Diagnostics.Append(resp.State.Set(ctx, &next)...)
}

// Delete leaves the configuration alone, because Octopus offers no way of
// removing it: the instance keeps the URI this resource wrote until something
// else writes it, which is why the URI is reported as held by an instance a
// configuration of this type was destroyed on.
func (r *serverConfigurationResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	util.Delete(ctx, schemas.ServerConfigurationResourceDescription)
}

// serverConfiguration is the ServerConfigurationResource the server
// configuration endpoints read and write. The resource is a singleton addressed
// by the fixed ID of the singleton rather than one Octopus allocates, and it is
// system wide, so unlike most Octopus documents it belongs to no space.
//
// The URI is read as a plain value rather than a pointer because Octopus reports
// an instance holding no URI as the empty string rather than as nothing at all:
// the configuration it stores is created with an empty URI when an instance is
// installed, and reports that empty string back whatever the request that wrote
// the configuration held.
type serverConfiguration struct {
	ID        string `json:"Id"`
	ServerUri string `json:"ServerUri"`
}

func serverConfigurationPath() string {
	return "/api/serverconfiguration"
}

// getServerConfiguration reads the server configuration of the instance, which
// Octopus answers whether or not anything has ever named a URI on it.
func getServerConfiguration(client newclient.Client) (*serverConfiguration, error) {
	return newclient.Get[serverConfiguration](client.HttpSession(), serverConfigurationPath())
}

// modifyServerConfiguration writes the URI of the instance, which Octopus
// replaces whole and answers with the configuration as it now holds it. Octopus
// requires a URI of every request it accepts - an empty one is a URI it accepts,
// which is how the URI of the instance is cleared - and refuses a name it cannot
// read as a URI, which arrives as an error of the request rather than as a
// configuration that says so.
func modifyServerConfiguration(client newclient.Client, configuration *serverConfiguration) (*serverConfiguration, error) {
	return newclient.Put[serverConfiguration](client.HttpSession(), serverConfigurationPath(), configuration)
}

// serverConfigurationRequest composes the configuration a write makes from what
// the resource holds, which is the whole of what Octopus is asked for a URI
// besides the fixed ID it reports of itself, so a write always names the setting
// Octopus requires.
func serverConfigurationRequest(plan *schemas.ServerConfigurationResourceModel) *serverConfiguration {
	return &serverConfiguration{
		ServerUri: plan.ServerUri.ValueString(),
	}
}

// serverConfigurationSettingsToWrite composes the settings a write of the
// configuration makes, reading the instance for any setting the plan holds no
// value for.
//
// Octopus requires the URI with every request it accepts and replaces the whole
// of the configuration with it, so a plan naming nothing is written the whole of
// what the instance already holds rather than the empty string an unset attribute
// settles on, which is what keeps a configuration naming no URI from clearing the
// URI of the instance. A plan normally names everything: the attributes carry the
// settings of the state into the plan when a configuration leaves them out, so the
// instance is only asked when a configuration is created on an instance whose URI
// nothing in the state has ever recorded.
func (r *serverConfigurationResource) serverConfigurationSettingsToWrite(plan *schemas.ServerConfigurationResourceModel) (*serverConfiguration, error) {
	if !plan.ServerUri.IsNull() && !plan.ServerUri.IsUnknown() {
		return serverConfigurationRequest(plan), nil
	}

	held, err := getServerConfiguration(r.Client)
	if err != nil {
		return nil, fmt.Errorf("unable to load server configuration: %w", err)
	}

	plan.ServerUri = types.StringValue(held.ServerUri)

	return serverConfigurationRequest(plan), nil
}

// flattenServerConfiguration copies what Octopus reports into a resource model.
// The ID is taken from the fixed ID of the singleton rather than from what a
// write answered, because Octopus reports that ID whatever it is given, and the
// URI is the one the model already holds where the instance reports that same URI
// trimmed the way Octopus trims what it stores, and the URI of the instance
// wherever it reports something else.
//
// The URI a configuration names is therefore kept as it was named, which is what
// stops a URI written with a trailing slash - how a URI is written as often as
// not - from being reported as a change to make every time the configuration is
// planned: Octopus holds the trimmed URI and the model holds what was configured,
// and the two are the same URI.
func flattenServerConfiguration(configuration *serverConfiguration, model *schemas.ServerConfigurationResourceModel) {
	model.ID = types.StringValue(schemas.ServerConfigurationID)
	model.ServerUri = types.StringValue(resolvedServerUri(model.ServerUri, configuration.ServerUri))
}

// resolvedServerUri answers which of the URI a plan or a state holds and the URI
// the instance reports is the one to report back, which is the one already held
// wherever the instance reports that same URI trimmed of surrounding whitespace
// and of any trailing slash. A held value of nothing at all, and one still to be
// settled on, are both answered with the URI of the instance.
func resolvedServerUri(held types.String, reported string) string {
	if held.IsNull() || held.IsUnknown() {
		return reported
	}

	if serverURIsAgree(held.ValueString(), reported) {
		return held.ValueString()
	}

	return reported
}

// serverURIsAgree asks whether two names are the same URI once Octopus has
// trimmed them, which is the only way of comparing a URI as it is configured with
// a URI as the instance stores it.
func serverURIsAgree(named string, held string) bool {
	return trimServerURI(named) == trimServerURI(held)
}

// trimServerURI trims a URI the way Octopus trims the URI it is asked to hold for
// the server configuration, which is what leaves a name of only whitespace
// settling on nothing at all.
func trimServerURI(serverURI string) string {
	return strings.TrimRight(strings.TrimSpace(serverURI), "/")
}

// flattenServerConfigurationDataSource copies what Octopus reports into the model
// of a data source, which holds the same setting a resource does because the
// configuration of the instance reports nothing else.
func flattenServerConfigurationDataSource(configuration *serverConfiguration) schemas.ServerConfigurationDataSourceModel {
	return schemas.ServerConfigurationDataSourceModel{
		ID:        types.StringValue(schemas.ServerConfigurationID),
		ServerUri: types.StringValue(configuration.ServerUri),
	}
}
