package octopusdeploy_framework

import (
	"context"
	stderrors "errors"
	"fmt"
	"math"
	"net/url"
	"strings"
	"sync"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/newclient"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal"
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
var _ resource.ResourceWithModifyPlan = &argoCDGatewayResource{}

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
	importFromTriggerSpace(ctx, req, resp, "id", "ArgoCDGatewayId", "ArgoCDGateways-1")
}

// ModifyPlan decides whether a change replaces the gateway, and reports a plan
// that lets the gateway deploy to more than the author may expect.
func (r *argoCDGatewayResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() {
		return
	}

	var config, plan schemas.ArgoCDGatewayResourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if req.State.Raw.IsNull() {
		if config.EnvironmentIDs.IsNull() || isKnownEmptySet(config.EnvironmentIDs) {
			resp.Diagnostics.AddAttributeWarning(path.Root("environment_ids"), "The Argo CD gateway can deploy to every environment",
				fmt.Sprintf("The Argo CD gateway %q is created without environments. Octopus lets such a gateway deploy to every environment of the space. Name the environments in environment_ids to limit it.", plan.Name.ValueString()))
		}
		return
	}

	var state schemas.ArgoCDGatewayResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	sameID := func(planned, current types.String) bool {
		return !planned.IsUnknown() && strings.EqualFold(planned.ValueString(), current.ValueString())
	}
	sameClient, sameTenants := sameID(plan.ClientID, state.ClientID), sameArgoCDGatewayScope(plan.TenantIDs, state.TenantIDs)
	replaced := !sameClient || !sameID(plan.SpaceID, state.SpaceID)
	if !sameClient {
		resp.RequiresReplace = append(resp.RequiresReplace, path.Root("client_id"))
	}
	if !sameTenants && !plan.PreserveAuthenticationToken.ValueBool() {
		resp.RequiresReplace = append(resp.RequiresReplace, path.Root("tenant_ids"))
		replaced = true
	}

	if !sameTenants && !replaced {
		// The gateway is registered again, which gives it another ID. Octopus
		// only answers a token when it no longer knows the client.
		for _, attribute := range []string{"id", "authentication_token", "certificate_thumbprint"} {
			resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root(attribute), types.StringUnknown())...)
		}
	}

	for _, scope := range []struct {
		attribute, members        string
		configured, planned, held types.Set
	}{
		{"environment_ids", "environment", config.EnvironmentIDs, plan.EnvironmentIDs, state.EnvironmentIDs},
		{"tenant_ids", "tenant", config.TenantIDs, plan.TenantIDs, state.TenantIDs},
	} {
		if len(scope.held.Elements()) == 0 {
			continue
		}
		held := strings.Join(expandArgoCDGatewayStringSet(scope.held), ", ")
		if replaced && scope.configured.IsNull() {
			resp.Diagnostics.AddAttributeError(path.Root(scope.attribute), "The replacement would lose the scope of the Argo CD gateway",
				fmt.Sprintf("This change replaces the Argo CD gateway %s, which is limited to %s. The configuration does not name them, so the new gateway would serve every %s. Set %s to the ones the new gateway may use, or to [] to allow every %s.", state.GetID(), held, scope.members, scope.attribute, scope.members))
		} else if isKnownEmptySet(scope.planned) {
			resp.Diagnostics.AddAttributeWarning(path.Root(scope.attribute), "The Argo CD gateway will serve every "+scope.members,
				fmt.Sprintf("The Argo CD gateway %s is limited to %s. An empty %s does not disable the gateway: it lets the gateway serve every %s of the space.", state.GetID(), held, scope.attribute, scope.members))
		}
	}
}

