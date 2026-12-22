package octopusdeploy_framework

import (
	"context"
	"fmt"
	"math"
	"net"
	"net/url"
	"sort"
	"strings"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/newclient"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type gitLabConnectionResource struct {
	*Config
}

var _ resource.Resource = &gitLabConnectionResource{}
var _ resource.ResourceWithImportState = &gitLabConnectionResource{}

func NewGitLabConnectionResource() resource.Resource {
	return &gitLabConnectionResource{}
}

func (r *gitLabConnectionResource) Metadata(_ context.Context, _ resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = util.GetTypeName(schemas.GitLabConnectionResourceName)
}

func (r *gitLabConnectionResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schemas.GitLabConnectionSchema{}.GetResourceSchema()
}

func (r *gitLabConnectionResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.Config = ResourceConfiguration(req, resp)
}

func (r *gitLabConnectionResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

func (r *gitLabConnectionResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	util.Create(ctx, schemas.GitLabConnectionResourceDescription)

	resp.Diagnostics.Append(r.Config.EnsureResourceCompatibilityByFeature(util.GetTypeName(schemas.GitLabConnectionResourceName), schemas.GitLabIntegrationFeatureToggle)...)
	if resp.Diagnostics.HasError() {
		return
	}

	var plan schemas.GitLabConnectionResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	created, err := newclient.Post[gitLabConnectionWriteResponse](r.Client.HttpSession(), gitLabConnectionsPath, newGitLabConnectionRequest("", &plan))
	if err != nil {
		resp.Diagnostics.AddError("unable to create GitLab connection", err.Error())
		return
	}
	if created == nil || created.Resource == nil || created.Resource.ID == "" {
		resp.Diagnostics.AddError("unable to create GitLab connection", "Octopus answered without the created connection")
		return
	}

	connection, err := getGitLabConnection(r.Client, created.Resource.ID)
	if err != nil {
		resp.Diagnostics.AddError("unable to load the created GitLab connection", err.Error())
		return
	}

	resp.Diagnostics.Append(flattenGitLabConnection(ctx, connection, &plan)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *gitLabConnectionResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state schemas.GitLabConnectionResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	connection, err := getGitLabConnection(r.Client, state.ID.ValueString())
	if err != nil {
		if isAPINotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("unable to load GitLab connection", err.Error())
		return
	}

	resp.Diagnostics.Append(flattenGitLabConnection(ctx, connection, &state)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *gitLabConnectionResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	util.Update(ctx, schemas.GitLabConnectionResourceDescription)

	var plan schemas.GitLabConnectionResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id := plan.ID.ValueString()
	if _, err := newclient.Put[gitLabConnectionWriteResponse](r.Client.HttpSession(), gitLabConnectionPath(id), newGitLabConnectionRequest(id, &plan)); err != nil {
		resp.Diagnostics.AddError("unable to update GitLab connection", err.Error())
		return
	}

	connection, err := getGitLabConnection(r.Client, id)
	if err != nil {
		resp.Diagnostics.AddError("unable to load the updated GitLab connection", err.Error())
		return
	}

	resp.Diagnostics.Append(flattenGitLabConnection(ctx, connection, &plan)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *gitLabConnectionResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	util.Delete(ctx, schemas.GitLabConnectionResourceDescription)

	var state schemas.GitLabConnectionResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := newclient.Delete(r.Client.HttpSession(), gitLabConnectionPath(state.ID.ValueString())); err != nil && !isAPINotFound(err) {
		resp.Diagnostics.AddError("unable to delete GitLab connection", err.Error())
	}
}

// ---- wire types ---------------------------------------------------------------
//
// The go-octopusdeploy client has no GitLab support, so these mirror the
// contracts in Octopus.Core/Features/GitLab/MessageContracts:
// CreateGitLabConnectionCommand / ModifyGitLabConnectionCommand for requests and
// GitLabConnectionResource for responses. GitLab connections are system scoped:
// one connection, shared by the spaces its scope lists.

const gitLabConnectionsPath = "/api/gitlab/connections"

func gitLabConnectionPath(id string) string {
	return gitLabConnectionsPath + "/" + url.PathEscape(id)
}

// gitLabConnectionScope is GitLabConnectionScopeResource.
type gitLabConnectionScope struct {
	AvailableToAllSpaces   bool     `json:"AvailableToAllSpaces"`
	AvailableToSpaceIDs    []string `json:"AvailableToSpaceIds"`
	AvailableToPlatformHub bool     `json:"AvailableToPlatformHub"`
}

// gitLabConnectionRequest is the body of both the create and the modify
// endpoint; modify additionally carries the ID. Both secrets are always sent:
// Octopus never returns them, and the modify handler checks the read token with
// GitLab again only when it or the URL actually changed.
type gitLabConnectionRequest struct {
	ID                string                 `json:"Id,omitempty"`
	DisplayName       string                 `json:"DisplayName"`
	BaseURL           string                 `json:"BaseUrl"`
	ApplicationID     string                 `json:"ApplicationId"`
	ApplicationSecret *core.SensitiveValue   `json:"ApplicationSecret"`
	ReadToken         *core.SensitiveValue   `json:"ReadToken"`
	Scope             *gitLabConnectionScope `json:"Scope"`
	IsEnabled         bool                   `json:"IsEnabled"`
}

// gitLabConnection is GitLabConnectionResource; the two SensitiveValue
// properties never carry a value and are left out.
type gitLabConnection struct {
	ID                 string                 `json:"Id"`
	DisplayName        string                 `json:"DisplayName"`
	BaseURL            string                 `json:"BaseUrl"`
	ApplicationID      string                 `json:"ApplicationId"`
	IsEnabled          bool                   `json:"IsEnabled"`
	ReadTokenScopes    []string               `json:"ReadTokenScopes"`
	Scope              *gitLabConnectionScope `json:"Scope"`
	ReadTokenExpiresAt *string                `json:"ReadTokenExpiresAt"`
}

// gitLabConnectionWriteResponse is CreateGitLabConnectionResponse and
// ModifyGitLabConnectionResponse, which both wrap the connection.
type gitLabConnectionWriteResponse struct {
	Resource *gitLabConnection `json:"Resource"`
}

type gitLabConnectionPage struct {
	Items        []*gitLabConnection `json:"Items"`
	TotalResults int                 `json:"TotalResults"`
}

func getGitLabConnection(client newclient.Client, id string) (*gitLabConnection, error) {
	return newclient.Get[gitLabConnection](client.HttpSession(), gitLabConnectionPath(id))
}

func listGitLabConnections(client newclient.Client) ([]*gitLabConnection, error) {
	query := url.Values{}
	query.Set("skip", "0")
	query.Set("take", fmt.Sprintf("%d", math.MaxInt32))
	page, err := newclient.Get[gitLabConnectionPage](client.HttpSession(), gitLabConnectionsPath+"?"+query.Encode())
	if err != nil {
		return nil, err
	}
	return page.Items, nil
}

// ---- expand / flatten ---------------------------------------------------------

func newGitLabConnectionRequest(id string, model *schemas.GitLabConnectionResourceModel) *gitLabConnectionRequest {
	return &gitLabConnectionRequest{
		ID:                id,
		DisplayName:       model.DisplayName.ValueString(),
		BaseURL:           model.BaseURL.ValueString(),
		ApplicationID:     model.ApplicationID.ValueString(),
		ApplicationSecret: core.NewSensitiveValue(model.ApplicationSecret.ValueString()),
		ReadToken:         core.NewSensitiveValue(model.ReadToken.ValueString()),
		IsEnabled:         model.IsEnabled.IsNull() || model.IsEnabled.IsUnknown() || model.IsEnabled.ValueBool(),
		Scope: &gitLabConnectionScope{
			AvailableToAllSpaces:   model.AvailableToAllSpaces.ValueBool(),
			AvailableToSpaceIDs:    expandStringSetOrEmpty(model.AvailableToSpaceIDs),
			AvailableToPlatformHub: model.AvailableToPlatformHub.ValueBool(),
		},
	}
}

// flattenGitLabConnection copies what Octopus returns into the model. The
// secrets are never returned, so they keep whatever the model holds: the
// configured values after an apply, nothing after an import.
func flattenGitLabConnection(ctx context.Context, connection *gitLabConnection, model *schemas.GitLabConnectionResourceModel) diag.Diagnostics {
	var diags diag.Diagnostics

	model.ID = types.StringValue(connection.ID)
	model.DisplayName = types.StringValue(connection.DisplayName)
	model.ApplicationID = types.StringValue(connection.ApplicationID)
	model.IsEnabled = types.BoolValue(connection.IsEnabled)

	// Keep the configured spelling of a URL Octopus only normalised.
	configured := model.BaseURL.ValueString()
	if model.BaseURL.IsNull() || model.BaseURL.IsUnknown() || normalizeGitLabBaseURL(configured) != normalizeGitLabBaseURL(connection.BaseURL) {
		model.BaseURL = types.StringValue(connection.BaseURL)
	}

	scope := connection.Scope
	if scope == nil {
		scope = &gitLabConnectionScope{}
	}
	model.AvailableToAllSpaces = types.BoolValue(scope.AvailableToAllSpaces)
	model.AvailableToPlatformHub = types.BoolValue(scope.AvailableToPlatformHub)

	spaces, spaceDiags := types.SetValueFrom(ctx, types.StringType, nonNilStrings(scope.AvailableToSpaceIDs))
	diags.Append(spaceDiags...)
	model.AvailableToSpaceIDs = spaces

	scopes, scopeDiags := types.SetValueFrom(ctx, types.StringType, nonNilStrings(connection.ReadTokenScopes))
	diags.Append(scopeDiags...)
	model.ReadTokenScopes = scopes

	model.ReadTokenExpiresAt = types.StringValue(sshKeyCredentialString(connection.ReadTokenExpiresAt))
	return diags
}

func flattenGitLabConnectionForDataSource(connection *gitLabConnection) (attr.Value, diag.Diagnostics) {
	var diags diag.Diagnostics

	scope := connection.Scope
	if scope == nil {
		scope = &gitLabConnectionScope{}
	}

	spaces, spaceDiags := types.ListValueFrom(context.Background(), types.StringType, sortedStrings(scope.AvailableToSpaceIDs))
	diags.Append(spaceDiags...)
	scopes, scopeDiags := types.ListValueFrom(context.Background(), types.StringType, sortedStrings(connection.ReadTokenScopes))
	diags.Append(scopeDiags...)

	value, valueDiags := types.ObjectValue(schemas.GitLabConnectionObjectType(), map[string]attr.Value{
		"id":                        types.StringValue(connection.ID),
		"display_name":              types.StringValue(connection.DisplayName),
		"base_url":                  types.StringValue(connection.BaseURL),
		"application_id":            types.StringValue(connection.ApplicationID),
		"is_enabled":                types.BoolValue(connection.IsEnabled),
		"available_to_all_spaces":   types.BoolValue(scope.AvailableToAllSpaces),
		"available_to_space_ids":    spaces,
		"available_to_platform_hub": types.BoolValue(scope.AvailableToPlatformHub),
		"read_token_scopes":         scopes,
		"read_token_expires_at":     types.StringValue(sshKeyCredentialString(connection.ReadTokenExpiresAt)),
	})
	diags.Append(valueDiags...)
	return value, diags
}

// normalizeGitLabBaseURL mirrors GitLabUrls.NormalizeBaseUrl, which stores
// `Uri.GetLeftPart(UriPartial.Path).TrimEnd('/') + "/"`: the scheme and host in
// lower case, the default port dropped, no query or fragment, and exactly one
// trailing slash. An unparseable value is returned trimmed, so it only ever
// compares equal to itself.
func normalizeGitLabBaseURL(value string) string {
	value = strings.TrimSpace(value)
	parsed, err := url.Parse(value)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return value
	}

	scheme := strings.ToLower(parsed.Scheme)
	host := strings.ToLower(parsed.Hostname())
	if port := parsed.Port(); port != "" && !(scheme == "https" && port == "443") && !(scheme == "http" && port == "80") {
		host = net.JoinHostPort(host, port)
	} else if strings.Contains(host, ":") {
		host = "[" + host + "]"
	}

	userInfo := ""
	if parsed.User != nil {
		userInfo = parsed.User.String() + "@"
	}

	return scheme + "://" + userInfo + host + strings.TrimRight(parsed.EscapedPath(), "/") + "/"
}

func expandStringSetOrEmpty(set types.Set) []string {
	result := []string{}
	if set.IsNull() || set.IsUnknown() {
		return result
	}
	for _, element := range set.Elements() {
		if value, ok := element.(types.String); ok && !value.IsNull() && !value.IsUnknown() {
			result = append(result, value.ValueString())
		}
	}
	return result
}

func nonNilStrings(values []string) []string {
	if values == nil {
		return []string{}
	}
	return values
}

// sortedStrings gives a data source a stable order for a collection whose
// server order is not specified.
func sortedStrings(values []string) []string {
	result := append([]string{}, nonNilStrings(values)...)
	sort.Strings(result)
	return result
}
