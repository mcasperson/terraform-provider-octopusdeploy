package octopusdeploy_framework

import (
	"context"
	"fmt"
	"math"
	"net/url"
	"regexp"
	"sort"
	"strings"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/newclient"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// ---- octopusdeploy_github_connection ------------------------------------------------

type gitHubConnectionResource struct {
	*Config
}

var _ resource.Resource = &gitHubConnectionResource{}
var _ resource.ResourceWithImportState = &gitHubConnectionResource{}

func NewGitHubConnectionResource() resource.Resource {
	return &gitHubConnectionResource{}
}

func (r *gitHubConnectionResource) Metadata(_ context.Context, _ resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = util.GetTypeName(schemas.GitHubConnectionResourceName)
}

func (r *gitHubConnectionResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schemas.GitHubConnectionSchema{}.GetResourceSchema()
}

func (r *gitHubConnectionResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.Config = ResourceConfiguration(req, resp)
}

func (r *gitHubConnectionResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	importFromTriggerSpace(ctx, req, resp, "id", "GitHub App connection ID", "GitHubAppConnections-1")
}

func (r *gitHubConnectionResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	util.Create(ctx, schemas.GitHubConnectionResourceDescription)

	var plan schemas.GitHubConnectionResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	api := spaceGitHubConnectionAPI(r.resolveSpaceID(plan.SpaceID))
	resp.Diagnostics.Append(createGitHubConnection(ctx, r.Client, api, &plan.PlatformHubGitHubConnectionResourceModel, func(id string) {
		recordCreatedEntity(ctx, resp, id, api.spaceID)
	})...)
	plan.SpaceID = types.StringValue(api.spaceID)
	if plan.ID.IsUnknown() || plan.ID.IsNull() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *gitHubConnectionResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state schemas.GitHubConnectionResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	api := spaceGitHubConnectionAPI(r.resolveSpaceID(state.SpaceID))
	found, diags := readGitHubConnection(ctx, r.Client, api, &state.PlatformHubGitHubConnectionResourceModel)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	if !found {
		if message, hidden := gitHubAppHiddenMessage(ctx, r.Client); hidden {
			resp.Diagnostics.AddWarning("unable to refresh "+api.description+" "+state.ID.ValueString(), message)
			return
		}
		resp.State.RemoveResource(ctx)
		return
	}

	state.SpaceID = types.StringValue(api.spaceID)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *gitHubConnectionResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	util.Update(ctx, schemas.GitHubConnectionResourceDescription)

	var plan schemas.GitHubConnectionResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	api := spaceGitHubConnectionAPI(r.resolveSpaceID(plan.SpaceID))
	resp.Diagnostics.Append(updateGitHubConnection(ctx, r.Client, api, &plan.PlatformHubGitHubConnectionResourceModel)...)
	if resp.Diagnostics.HasError() {
		return
	}
	plan.SpaceID = types.StringValue(api.spaceID)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *gitHubConnectionResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	util.Delete(ctx, schemas.GitHubConnectionResourceDescription)

	var state schemas.GitHubConnectionResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	api := spaceGitHubConnectionAPI(r.resolveSpaceID(state.SpaceID))
	resp.Diagnostics.Append(deleteGitHubConnection(ctx, r.Client, api, state.ID.ValueString())...)
}

func (r *gitHubConnectionResource) resolveSpaceID(spaceID types.String) string {
	if !spaceID.IsNull() && !spaceID.IsUnknown() && spaceID.ValueString() != "" {
		return spaceID.ValueString()
	}
	return r.Client.GetSpaceID()
}

// ---- octopusdeploy_platform_hub_github_connection -----------------------------------

type platformHubGitHubConnectionResource struct {
	*Config
}

var _ resource.Resource = &platformHubGitHubConnectionResource{}
var _ resource.ResourceWithImportState = &platformHubGitHubConnectionResource{}

func NewPlatformHubGitHubConnectionResource() resource.Resource {
	return &platformHubGitHubConnectionResource{}
}

func (r *platformHubGitHubConnectionResource) Metadata(_ context.Context, _ resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = util.GetTypeName(schemas.PlatformHubGitHubConnectionResourceName)
}

func (r *platformHubGitHubConnectionResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schemas.PlatformHubGitHubConnectionSchema{}.GetResourceSchema()
}

func (r *platformHubGitHubConnectionResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.Config = ResourceConfiguration(req, resp)
}

func (r *platformHubGitHubConnectionResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	// A Platform Hub connection has no space to qualify, so only the bare
	// canonical ID is accepted; a space-qualified, padded, lower-case or
	// leading-zero ID would 404 on read and be dropped from the state.
	if !gitHubAppConnectionIDPattern.MatchString(req.ID) {
		resp.Diagnostics.AddError("Invalid Platform Hub GitHub connection ID",
			fmt.Sprintf("%q is not a Platform Hub GitHub App connection ID of the form `GitHubAppConnections-<number>`.", req.ID))
		return
	}
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

func (r *platformHubGitHubConnectionResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	util.Create(ctx, schemas.PlatformHubGitHubConnectionResourceDescription)

	var plan schemas.PlatformHubGitHubConnectionResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(createGitHubConnection(ctx, r.Client, platformHubGitHubConnectionAPI(), &plan, func(id string) {
		recordCreatedEntity(ctx, resp, id, "")
	})...)
	if plan.ID.IsUnknown() || plan.ID.IsNull() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *platformHubGitHubConnectionResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state schemas.PlatformHubGitHubConnectionResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	found, diags := readGitHubConnection(ctx, r.Client, platformHubGitHubConnectionAPI(), &state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	if !found {
		if message, hidden := gitHubAppHiddenMessage(ctx, r.Client); hidden {
			api := platformHubGitHubConnectionAPI()
			resp.Diagnostics.AddWarning("unable to refresh "+api.description+" "+state.ID.ValueString(), message)
			return
		}
		resp.State.RemoveResource(ctx)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *platformHubGitHubConnectionResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	util.Update(ctx, schemas.PlatformHubGitHubConnectionResourceDescription)

	var plan schemas.PlatformHubGitHubConnectionResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(updateGitHubConnection(ctx, r.Client, platformHubGitHubConnectionAPI(), &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *platformHubGitHubConnectionResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	util.Delete(ctx, schemas.PlatformHubGitHubConnectionResourceDescription)

	var state schemas.PlatformHubGitHubConnectionResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(deleteGitHubConnection(ctx, r.Client, platformHubGitHubConnectionAPI(), state.ID.ValueString())...)
}

var gitHubAppConnectionIDPattern = regexp.MustCompile(`^GitHubAppConnections-(0|[1-9][0-9]*)$`)

// ---- shared behaviour ---------------------------------------------------------------

// gitHubConnectionAPI addresses either the space or the Platform Hub
// connection endpoints, which take and answer the same shapes apart from the
// space ID.
type gitHubConnectionAPI struct {
	spaceID     string
	collection  string
	description string
}

func spaceGitHubConnectionAPI(spaceID string) gitHubConnectionAPI {
	return gitHubConnectionAPI{
		spaceID:     spaceID,
		collection:  fmt.Sprintf("/api/%s/github/connections", spaceID),
		description: schemas.GitHubConnectionResourceDescription,
	}
}

func platformHubGitHubConnectionAPI() gitHubConnectionAPI {
	return gitHubConnectionAPI{
		collection:  "/api/platformhub/github/connections",
		description: schemas.PlatformHubGitHubConnectionResourceDescription,
	}
}

func (a gitHubConnectionAPI) item(id string) string {
	return a.collection + "/" + url.PathEscape(id)
}

// createGitHubConnection posts the connection and reads it back. record, when
// not nil, saves the created identity to the state before the read-back, so a
// failing read leaves the connection known to Terraform instead of orphaned.
func createGitHubConnection(ctx context.Context, client newclient.Client, api gitHubConnectionAPI, model *schemas.PlatformHubGitHubConnectionResourceModel, record func(id string)) diag.Diagnostics {
	var diags diag.Diagnostics

	request := gitHubConnectionRequest{
		SpaceID:        api.spaceID,
		InstallationID: strings.TrimSpace(model.InstallationID.ValueString()),
		RepositoryIDs:  expandGitHubRepositoryIDs(model.RepositoryIDs),
	}

	// The create endpoints answer with the new connection's ID as a bare JSON string.
	id, err := newclient.Post[string](client.HttpSession(), api.collection, request)
	if err != nil {
		diags.AddError("unable to create "+api.description, describeGitHubConnectionWriteError(ctx, client, err))
		return diags
	}
	if id == nil || *id == "" {
		diags.AddError("unable to create "+api.description, "Octopus answered without the ID of the created connection")
		return diags
	}

	model.ID = types.StringValue(*id)
	if record != nil {
		record(*id)
	}
	found, readDiags := readGitHubConnection(ctx, client, api, model)
	diags.Append(readDiags...)
	if !found && !diags.HasError() {
		diags.AddError("unable to load the created "+api.description, fmt.Sprintf("%s was not found after it was created", *id))
	}
	if !found {
		// The connection exists, so it is still saved to state; its computed
		// attributes are filled in by the next refresh.
		nullUnknownGitHubConnectionAttributes(model)
	}
	return diags
}

func nullUnknownGitHubConnectionAttributes(model *schemas.PlatformHubGitHubConnectionResourceModel) {
	if model.Status.IsUnknown() {
		model.Status = types.StringNull()
	}
	if model.StatusMessage.IsUnknown() {
		model.StatusMessage = types.StringNull()
	}
	if model.AccountID.IsUnknown() {
		model.AccountID = types.StringNull()
	}
	if model.AccountLogin.IsUnknown() {
		model.AccountLogin = types.StringNull()
	}
	if model.AccountType.IsUnknown() {
		model.AccountType = types.StringNull()
	}
	if model.AllRepositories.IsUnknown() {
		model.AllRepositories = types.BoolNull()
	}
	if model.Repositories.IsUnknown() {
		model.Repositories = types.ListNull(types.ObjectType{AttrTypes: schemas.GitHubConnectionRepositoryObjectType()})
	}
}

func updateGitHubConnection(ctx context.Context, client newclient.Client, api gitHubConnectionAPI, model *schemas.PlatformHubGitHubConnectionResourceModel) diag.Diagnostics {
	var diags diag.Diagnostics

	id := model.ID.ValueString()
	request := gitHubConnectionRequest{
		ID:            id,
		SpaceID:       api.spaceID,
		RepositoryIDs: expandGitHubRepositoryIDs(model.RepositoryIDs),
	}
	if _, err := newclient.Put[any](client.HttpSession(), api.item(id), request); err != nil {
		diags.AddError("unable to update "+api.description, describeGitHubConnectionWriteError(ctx, client, err))
		return diags
	}

	found, readDiags := readGitHubConnection(ctx, client, api, model)
	diags.Append(readDiags...)
	if !found && !diags.HasError() {
		diags.AddError("unable to load the updated "+api.description, fmt.Sprintf("%s was not found after it was updated", id))
	}
	return diags
}

// readGitHubConnection fills the model from Octopus and reports whether the
// connection exists. Octopus also answers 404 for every connection when the
// server cannot use the GitHub App at all.
func readGitHubConnection(ctx context.Context, client newclient.Client, api gitHubConnectionAPI, model *schemas.PlatformHubGitHubConnectionResourceModel) (bool, diag.Diagnostics) {
	var diags diag.Diagnostics

	connection, err := newclient.Get[gitHubConnection](client.HttpSession(), api.item(model.ID.ValueString()))
	if err != nil {
		if isAPINotFound(err) {
			return false, diags
		}
		diags.AddError("unable to load "+api.description, err.Error())
		return false, diags
	}

	diags.Append(flattenGitHubConnection(ctx, connection, model)...)
	return true, diags
}

func deleteGitHubConnection(ctx context.Context, client newclient.Client, api gitHubConnectionAPI, id string) diag.Diagnostics {
	var diags diag.Diagnostics
	if err := newclient.Delete(client.HttpSession(), api.item(id)); err != nil {
		if !isAPINotFound(err) {
			diags.AddError("unable to delete "+api.description, err.Error())
			return diags
		}
		// Octopus also answers 404 for every connection while the server's
		// GitHub App is disabled, and the connection then still exists, so a
		// delete that only forgets the state would orphan it.
		if message, _ := gitHubAppHiddenMessage(ctx, client); message != "" {
			diags.AddError("unable to delete "+api.description, message)
		}
	}
	return diags
}

// gitHubAppFeatureConfiguration is the part of GET /api/featuresconfiguration
// that decides whether Octopus answers GitHub App connection requests at all.
type gitHubAppFeatureConfiguration struct {
	IsGitHubAppEnabled bool `json:"IsGitHubAppEnabled"`
}

// gitHubAppHiddenMessage explains a 404 for a connection that may still exist:
// every GitHub App connection endpoint, the GET by ID and the DELETE included,
// answers 404 while the server's GitHub App is disabled. The second return
// value reports whether the state should be kept.
func gitHubAppHiddenMessage(ctx context.Context, client newclient.Client) (string, bool) {
	configuration, err := newclient.Get[gitHubAppFeatureConfiguration](client.HttpSession(), "/api/featuresconfiguration")
	if err != nil {
		// Without an answer the 404 cannot be explained, and dropping the state
		// would orphan a connection that may still exist.
		return fmt.Sprintf("Octopus answered 404 for the connection, and the provider could not check whether the server's GitHub App is enabled (%s). The connection stays in the state as it was last read.", err.Error()), true
	}
	if configuration.IsGitHubAppEnabled {
		return "", false
	}
	return "Octopus does not answer requests for GitHub App connections while its GitHub App is disabled, and answers 404 for every connection. The connection may still exist; it stays in the state as it was last read.", true
}

// describeGitHubConnectionWriteError adds what a 404 can mean on a write:
// Octopus answers the same text for a disabled GitHub App as for a connection
// or a space it cannot find.
func describeGitHubConnectionWriteError(ctx context.Context, client newclient.Client, err error) string {
	if !isAPINotFound(err) {
		return err.Error()
	}
	if message, _ := gitHubAppHiddenMessage(ctx, client); message != "" {
		return err.Error() + "\n\n" + message
	}
	return err.Error()
}

// ---- wire types ---------------------------------------------------------------------
//
// The go-octopusdeploy client has no GitHub App connection support, so these
// mirror Octopus.Core/Features/GitHub/MessageContracts and
// .../GitHub/PlatformHub/MessageContracts.

// gitHubConnectionRequest is CreateGitHubAppConnectionCommand (InstallationId,
// RepositoryIds) and ModifyGitHubAppConnectionCommand (Id, RepositoryIds), plus
// the space for the space endpoints. The Platform Hub commands are the same
// without a space.
type gitHubConnectionRequest struct {
	ID             string   `json:"Id,omitempty"`
	SpaceID        string   `json:"SpaceId,omitempty"`
	InstallationID string   `json:"InstallationId,omitempty"`
	RepositoryIDs  []string `json:"RepositoryIds"`
}

// gitHubInstallation is GitHubAppInstallation / GitHubAppInstallationResource.
type gitHubInstallation struct {
	InstallationID  string `json:"InstallationId"`
	AccountID       string `json:"AccountId"`
	AccountLogin    string `json:"AccountLogin"`
	AccountType     string `json:"AccountType"`
	AllRepositories bool   `json:"AllRepositories"`
}

// gitHubRepository is GitHubRepositoryResponse.
type gitHubRepository struct {
	RepositoryID   string `json:"RepositoryId"`
	RepositoryName string `json:"RepositoryName"`
	IsPrivate      bool   `json:"IsPrivate"`
	GitURL         string `json:"GitUrl"`
	DefaultBranch  string `json:"DefaultBranch"`
}

// gitHubUnknownRepository is GitHubUnknownRepositoryResponse: a repository of
// the connection that the installation can no longer see.
type gitHubUnknownRepository struct {
	RepositoryID string `json:"RepositoryId"`
}

// gitHubConnection is GetGitHubAppConnectionByIdResponse and
// GetPlatformHubGitHubAppConnectionByIdResponse.
type gitHubConnection struct {
	ID                  string                     `json:"Id"`
	SpaceID             string                     `json:"SpaceId"`
	Installation        *gitHubInstallation        `json:"Installation"`
	Repositories        []*gitHubRepository        `json:"Repositories"`
	UnknownRepositories []*gitHubUnknownRepository `json:"UnknownRepositories"`
	Status              string                     `json:"Status"`
	StatusUserMessage   *string                    `json:"StatusUserMessage"`
}

// gitHubConnectionSummary is GitHubAppConnectionResource, one element of the
// list endpoints' Connections.
type gitHubConnectionSummary struct {
	ID           string              `json:"Id"`
	Status       *string             `json:"Status"`
	Installation *gitHubInstallation `json:"Installation"`
}

// gitHubConnectionPage is GetGitHubAppConnectionsResponse and
// GetPlatformHubGitHubAppConnectionsResponse.
type gitHubConnectionPage struct {
	Connections  []*gitHubConnectionSummary `json:"Connections"`
	TotalResults int                        `json:"TotalResults"`
}

func listGitHubConnections(client newclient.Client, api gitHubConnectionAPI) ([]*gitHubConnectionSummary, error) {
	query := url.Values{}
	query.Set("skip", "0")
	query.Set("take", fmt.Sprintf("%d", math.MaxInt32))
	page, err := newclient.Get[gitHubConnectionPage](client.HttpSession(), api.collection+"?"+query.Encode())
	if err != nil {
		return nil, err
	}
	return page.Connections, nil
}

// ---- expand / flatten -----------------------------------------------------------------

func expandGitHubRepositoryIDs(set types.Set) []string {
	ids := expandStringSetOrEmpty(set)
	for i, id := range ids {
		ids[i] = strings.TrimSpace(id)
	}
	return ids
}

// flattenGitHubConnection copies what Octopus returns into the model.
//
// repository_ids is the union of the repositories the installation can see and
// the ones it can no longer see, which together are the connection's stored
// repositories. When Octopus cannot reach GitHub it answers neither list; the
// configured IDs are kept then, so a GitHub outage is not planned as a change.
func flattenGitHubConnection(ctx context.Context, connection *gitHubConnection, model *schemas.PlatformHubGitHubConnectionResourceModel) diag.Diagnostics {
	var diags diag.Diagnostics

	model.ID = types.StringValue(connection.ID)
	model.Status = types.StringValue(connection.Status)
	model.StatusMessage = types.StringValue(sshKeyCredentialString(connection.StatusUserMessage))

	installation := connection.Installation
	if installation != nil {
		model.InstallationID = keepConfiguredNumericID(model.InstallationID, installation.InstallationID)
		model.AccountID = types.StringValue(installation.AccountID)
		model.AccountLogin = types.StringValue(installation.AccountLogin)
		model.AccountType = types.StringValue(installation.AccountType)
		model.AllRepositories = types.BoolValue(installation.AllRepositories)
	} else {
		if model.InstallationID.IsUnknown() {
			model.InstallationID = types.StringNull()
		}
		model.AccountID = types.StringValue("")
		model.AccountLogin = types.StringValue("")
		model.AccountType = types.StringValue("")
		model.AllRepositories = types.BoolValue(false)
	}

	repositories := make([]*gitHubRepository, 0, len(connection.Repositories))
	for _, repository := range connection.Repositories {
		if repository != nil {
			repositories = append(repositories, repository)
		}
	}
	sort.SliceStable(repositories, func(i, j int) bool {
		return strings.ToLower(repositories[i].RepositoryName) < strings.ToLower(repositories[j].RepositoryName)
	})

	repositoryValues := make([]attr.Value, 0, len(repositories))
	stored := make([]string, 0, len(repositories)+len(connection.UnknownRepositories))
	for _, repository := range repositories {
		stored = append(stored, repository.RepositoryID)
		value, valueDiags := types.ObjectValue(schemas.GitHubConnectionRepositoryObjectType(), map[string]attr.Value{
			"repository_id":   types.StringValue(repository.RepositoryID),
			"repository_name": types.StringValue(repository.RepositoryName),
			"git_url":         types.StringValue(repository.GitURL),
			"default_branch":  types.StringValue(repository.DefaultBranch),
			"is_private":      types.BoolValue(repository.IsPrivate),
		})
		diags.Append(valueDiags...)
		repositoryValues = append(repositoryValues, value)
	}
	for _, repository := range connection.UnknownRepositories {
		if repository != nil {
			stored = append(stored, repository.RepositoryID)
		}
	}

	list, listDiags := types.ListValue(types.ObjectType{AttrTypes: schemas.GitHubConnectionRepositoryObjectType()}, repositoryValues)
	diags.Append(listDiags...)
	model.Repositories = list

	if len(stored) > 0 || model.RepositoryIDs.IsNull() || model.RepositoryIDs.IsUnknown() {
		model.RepositoryIDs = flattenGitHubRepositoryIDs(ctx, stored, model.RepositoryIDs, &diags)
	}
	return diags
}

// flattenGitHubRepositoryIDs keeps the configured spelling of an ID that
// differs from the stored one only by surrounding whitespace.
func flattenGitHubRepositoryIDs(ctx context.Context, stored []string, configured types.Set, diags *diag.Diagnostics) types.Set {
	spelling := map[string]string{}
	for _, id := range expandStringSetOrEmpty(configured) {
		spelling[strings.TrimSpace(id)] = id
	}

	values := make([]string, 0, len(stored))
	for _, id := range stored {
		if configuredID, ok := spelling[id]; ok {
			values = append(values, configuredID)
			continue
		}
		values = append(values, id)
	}

	set, setDiags := types.SetValueFrom(ctx, types.StringType, values)
	diags.Append(setDiags...)
	return set
}

func keepConfiguredNumericID(configured types.String, stored string) types.String {
	if !configured.IsNull() && !configured.IsUnknown() && strings.TrimSpace(configured.ValueString()) == stored {
		return configured
	}
	return types.StringValue(stored)
}

func flattenGitHubConnectionSummary(connection *gitHubConnectionSummary) (attr.Value, diag.Diagnostics) {
	installation := connection.Installation
	if installation == nil {
		installation = &gitHubInstallation{}
	}
	status := ""
	if connection.Status != nil {
		status = *connection.Status
	}

	return types.ObjectValue(schemas.GitHubConnectionObjectType(), map[string]attr.Value{
		"id":               types.StringValue(connection.ID),
		"installation_id":  types.StringValue(installation.InstallationID),
		"status":           types.StringValue(status),
		"account_id":       types.StringValue(installation.AccountID),
		"account_login":    types.StringValue(installation.AccountLogin),
		"account_type":     types.StringValue(installation.AccountType),
		"all_repositories": types.BoolValue(installation.AllRepositories),
	})
}