// lockArgoCDGatewayClient makes the registrations and removals of one client ID
// wait for each other. Octopus keeps one credential for a client ID, for every
// space. Two registrations at the same time both try to create it, and one
// fails. Two removals at the same time each see the other gateway, and leave
// the credential behind, still valid.
func lockArgoCDGatewayClient(clientID string) (unlock func()) {
	key := "argocd-gateway-client-" + strings.ToLower(clientID)
	internal.KeyedMutex.Lock(key)
	return func() { internal.KeyedMutex.Unlock(key) }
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
	defer lockArgoCDGatewayClient(request.ClientID)()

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

	// The first request never replaces a token. An answer without one means that
	// Octopus already knew the client, which nothing else in the API reveals: it
	// can be registered in another space, or by a gateway this user cannot see.
	request.PreserveAuthenticationToken = true
	registration, err := registerArgoCDGateway(r.Client, spaceID, request)
	if err != nil {
		resp.Diagnostics.AddError("unable to create Argo CD gateway", err.Error())
		return
	}

	model := plan
	flattenArgoCDGatewayRegistration(registration, &model, &resp.Diagnostics)
	resp.Diagnostics.Append(resp.State.Set(ctx, &model)...)
	if resp.Diagnostics.HasError() || registration.AuthenticationToken != "" || plan.PreserveAuthenticationToken.ValueBool() {
		return
	}

	request.PreserveAuthenticationToken = false
	registration, err = registerArgoCDGateway(r.Client, spaceID, request)
	if err != nil {
		resp.Diagnostics.AddError("unable to create Argo CD gateway", "The gateway was registered, but Octopus did not replace its authentication token: "+err.Error())
		return
	}
	resp.Diagnostics.AddAttributeWarning(path.Root("preserve_authentication_token"), "The authentication token of an existing client was replaced",
		fmt.Sprintf("Octopus already had an authentication token for the client ID %s, for example because the gateway is registered in another space. Registering %s replaced it. An installation that uses the old token can no longer connect, and the authentication_token of the other registrations is no longer valid. Set preserve_authentication_token = true to share the token instead.", request.ClientID, registration.Resource.ID))

	model = plan
	flattenArgoCDGatewayRegistration(registration, &model, &resp.Diagnostics)
	resp.Diagnostics.Append(resp.State.Set(ctx, &model)...)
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
	if !strings.EqualFold(gateway.ID, state.GetID()) {
		resp.Diagnostics.AddError("unable to load Argo CD gateway", fmt.Sprintf("Octopus answered %q when asked for Argo CD gateway %q", gateway.ID, state.GetID()))
		return
	}

	// A plan only shows this when the configuration names the scope.
	for _, scope := range []struct {
		attribute, members string
		held               types.Set
		answered           []string
	}{
		{"environment_ids", "environment", state.EnvironmentIDs, gateway.EnvironmentIDs},
		{"tenant_ids", "tenant", state.TenantIDs, gateway.TenantIDs},
	} {
		if len(scope.held.Elements()) > 0 && len(scope.answered) == 0 {
			resp.Diagnostics.AddAttributeWarning(path.Root(scope.attribute), "The Argo CD gateway now serves every "+scope.members,
				fmt.Sprintf("The Argo CD gateway %s was limited to %s. Octopus no longer holds any %s for it, because the gateway was edited or they were deleted, so it serves every %s of the space.", gateway.ID, strings.Join(expandArgoCDGatewayStringSet(scope.held), ", "), scope.members, scope.members))
		}
	}

	// The read starts from the stored state rather than an empty model so that
	// the authentication token and the certificate thumbprint survive every
	// refresh; the read endpoint does not answer with either of them.
	flattenArgoCDGateway(gateway, &state, &resp.Diagnostics)

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *argoCDGatewayResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	util.Update(ctx, schemas.ArgoCDGatewayResourceDescription)

	var plan, state schemas.ArgoCDGatewayResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	model := plan
	model.AuthenticationToken = state.AuthenticationToken
	model.CertificateThumbprint = state.CertificateThumbprint
	spaceID := resolveArgoCDGatewaySpaceID(r.Client, plan.SpaceID)

	if !sameArgoCDGatewayScope(plan.TenantIDs, state.TenantIDs) {
		// The modify endpoint has no tenants. Registering the client again
		// removes the old gateway in the same request.
		request := expandArgoCDGatewayRegistration(&plan)
		request.PreserveAuthenticationToken = true
		defer lockArgoCDGatewayClient(request.ClientID)()

		registration, err := registerArgoCDGateway(r.Client, spaceID, request)
		if err != nil {
			resp.Diagnostics.AddError("unable to update Argo CD gateway", err.Error())
			return
		}
		flattenArgoCDGatewayRegistration(registration, &model, &resp.Diagnostics)
		resp.Diagnostics.Append(resp.State.Set(ctx, &model)...)
		return
	}

	gateway, err := updateArgoCDGateway(r.Client, spaceID, state.GetID(), expandArgoCDGatewayUpdate(&plan))
	if err != nil {
		resp.Diagnostics.AddError("unable to update Argo CD gateway", err.Error())
		return
	}

	flattenArgoCDGateway(gateway, &model, &resp.Diagnostics)
	resp.Diagnostics.Append(resp.State.Set(ctx, &model)...)
}

