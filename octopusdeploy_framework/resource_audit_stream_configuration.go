package octopusdeploy_framework

import (
	"context"
	"net/http"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/newclient"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type auditStreamConfigurationResource struct {
	*Config
}

var _ resource.Resource = &auditStreamConfigurationResource{}
var _ resource.ResourceWithConfigValidators = &auditStreamConfigurationResource{}
var _ resource.ResourceWithImportState = &auditStreamConfigurationResource{}

func NewAuditStreamConfigurationResource() resource.Resource {
	return &auditStreamConfigurationResource{}
}

func (r *auditStreamConfigurationResource) Metadata(_ context.Context, _ resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = util.GetTypeName(schemas.AuditStreamConfigurationResourceName)
}

func (r *auditStreamConfigurationResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schemas.AuditStreamConfigurationSchema{}.GetResourceSchema()
}

func (r *auditStreamConfigurationResource) ConfigValidators(_ context.Context) []resource.ConfigValidator {
	return schemas.AuditStreamConfigurationSchema{}.GetResourceConfigValidators()
}

func (r *auditStreamConfigurationResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.Config = ResourceConfiguration(req, resp)
}

func (r *auditStreamConfigurationResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

func (r *auditStreamConfigurationResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	util.Create(ctx, schemas.AuditStreamConfigurationResourceDescription)

	var plan schemas.AuditStreamConfigurationResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	configuration, err := modifyAuditStreamConfiguration(r.Client, auditStreamConfigurationRequest(&plan))
	if err != nil {
		resp.Diagnostics.AddError("unable to create audit stream configuration", err.Error())
		return
	}

	// The plan is the state this resource keeps, because it holds the only
	// copies of the credentials Octopus never reports.
	state := plan
	flattenAuditStreamConfiguration(configuration, &state)

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *auditStreamConfigurationResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state schemas.AuditStreamConfigurationResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	configuration, err := getAuditStreamConfiguration(r.Client)
	if err != nil {
		if apiError, ok := err.(*core.APIError); ok && apiError.StatusCode == http.StatusNotFound {
			resp.State.RemoveResource(ctx)
			return
		}

		resp.Diagnostics.AddError("unable to load audit stream configuration", err.Error())
		return
	}

	// Octopus keeps the singleton document whether or not a destination is
	// configured for it, so a configuration without one is one that has been
	// cleared - in the user interface, or by another resource - rather than one
	// to manage.
	if configuration.Stream == nil {
		resp.State.RemoveResource(ctx)
		return
	}

	flattenAuditStreamConfiguration(configuration, &state)

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// Update writes the whole configuration, because Octopus replaces every property
// of it rather than the ones the request happens to carry.
func (r *auditStreamConfigurationResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	util.Update(ctx, schemas.AuditStreamConfigurationResourceDescription)

	var plan schemas.AuditStreamConfigurationResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	configuration, err := modifyAuditStreamConfiguration(r.Client, auditStreamConfigurationRequest(&plan))
	if err != nil {
		resp.Diagnostics.AddError("unable to update audit stream configuration", err.Error())
		return
	}

	state := plan
	flattenAuditStreamConfiguration(configuration, &state)

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// Delete clears the destination of the configuration, which is the only thing
// Octopus offers for it: the singleton document itself cannot be removed.
func (r *auditStreamConfigurationResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	util.Delete(ctx, schemas.AuditStreamConfigurationResourceDescription)

	if err := clearAuditStreamConfiguration(r.Client); err != nil {
		if apiError, ok := err.(*core.APIError); ok && apiError.StatusCode == http.StatusNotFound {
			return
		}

		resp.Diagnostics.AddError("unable to clear the audit stream configuration", err.Error())
	}
}

// auditStreamConfiguration is the AuditStreamConfigurationResource the audit
// stream endpoints read and write. The resource is a singleton addressed by a
// fixed ID rather than one Octopus allocates, and it is system wide, so unlike
// most Octopus documents it belongs to no space.
type auditStreamConfiguration struct {
	// Stream is the destination of the configuration. Octopus reads a request
	// that names none as an instruction to hold no destination at all.
	Stream      *auditStreamTarget `json:"StreamConfigurationResource"`
	Active      bool               `json:"Active"`
	Description *string            `json:"Description"`
}

// auditStreamTarget carries the properties of each of the three destinations
// Octopus deserialises the stream of a configuration into. Octopus recognises
// the destination a request asks for by the first of these properties it finds,
// so a request names only the properties of the one it asks for, and an answer
// names only the properties of the one the instance holds.
type auditStreamTarget struct {
	SumoLogicEndpoint *auditStreamSecret `json:"SumoLogicEndpoint,omitempty"`

	OpenTelemetryEndpoint *string            `json:"OpenTelemetryEndpoint,omitempty"`
	OpenTelemetryProtocol *string            `json:"OpenTelemetryProtocol,omitempty"`
	OpenTelemetryHeaders  map[string]string  `json:"OpenTelemetryHeaders,omitempty"`
	OpenTelemetrySecret   *auditStreamSecret `json:"OpenTelemetrySecret,omitempty"`

	SplunkEndpoint            *string            `json:"SplunkEndpoint,omitempty"`
	SplunkEventCollectorToken *auditStreamSecret `json:"SplunkEventCollectorToken,omitempty"`
}

// auditStreamSecret is the SensitiveValue Octopus reads and reports the
// credentials of a destination in. It never reports a credential it holds, only
// whether one is stored, and it reads a NewValue of its own as the credential to
// store and an absent one as an instruction to leave the stored one alone.
type auditStreamSecret struct {
	HasValue bool    `json:"HasValue"`
	NewValue *string `json:"NewValue,omitempty"`
}

func auditStreamConfigurationPath() string {
	return "/api/audit-stream"
}

// getAuditStreamConfiguration reads the audit stream configuration of the
// instance, which Octopus answers whether or not a destination is configured for
// it.
func getAuditStreamConfiguration(client newclient.Client) (*auditStreamConfiguration, error) {
	return newclient.Get[auditStreamConfiguration](client.HttpSession(), auditStreamConfigurationPath())
}

// modifyAuditStreamConfiguration writes a whole configuration. Octopus replaces
// every property of the configuration with the ones the request carries, so a
// property that is left out of the request is cleared, except for the
// credentials of the destination it already holds, which it keeps when a request
// names no new ones.
func modifyAuditStreamConfiguration(client newclient.Client, configuration *auditStreamConfiguration) (*auditStreamConfiguration, error) {
	return newclient.Put[auditStreamConfiguration](client.HttpSession(), auditStreamConfigurationPath(), configuration)
}

// clearAuditStreamConfiguration removes the destination of the configuration,
// which is what Octopus does when a request names none. The configuration itself
// stays, without a destination and switched off.
func clearAuditStreamConfiguration(client newclient.Client) error {
	_, err := modifyAuditStreamConfiguration(client, &auditStreamConfiguration{})
	return err
}

// auditStreamConfigurationRequest composes the whole configuration a resource
// asks for, naming the properties of one destination alone because that is how
// Octopus tells the three apart.
func auditStreamConfigurationRequest(model *schemas.AuditStreamConfigurationResourceModel) *auditStreamConfiguration {
	configuration := &auditStreamConfiguration{
		Active:      model.Active.ValueBool(),
		Description: auditStreamStringValue(model.Description),
	}

	switch {
	case model.OpenTelemetry != nil:
		configuration.Stream = openTelemetryStreamRequest(model.OpenTelemetry)
	case model.Splunk != nil:
		configuration.Stream = splunkStreamRequest(model.Splunk)
	case model.SumoLogic != nil:
		configuration.Stream = sumoLogicStreamRequest(model.SumoLogic)
	}

	return configuration
}

func openTelemetryStreamRequest(stream *schemas.OpenTelemetryStreamResourceModel) *auditStreamTarget {
	target := &auditStreamTarget{
		OpenTelemetryEndpoint: auditStreamStringValue(stream.Endpoint),
		OpenTelemetryProtocol: auditStreamStringValue(stream.Protocol),
	}

	if !stream.Headers.IsNull() && !stream.Headers.IsUnknown() {
		headers := map[string]string{}
		for name, value := range stream.Headers.Elements() {
			if header, ok := value.(types.String); ok {
				headers[name] = header.ValueString()
			}
		}
		target.OpenTelemetryHeaders = headers
	}

	// A secret that is not named is sent as no secret at all, which is how
	// Octopus is told to clear the one it holds.
	if !auditStreamValueIsBlank(stream.Secret) {
		secret := stream.Secret.ValueString()
		target.OpenTelemetrySecret = &auditStreamSecret{HasValue: true, NewValue: &secret}
	}

	return target
}

func splunkStreamRequest(stream *schemas.SplunkStreamResourceModel) *auditStreamTarget {
	// The token is always named, as the token asked for when there is one and as
	// no token when there is not: a request that names a Splunk endpoint but
	// leaves the token property out fails inside Octopus with "Object reference
	// not set to an instance of an object.", because its audit stream converter
	// dereferences the missing JObject before the configuration is built.
	target := &auditStreamTarget{
		SplunkEndpoint:            auditStreamStringValue(stream.Endpoint),
		SplunkEventCollectorToken: &auditStreamSecret{},
	}

	// Octopus keeps the token of a destination it already holds whenever a
	// request names no new one, and offers no way of clearing it.
	if !auditStreamValueIsBlank(stream.EventCollectorToken) {
		token := stream.EventCollectorToken.ValueString()
		target.SplunkEventCollectorToken = &auditStreamSecret{HasValue: true, NewValue: &token}
	}

	return target
}

func sumoLogicStreamRequest(stream *schemas.SumoLogicStreamResourceModel) *auditStreamTarget {
	// The endpoint property is always named. A request that leaves it out is a
	// destination Octopus cannot recognise ("Unable to parse audit stream
	// configuration"), and one that names it without a new value while Octopus
	// holds no Sumo Logic destination yet fails inside Octopus with "Object
	// reference not set to an instance of an object." A destination Octopus
	// already holds keeps its stored URL across such a write, which is the most a
	// configuration this resource imported can offer - it can never see the URL.
	target := &auditStreamTarget{
		SumoLogicEndpoint: &auditStreamSecret{},
	}

	// Octopus holds the URL of a Sumo Logic source as a credential, and reads a
	// request that names no new one as the URL it already holds.
	if !auditStreamValueIsBlank(stream.Endpoint) {
		endpoint := stream.Endpoint.ValueString()
		target.SumoLogicEndpoint = &auditStreamSecret{HasValue: true, NewValue: &endpoint}
	}

	return target
}

// flattenAuditStreamConfiguration copies what Octopus reports into a resource
// model. The credentials it never reports are taken from the model it was given,
// which is the plan that asked for the configuration or the state that already
// held it.
func flattenAuditStreamConfiguration(configuration *auditStreamConfiguration, model *schemas.AuditStreamConfigurationResourceModel) {
	var previousOpenTelemetry *schemas.OpenTelemetryStreamResourceModel
	var previousSplunk *schemas.SplunkStreamResourceModel
	var previousSumoLogic *schemas.SumoLogicStreamResourceModel

	if model != nil {
		previousOpenTelemetry = model.OpenTelemetry
		previousSplunk = model.Splunk
		previousSumoLogic = model.SumoLogic
	}

	model.ID = types.StringValue(schemas.AuditStreamConfigurationID)
	model.Active = types.BoolValue(configuration.Active)
	model.Description = auditStreamStringValueFromAPI(configuration.Description)

	// The destination Octopus reports replaces the one the model held, because a
	// configuration switched over in the user interface is a different
	// configuration as far as this resource is concerned.
	model.OpenTelemetry = nil
	model.Splunk = nil
	model.SumoLogic = nil

	if configuration.Stream == nil {
		return
	}

	switch {
	case configuration.Stream.OpenTelemetryEndpoint != nil:
		openTelemetry := &schemas.OpenTelemetryStreamResourceModel{
			Endpoint: types.StringValue(*configuration.Stream.OpenTelemetryEndpoint),
			Protocol: auditStreamStringValueFromAPI(configuration.Stream.OpenTelemetryProtocol),
			Headers:  auditStreamHeadersFromAPI(configuration.Stream.OpenTelemetryHeaders),
			Secret:   types.StringNull(),
		}

		// Octopus reports whether a secret is stored, so a configuration that
		// stores none has nothing to keep, and one that stores one keeps the
		// only copy of it this resource has.
		if configuration.Stream.OpenTelemetrySecret != nil && configuration.Stream.OpenTelemetrySecret.HasValue &&
			previousOpenTelemetry != nil && !auditStreamValueIsBlank(previousOpenTelemetry.Secret) {
			openTelemetry.Secret = previousOpenTelemetry.Secret
		}

		model.OpenTelemetry = openTelemetry

	case configuration.Stream.SplunkEndpoint != nil:
		splunk := &schemas.SplunkStreamResourceModel{
			Endpoint:            types.StringValue(*configuration.Stream.SplunkEndpoint),
			EventCollectorToken: types.StringNull(),
		}

		// Octopus reports the token of a Splunk destination as stored whether or
		// not it is, and cannot be told to drop one, so the token this resource
		// holds is the token it asks Octopus to hold.
		if previousSplunk != nil && !auditStreamValueIsBlank(previousSplunk.EventCollectorToken) {
			splunk.EventCollectorToken = previousSplunk.EventCollectorToken
		}

		model.Splunk = splunk

	case configuration.Stream.SumoLogicEndpoint != nil:
		sumoLogic := &schemas.SumoLogicStreamResourceModel{
			Endpoint: types.StringNull(),
		}

		if previousSumoLogic != nil && !auditStreamValueIsBlank(previousSumoLogic.Endpoint) {
			sumoLogic.Endpoint = previousSumoLogic.Endpoint
		}

		model.SumoLogic = sumoLogic
	}
}

// auditStreamStringValue reads a configured string, answering nil for the null
// and unknown values that have no counterpart in the API.
func auditStreamStringValue(value types.String) *string {
	if value.IsNull() || value.IsUnknown() {
		return nil
	}

	result := value.ValueString()
	return &result
}

// auditStreamStringValueFromAPI reads a string Octopus reported, answering null
// for the nil it reports for a property that holds nothing.
func auditStreamStringValueFromAPI(value *string) types.String {
	if value == nil {
		return types.StringNull()
	}

	return types.StringValue(*value)
}

// auditStreamHeadersFromAPI reads the headers of an OpenTelemetry destination.
// Octopus reports a destination with no header as an empty set of them, which is
// the same thing to this resource as no headers at all.
func auditStreamHeadersFromAPI(headers map[string]string) types.Map {
	if len(headers) == 0 {
		return types.MapNull(types.StringType)
	}

	elements := map[string]attr.Value{}
	for name, value := range headers {
		elements[name] = types.StringValue(value)
	}

	return types.MapValueMust(types.StringType, elements)
}

// auditStreamValueIsBlank answers whether a configured credential carries nothing
// to send, which the null and unknown values of an attribute left out both do.
func auditStreamValueIsBlank(value types.String) bool {
	return value.IsNull() || value.IsUnknown() || value.ValueString() == ""
}
