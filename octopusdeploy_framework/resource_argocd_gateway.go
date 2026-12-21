package octopusdeploy_framework

import (
	"context"
	"fmt"
	"math"
	"net/http"
	"strings"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/newclient"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal/errors"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type argoCDGatewayResource struct {
	*Config
}

var _ resource.Resource = &argoCDGatewayResource{}
var _ resource.ResourceWithImportState = &argoCDGatewayResource{}

func NewArgoCDGatewayResource() resource.Resource {
	return &argoCDGatewayResource{}
}

func (r *argoCDGatewayResource) Metadata(_ context.Context, _ resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = util.GetTypeName(schemas.ArgoCDGatewayResourceName)
}

func (r *argoCDGatewayResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schemas.ArgoCDGatewaySchema{}.GetResourceSchema()
}

func (r *argoCDGatewayResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.Config = ResourceConfiguration(req, resp)
}

func (r *argoCDGatewayResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

func (r *argoCDGatewayResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	util.Create(ctx, schemas.ArgoCDGatewayResourceDescription)

	var plan schemas.ArgoCDGatewayResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	spaceID := resolveArgoCDGatewaySpaceID(r.Client, plan.SpaceID)
	request := expandArgoCDGatewayRegistration(&plan)

	// Registering a client ID that the space already uses silently retires the
	// gateway that holds it - Octopus deletes that document and allocates a new
	// one - which would leave another resource pointing at a gateway that no
	// longer exists. The space is searched first so that the author learns which
	// gateway is in the way.
	gateway, err := findArgoCDGatewayByClientID(r.Client, spaceID, request.ClientID)
	if err != nil {
		resp.Diagnostics.AddError("unable to create Argo CD gateway", err.Error())
		return
	}

	if gateway != nil {
		resp.Diagnostics.AddError("unable to create Argo CD gateway", fmt.Sprintf("the client ID '%s' already registers the Argo CD gateway '%s' (%s) in space %s; import that gateway or choose a different client ID", request.ClientID, gateway.Name, gateway.ID, spaceID))
		return
	}

	registration, err := registerArgoCDGateway(r.Client, spaceID, request)
	if err != nil {
		resp.Diagnostics.AddError("unable to create Argo CD gateway", err.Error())
		return
	}

	var state schemas.ArgoCDGatewayResourceModel
	flattenArgoCDGateway(registration.Resource, &state, &resp.Diagnostics)
	state.PreserveAuthenticationToken = plan.PreserveAuthenticationToken

	// The token and the thumbprint are handed out by the registration endpoint
	// only; Octopus never returns them again.
	if registration.AuthenticationToken != "" {
		state.AuthenticationToken = types.StringValue(registration.AuthenticationToken)
	}

	if registration.CertificateThumbprint != "" {
		state.CertificateThumbprint = types.StringValue(registration.CertificateThumbprint)
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *argoCDGatewayResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state schemas.ArgoCDGatewayResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	gateway, err := getArgoCDGateway(r.Client, resolveArgoCDGatewaySpaceID(r.Client, state.SpaceID), state.GetID())
	if err != nil {
		if err := errors.ProcessApiErrorV2(ctx, resp, state, err, schemas.ArgoCDGatewayResourceDescription); err != nil {
			resp.Diagnostics.AddError("unable to load Argo CD gateway", err.Error())
		}
		return
	}

	// The read starts from the stored state rather than an empty model so that
	// the authentication token and the certificate thumbprint survive every
	// refresh; the read endpoint does not answer with either of them.
	flattenArgoCDGateway(gateway, &state, &resp.Diagnostics)

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *argoCDGatewayResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	util.Update(ctx, schemas.ArgoCDGatewayResourceDescription)

	var plan schemas.ArgoCDGatewayResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	var state schemas.ArgoCDGatewayResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	request := expandArgoCDGatewayUpdate(&plan)

	if _, err := updateArgoCDGateway(r.Client, resolveArgoCDGatewaySpaceID(r.Client, plan.SpaceID), plan.GetID(), request); err != nil {
		resp.Diagnostics.AddError("unable to update Argo CD gateway", err.Error())
		return
	}

	// The gateway is read back rather than taken from the modify response, which
	// answers with the environment IDs in an order of its own making.
	gateway, err := getArgoCDGateway(r.Client, resolveArgoCDGatewaySpaceID(r.Client, plan.SpaceID), plan.GetID())
	if err != nil {
		resp.Diagnostics.AddError("unable to update Argo CD gateway", err.Error())
		return
	}

	flattenArgoCDGateway(gateway, &state, &resp.Diagnostics)
	state.PreserveAuthenticationToken = plan.PreserveAuthenticationToken

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *argoCDGatewayResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	util.Delete(ctx, schemas.ArgoCDGatewayResourceDescription)

	var state schemas.ArgoCDGatewayResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := deleteArgoCDGateway(r.Client, resolveArgoCDGatewaySpaceID(r.Client, state.SpaceID), state.GetID()); err != nil {
		if apiError, ok := err.(*core.APIError); ok && apiError.StatusCode == http.StatusNotFound {
			return
		}

		resp.Diagnostics.AddError("unable to delete Argo CD gateway", err.Error())
	}
}

// argoCDGatewayInstallDetails is the InstallDetails property of a gateway, which
// Octopus populates the first time the gateway installation reports in.
type argoCDGatewayInstallDetails struct {
	GatewayVersion      string  `json:"GatewayVersion"`
	HelmChartVersion    string  `json:"HelmChartVersion"`
	HelmReleaseName     string  `json:"HelmReleaseName"`
	KubernetesNamespace string  `json:"KubernetesNamespace"`
	ArgoCDVersion       *string `json:"ArgoCDVersion"`
}

// argoCDGateway is the ArgoCDGatewayResource returned by the gateway endpoints.
// HealthStatus is answered as a string, and every health property is maintained
// by Octopus rather than by a client.
type argoCDGateway struct {
	ID                      string                       `json:"Id"`
	SpaceID                 string                       `json:"SpaceId"`
	Name                    string                       `json:"Name"`
	ClientID                string                       `json:"ClientId"`
	HealthStatus            string                       `json:"HealthStatus"`
	HealthLastChecked       *string                      `json:"HealthLastChecked"`
	HealthCheckServerTaskID *string                      `json:"HealthCheckServerTaskId"`
	WebUIURI                *string                      `json:"WebUIUri"`
	InstallDetails          *argoCDGatewayInstallDetails `json:"InstallDetails"`
	EnvironmentIDs          []string                     `json:"EnvironmentIds"`
	TenantIDs               []string                     `json:"TenantIds"`
}

// argoCDGatewayRegistrationRequest is the body the register endpoint accepts.
// The space comes from the URL, so it is not sent.
type argoCDGatewayRegistrationRequest struct {
	Name                        string   `json:"Name"`
	ClientID                    string   `json:"ClientId"`
	Environments                []string `json:"Environments"`
	WebUIURI                    *string  `json:"WebUIUri"`
	Tenants                     []string `json:"Tenants"`
	PreserveAuthenticationToken *bool    `json:"PreserveAuthenticationToken"`
}

// argoCDGatewayUpdateRequest is the body the modify endpoint accepts. Octopus
// exposes no way to move a gateway to another client ID or to change the tenants
// it is scoped to, so neither is sent here.
type argoCDGatewayUpdateRequest struct {
	Name           string   `json:"Name"`
	EnvironmentIDs []string `json:"EnvironmentIds"`
	WebUIURI       *string  `json:"WebUIUri"`
}

// argoCDGatewayResponse is the envelope the read and modify endpoints answer
// with.
type argoCDGatewayResponse struct {
	Resource *argoCDGateway `json:"Resource"`
}

// argoCDGatewayRegistrationResponse is what the register endpoint answers with.
// The token is the credential the gateway installation authenticates with and is
// answered once only; the thumbprint verifies the Octopus server to the gateway.
type argoCDGatewayRegistrationResponse struct {
	Resource              *argoCDGateway `json:"Resource"`
	AuthenticationToken   string         `json:"AuthenticationToken"`
	CertificateThumbprint string         `json:"CertificateThumbprint"`
}

// argoCDGatewaySummary is one entry of the list endpoint, which answers with a
// summary rather than the gateway itself - it carries the number of Argo CD
// applications Octopus has seen, but neither the client ID nor the install
// details.
type argoCDGatewaySummary struct {
	ID               string   `json:"Id"`
	SpaceID          string   `json:"SpaceId"`
	Name             string   `json:"Name"`
	EnvironmentIDs   []string `json:"EnvironmentIds"`
	TenantIDs        []string `json:"TenantIds"`
	ApplicationCount int64    `json:"ApplicationCount"`
	HealthStatus     string   `json:"HealthStatus"`
	WebUIURI         *string  `json:"WebUIUri"`
}

// argoCDGatewaySummaryList is the envelope of the list endpoint. TotalCount
// ignores every filter, so a caller that filters has to count the resources it
// was given.
type argoCDGatewaySummaryList struct {
	Resources     []*argoCDGatewaySummary `json:"Resources"`
	TotalCount    int                     `json:"TotalCount"`
	FilteredCount *int                    `json:"FilteredCount"`
}

// resolveArgoCDGatewaySpaceID falls back to the space the provider client is
// bound to, which Octopus resolves to the default space when the provider has no
// space configured.
func resolveArgoCDGatewaySpaceID(client newclient.Client, spaceID types.String) string {
	if !spaceID.IsNull() && !spaceID.IsUnknown() && spaceID.ValueString() != "" {
		return spaceID.ValueString()
	}

	return client.GetSpaceID()
}

func argoCDGatewaysPath(spaceID string) string {
	return fmt.Sprintf("/api/%s/argocdgateways", spaceID)
}

func argoCDGatewayPath(spaceID string, id string) string {
	return fmt.Sprintf("%s/%s", argoCDGatewaysPath(spaceID), id)
}

// argoCDGatewaySummariesPath addresses the list endpoint, which lives under a
// different name to the gateways it lists because it answers with instances of
// Argo CD rather than with the gateway documents themselves.
func argoCDGatewaySummariesPath(spaceID string) string {
	return fmt.Sprintf("/api/%s/argocdinstances/summaries?skip=0&take=%d", spaceID, math.MaxInt32)
}

func registerArgoCDGateway(client newclient.Client, spaceID string, request *argoCDGatewayRegistrationRequest) (*argoCDGatewayRegistrationResponse, error) {
	return newclient.Post[argoCDGatewayRegistrationResponse](client.HttpSession(), argoCDGatewaysPath(spaceID), request)
}

func getArgoCDGateway(client newclient.Client, spaceID string, id string) (*argoCDGateway, error) {
	response, err := newclient.Get[argoCDGatewayResponse](client.HttpSession(), argoCDGatewayPath(spaceID, id))
	if err != nil {
		return nil, err
	}

	return response.Resource, nil
}

func updateArgoCDGateway(client newclient.Client, spaceID string, id string, request *argoCDGatewayUpdateRequest) (*argoCDGateway, error) {
	response, err := newclient.Post[argoCDGatewayResponse](client.HttpSession(), argoCDGatewayPath(spaceID, id), request)
	if err != nil {
		return nil, err
	}

	return response.Resource, nil
}

func deleteArgoCDGateway(client newclient.Client, spaceID string, id string) error {
	return newclient.Delete(client.HttpSession(), argoCDGatewayPath(spaceID, id))
}

// listArgoCDGatewaySummaries reads every gateway of a space. The endpoint has no
// ids filter, applies its name filter case-sensitively, and counts its results
// before filtering them, so callers read the whole list and narrow it locally.
func listArgoCDGatewaySummaries(client newclient.Client, spaceID string) ([]*argoCDGatewaySummary, error) {
	response, err := newclient.Get[argoCDGatewaySummaryList](client.HttpSession(), argoCDGatewaySummariesPath(spaceID))
	if err != nil {
		return nil, err
	}

	return response.Resources, nil
}

// findArgoCDGatewayByClientID answers with the gateway of a space that registers
// a client ID, or with nil when none does. The summaries carry no client ID, so
// each gateway has to be read to compare it; a space holds a handful of
// gateways, and this only runs while one is being created.
func findArgoCDGatewayByClientID(client newclient.Client, spaceID string, clientID string) (*argoCDGateway, error) {
	summaries, err := listArgoCDGatewaySummaries(client, spaceID)
	if err != nil {
		return nil, err
	}

	for _, summary := range summaries {
		gateway, err := getArgoCDGateway(client, spaceID, summary.ID)
		if err != nil {
			if apiError, ok := err.(*core.APIError); ok && apiError.StatusCode == http.StatusNotFound {
				continue
			}

			return nil, err
		}

		if strings.EqualFold(gateway.ClientID, clientID) {
			return gateway, nil
		}
	}

	return nil, nil
}

func expandArgoCDGatewayRegistration(model *schemas.ArgoCDGatewayResourceModel) *argoCDGatewayRegistrationRequest {
	return &argoCDGatewayRegistrationRequest{
		Name:                        model.Name.ValueString(),
		ClientID:                    model.ClientID.ValueString(),
		Environments:                expandArgoCDGatewayStringSet(model.EnvironmentIDs),
		WebUIURI:                    optionalArgoCDGatewayString(model.WebUIURI),
		Tenants:                     expandArgoCDGatewayStringSet(model.TenantIDs),
		PreserveAuthenticationToken: optionalArgoCDGatewayBool(model.PreserveAuthenticationToken),
	}
}

func expandArgoCDGatewayUpdate(model *schemas.ArgoCDGatewayResourceModel) *argoCDGatewayUpdateRequest {
	return &argoCDGatewayUpdateRequest{
		Name:           model.Name.ValueString(),
		EnvironmentIDs: expandArgoCDGatewayStringSet(model.EnvironmentIDs),
		WebUIURI:       optionalArgoCDGatewayString(model.WebUIURI),
	}
}

// expandArgoCDGatewayStringSet answers a scope that has no entries as an empty
// list rather than as null. Octopus reads a null scope as a missing one, and the
// endpoints that take these scopes replace what a gateway holds with what they are
// sent.
func expandArgoCDGatewayStringSet(set types.Set) []string {
	if set.IsNull() || set.IsUnknown() {
		return []string{}
	}

	if values := util.ExpandStringSet(set); values != nil {
		return values
	}

	return []string{}
}

// optionalArgoCDGatewayString sends an unset attribute to Octopus as a null
// rather than as an empty value, which is what clears a property an author
// removes from their configuration.
func optionalArgoCDGatewayString(value types.String) *string {
	if value.IsNull() || value.IsUnknown() {
		return nil
	}

	result := value.ValueString()
	return &result
}

// optionalArgoCDGatewayBool leaves preserve_authentication_token unsent when the
// author did not set it, which makes Octopus regenerate the token - the behaviour
// the endpoint itself defaults to.
func optionalArgoCDGatewayBool(value types.Bool) *bool {
	if value.IsNull() || value.IsUnknown() {
		return nil
	}

	result := value.ValueBool()
	return &result
}

// argoCDGatewayStringOrNull reads a nullable property of a gateway.
func argoCDGatewayStringOrNull(value *string) types.String {
	if value == nil {
		return types.StringNull()
	}

	return types.StringValue(*value)
}

// flattenArgoCDGatewayInstallDetails copies the versions Octopus recorded when
// the gateway installation reported in. A gateway that has never connected has
// no install details at all.
func flattenArgoCDGatewayInstallDetails(details *argoCDGatewayInstallDetails, diags *diag.Diagnostics) types.Object {
	objectType := types.ObjectType{AttrTypes: schemas.ArgoCDGatewayInstallDetailsObjectType()}

	if details == nil {
		return types.ObjectNull(objectType.AttrTypes)
	}

	value, valueDiags := types.ObjectValue(schemas.ArgoCDGatewayInstallDetailsObjectType(), map[string]attr.Value{
		"argocd_version":       argoCDGatewayStringOrNull(details.ArgoCDVersion),
		"gateway_version":      types.StringValue(details.GatewayVersion),
		"helm_chart_version":   types.StringValue(details.HelmChartVersion),
		"helm_release_name":    types.StringValue(details.HelmReleaseName),
		"kubernetes_namespace": types.StringValue(details.KubernetesNamespace),
	})
	diags.Append(valueDiags...)

	return value
}

// flattenArgoCDGatewayStringSet writes a scope of a gateway as a set, empty rather
// than null when the gateway holds none. Octopus answers an empty scope as an empty
// collection, and a null attribute would leave an author with a scope their
// configuration does not describe.
func flattenArgoCDGatewayStringSet(values []string) types.Set {
	elements := make([]attr.Value, 0, len(values))
	for _, value := range values {
		elements = append(elements, types.StringValue(value))
	}

	return types.SetValueMust(types.StringType, elements)
}

// flattenArgoCDGateway copies a gateway read from the API into a Terraform
// model. The model is not reset first, because the authentication token and the
// certificate thumbprint are only ever answered by the registration endpoint and
// have to survive every other operation.
func flattenArgoCDGateway(gateway *argoCDGateway, model *schemas.ArgoCDGatewayResourceModel, diags *diag.Diagnostics) {
	if gateway == nil {
		diags.AddError("unable to read Argo CD gateway", "Octopus answered without a gateway")
		return
	}

	model.ID = types.StringValue(gateway.ID)
	model.SpaceID = types.StringValue(gateway.SpaceID)
	model.Name = types.StringValue(gateway.Name)
	model.ClientID = types.StringValue(gateway.ClientID)
	model.HealthStatus = types.StringValue(gateway.HealthStatus)
	model.HealthLastChecked = argoCDGatewayStringOrNull(gateway.HealthLastChecked)
	model.HealthCheckServerTaskID = argoCDGatewayStringOrNull(gateway.HealthCheckServerTaskID)
	model.WebUIURI = argoCDGatewayStringOrNull(gateway.WebUIURI)
	model.InstallDetails = flattenArgoCDGatewayInstallDetails(gateway.InstallDetails, diags)
	// Octopus keeps both scopes in a set and answers them in an order of its own, so
	// they are held as sets: the order an author writes them in is not part of the
	// value, which leaves nothing for an apply to disagree with its plan over.
	model.EnvironmentIDs = flattenArgoCDGatewayStringSet(gateway.EnvironmentIDs)
	model.TenantIDs = flattenArgoCDGatewayStringSet(gateway.TenantIDs)
}

func flattenArgoCDGatewayForDataSource(summary *argoCDGatewaySummary, gateway *argoCDGateway, diags *diag.Diagnostics) attr.Value {
	environmentIDs := summary.EnvironmentIDs
	tenantIDs := summary.TenantIDs
	healthStatus := summary.HealthStatus
	healthLastChecked := types.StringNull()
	healthCheckServerTaskID := types.StringNull()
	clientID := types.StringNull()
	webUIURI := summary.WebUIURI
	installDetails := types.ObjectNull(schemas.ArgoCDGatewayInstallDetailsObjectType())

	// The summary endpoint answers without the client ID, the install details or
	// the health check bookkeeping, so the gateway behind each summary is read to
	// report them.
	if gateway != nil {
		environmentIDs = gateway.EnvironmentIDs
		tenantIDs = gateway.TenantIDs
		healthStatus = gateway.HealthStatus
		healthLastChecked = argoCDGatewayStringOrNull(gateway.HealthLastChecked)
		healthCheckServerTaskID = argoCDGatewayStringOrNull(gateway.HealthCheckServerTaskID)
		clientID = types.StringValue(gateway.ClientID)
		webUIURI = gateway.WebUIURI
		installDetails = flattenArgoCDGatewayInstallDetails(gateway.InstallDetails, diags)
	}

	value, valueDiags := types.ObjectValue(schemas.ArgoCDGatewayObjectType(), map[string]attr.Value{
		"id":                          types.StringValue(summary.ID),
		"application_count":           types.Int64Value(summary.ApplicationCount),
		"client_id":                   clientID,
		"environment_ids":             util.FlattenStringList(environmentIDs),
		"health_check_server_task_id": healthCheckServerTaskID,
		"health_last_checked":         healthLastChecked,
		"health_status":               types.StringValue(healthStatus),
		"install_details":             installDetails,
		"name":                        types.StringValue(summary.Name),
		"space_id":                    types.StringValue(summary.SpaceID),
		"tenant_ids":                  util.FlattenStringList(tenantIDs),
		"web_ui_uri":                  argoCDGatewayStringOrNull(webUIURI),
	})
	diags.Append(valueDiags...)

	return value
}