func (r *argoCDGatewayResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	util.Delete(ctx, schemas.ArgoCDGatewayResourceDescription)

	var state schemas.ArgoCDGatewayResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	defer lockArgoCDGatewayClient(state.ClientID.ValueString())()
	// Octopus checks the health of a gateway soon after its registration, and refuses a delete that overlaps with the result.
	spaceID := resolveArgoCDGatewaySpaceID(r.Client, state.SpaceID)
	err := errors.RetryDelete(ctx, "deleting Argo CD gateway "+state.GetID(), func() error {
		return deleteArgoCDGateway(r.Client, spaceID, state.GetID())
	})
	if err != nil && !errors.IsNotFound(err) {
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
	PreserveAuthenticationToken bool     `json:"PreserveAuthenticationToken"`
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
	return fmt.Sprintf("/api/%s/argocdgateways", url.PathEscape(spaceID))
}

func argoCDGatewayPath(spaceID string, id string) string {
	return fmt.Sprintf("%s/%s", argoCDGatewaysPath(spaceID), url.PathEscape(id))
}

// argoCDGatewaySummariesPath addresses the list endpoint, which lives under a
// different name to the gateways it lists because it answers with instances of
// Argo CD rather than with the gateway documents themselves.
func argoCDGatewaySummariesPath(spaceID string) string {
	return fmt.Sprintf("/api/%s/argocdinstances/summaries?skip=0&take=%d", url.PathEscape(spaceID), math.MaxInt32)
}

var errNoArgoCDGateway = stderrors.New("Octopus answered without a gateway")

func registerArgoCDGateway(client newclient.Client, spaceID string, request *argoCDGatewayRegistrationRequest) (*argoCDGatewayRegistrationResponse, error) {
	response, err := newclient.Post[argoCDGatewayRegistrationResponse](client.HttpSession(), argoCDGatewaysPath(spaceID), request)
	if err != nil {
		return nil, err
	}
	if response.Resource == nil {
		return nil, errNoArgoCDGateway
	}

	return response, nil
}

func getArgoCDGateway(client newclient.Client, spaceID string, id string) (*argoCDGateway, error) {
	response, err := newclient.Get[argoCDGatewayResponse](client.HttpSession(), argoCDGatewayPath(spaceID, id))
	if err != nil {
		return nil, err
	}
	if response.Resource == nil {
		return nil, errNoArgoCDGateway
	}

	return response.Resource, nil
}

func updateArgoCDGateway(client newclient.Client, spaceID string, id string, request *argoCDGatewayUpdateRequest) (*argoCDGateway, error) {
	response, err := newclient.Post[argoCDGatewayResponse](client.HttpSession(), argoCDGatewayPath(spaceID, id), request)
	if err != nil {
		return nil, err
	}
	if response.Resource == nil {
		return nil, errNoArgoCDGateway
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

// argoCDGatewayClientIDs holds the client ID of every gateway that was read by
// findArgoCDGatewayByClientID. It never changes for a gateway, and without this
// each of many creates would read every gateway of the space again.
var argoCDGatewayClientIDs sync.Map

type argoCDGatewayKey struct {
	client newclient.Client
	id     string
}

// findArgoCDGatewayByClientID answers with the gateway of a space that registers
// a client ID, or with nil when none does. The summaries carry no client ID, so
// each gateway has to be read once to compare it.
func findArgoCDGatewayByClientID(client newclient.Client, spaceID string, clientID string) (*argoCDGatewaySummary, error) {
	summaries, err := listArgoCDGatewaySummaries(client, spaceID)
	if err != nil {
		return nil, err
	}

	for _, summary := range summaries {
		key := argoCDGatewayKey{client, summary.ID}
		known, found := argoCDGatewayClientIDs.Load(key)
		if !found {
			gateway, err := getArgoCDGateway(client, spaceID, summary.ID)
			if errors.IsNotFound(err) {
				continue
			}
			if err != nil {
				return nil, err
			}
			known = gateway.ClientID
			argoCDGatewayClientIDs.Store(key, known)
		}

		if strings.EqualFold(known.(string), clientID) {
			return summary, nil
		}
	}

	return nil, nil
}

// sameArgoCDGatewayScope reports whether a planned scope is the one the gateway
// has. Octopus ignores the case of an ID.
func sameArgoCDGatewayScope(planned types.Set, held types.Set) bool {
	return !planned.IsUnknown() && approvalRuleIDKey(expandArgoCDGatewayStringSet(planned)) == approvalRuleIDKey(expandArgoCDGatewayStringSet(held))
}

func expandArgoCDGatewayRegistration(model *schemas.ArgoCDGatewayResourceModel) *argoCDGatewayRegistrationRequest {
	return &argoCDGatewayRegistrationRequest{
		Name:         model.Name.ValueString(),
		ClientID:     model.ClientID.ValueString(),
		Environments: expandArgoCDGatewayStringSet(model.EnvironmentIDs),
		WebUIURI:     optionalArgoCDGatewayString(model.WebUIURI),
		Tenants:      expandArgoCDGatewayStringSet(model.TenantIDs),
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

// flattenArgoCDGatewayRegistration copies the answer to a registration, which is
// the only one with the token and the thumbprint. An answer without a token
// leaves a token the model already has.
func flattenArgoCDGatewayRegistration(registration *argoCDGatewayRegistrationResponse, model *schemas.ArgoCDGatewayResourceModel, diags *diag.Diagnostics) {
	flattenArgoCDGateway(registration.Resource, model, diags)
	for _, answer := range []struct {
		value     string
		attribute *types.String
	}{
		{registration.AuthenticationToken, &model.AuthenticationToken},
		{registration.CertificateThumbprint, &model.CertificateThumbprint},
	} {
		if answer.value != "" {
			*answer.attribute = types.StringValue(answer.value)
		} else if answer.attribute.IsUnknown() {
			*answer.attribute = types.StringNull()
		}
	}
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
	model.SpaceID = keepIDCase(model.SpaceID, gateway.SpaceID)
	model.Name = types.StringValue(gateway.Name)
	model.ClientID = keepIDCase(model.ClientID, gateway.ClientID)
	model.HealthStatus = types.StringValue(gateway.HealthStatus)
	model.HealthLastChecked = argoCDGatewayStringOrNull(gateway.HealthLastChecked)
	model.HealthCheckServerTaskID = argoCDGatewayStringOrNull(gateway.HealthCheckServerTaskID)
	model.WebUIURI = argoCDGatewayStringOrNull(gateway.WebUIURI)
	model.InstallDetails = flattenArgoCDGatewayInstallDetails(gateway.InstallDetails, diags)
	// Octopus keeps both scopes in a set and answers them in an order of its own, so
	// they are held as sets: the order an author writes them in is not part of the
	// value, which leaves nothing for an apply to disagree with its plan over.
	model.EnvironmentIDs = keepSetOfEqualIDs(model.EnvironmentIDs, gateway.EnvironmentIDs)
	model.TenantIDs = keepSetOfEqualIDs(model.TenantIDs, gateway.TenantIDs)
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
