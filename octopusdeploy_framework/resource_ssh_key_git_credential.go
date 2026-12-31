package octopusdeploy_framework

import (
	"context"
	"fmt"
	"math"
	"net/http"
	"net/url"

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

// sshKeyGitCredentialType is the discriminator Octopus uses for SSH key
// credential details, on the way in (Details.Type) and on the way out.
const sshKeyGitCredentialType = "SshKey"

type sshKeyGitCredentialResource struct {
	*Config
}

var _ resource.Resource = &sshKeyGitCredentialResource{}
var _ resource.ResourceWithImportState = &sshKeyGitCredentialResource{}
var _ resource.ResourceWithValidateConfig = &sshKeyGitCredentialResource{}

func NewSshKeyGitCredentialResource() resource.Resource {
	return &sshKeyGitCredentialResource{}
}

func (r *sshKeyGitCredentialResource) Metadata(_ context.Context, _ resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = util.GetTypeName(schemas.SshKeyGitCredentialResourceName)
}

func (r *sshKeyGitCredentialResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schemas.SshKeyGitCredentialSchema{}.GetResourceSchema()
}

func (r *sshKeyGitCredentialResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.Config = ResourceConfiguration(req, resp)
}

func (r *sshKeyGitCredentialResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	importFromTriggerSpace(ctx, req, resp, "id", "GitCredentialId", "GitCredentials-1")
}

// ValidateConfig refuses the two shapes of repository restrictions Octopus
// cannot store: an enabled restriction with an empty allow list, and a
// disabled one that still names repositories, because Octopus discards the
// list and the configuration can never converge.
func (r *sshKeyGitCredentialResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var config schemas.SshKeyGitCredentialResourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	validateSshKeyGitCredentialRestrictions(config.RepositoryRestrictions, resp)
	validateSshKeyGitCredentialPrivateKey(&config.PlatformHubSshKeyGitCredentialResourceModel, resp)
}

func validateSshKeyGitCredentialPrivateKey(model *schemas.PlatformHubSshKeyGitCredentialResourceModel, resp *resource.ValidateConfigResponse) {
	if model == nil || model.PrivateKey.IsNull() || model.PrivateKey.IsUnknown() {
		return
	}
	passphrase := ""
	if !model.Passphrase.IsNull() && !model.Passphrase.IsUnknown() {
		passphrase = model.Passphrase.ValueString()
	}
	if problem := schemas.SshKeyPrivateKeyProblem(model.PrivateKey.ValueString(), passphrase); problem != "" {
		resp.Diagnostics.AddAttributeError(path.Root("private_key"), "Invalid SSH key private key", problem)
	}
}

func validateSshKeyGitCredentialRestrictions(restrictions *schemas.SshKeyGitCredentialRepositoryRestrictionsModel, resp *resource.ValidateConfigResponse) {
	if restrictions == nil ||
		restrictions.Enabled.IsNull() || restrictions.Enabled.IsUnknown() ||
		restrictions.AllowedRepositories.IsNull() || restrictions.AllowedRepositories.IsUnknown() {
		return
	}
	if problem := schemas.GitCredentialRestrictionsProblem(restrictions.Enabled.ValueBool(), len(restrictions.AllowedRepositories.Elements())); problem != "" {
		resp.Diagnostics.AddAttributeError(path.Root("repository_restrictions"), "Invalid repository restrictions", problem)
	}
}

func (r *sshKeyGitCredentialResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	util.Create(ctx, schemas.SshKeyGitCredentialResourceDescription)

	var plan schemas.SshKeyGitCredentialResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	spaceID := resolveSshKeyGitCredentialSpaceID(r.Client, plan.SpaceID)
	created, err := newclient.Post[sshKeyGitCredentialCreateResponse](r.Client.HttpSession(), sshKeyGitCredentialsPath(spaceID),
		newSshKeyGitCredentialCreateRequest(&plan.PlatformHubSshKeyGitCredentialResourceModel))
	if err != nil {
		resp.Diagnostics.AddError("unable to create SSH key Git credential", err.Error())
		return
	}

	recordCreatedEntity(ctx, resp, created.ID, spaceID)

	credential, err := getSshKeyGitCredential(r.Client, spaceID, created.ID)
	if err != nil {
		resp.Diagnostics.AddError("unable to load the created SSH key Git credential", err.Error())
		return
	}

	resp.Diagnostics.Append(flattenSshKeyGitCredential(ctx, credential, &plan.PlatformHubSshKeyGitCredentialResourceModel)...)
	plan.SpaceID = types.StringValue(credential.SpaceID)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *sshKeyGitCredentialResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state schemas.SshKeyGitCredentialResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// An imported credential has no space until it is read, so the provider's
	// space is the one it is looked up in.
	spaceID := resolveSshKeyGitCredentialSpaceID(r.Client, state.SpaceID)
	credential, err := getSshKeyGitCredential(r.Client, spaceID, state.ID.ValueString())
	if err != nil {
		if isSshKeyGitCredentialNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("unable to load SSH key Git credential", err.Error())
		return
	}

	resp.Diagnostics.Append(flattenSshKeyGitCredential(ctx, credential, &state.PlatformHubSshKeyGitCredentialResourceModel)...)
	state.SpaceID = types.StringValue(credential.SpaceID)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *sshKeyGitCredentialResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	util.Update(ctx, schemas.SshKeyGitCredentialResourceDescription)

	var plan schemas.SshKeyGitCredentialResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	spaceID := resolveSshKeyGitCredentialSpaceID(r.Client, plan.SpaceID)
	id := plan.ID.ValueString()
	if _, err := newclient.Put[sshKeyGitCredentialModifyResponse](r.Client.HttpSession(), sshKeyGitCredentialModifyPath(spaceID, id),
		newSshKeyGitCredentialModifyRequest(id, &plan.PlatformHubSshKeyGitCredentialResourceModel)); err != nil {
		resp.Diagnostics.AddError("unable to update SSH key Git credential", err.Error())
		return
	}

	credential, err := getSshKeyGitCredential(r.Client, spaceID, id)
	if err != nil {
		resp.Diagnostics.AddError("unable to load the updated SSH key Git credential", err.Error())
		return
	}

	resp.Diagnostics.Append(flattenSshKeyGitCredential(ctx, credential, &plan.PlatformHubSshKeyGitCredentialResourceModel)...)
	plan.SpaceID = types.StringValue(credential.SpaceID)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *sshKeyGitCredentialResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	util.Delete(ctx, schemas.SshKeyGitCredentialResourceDescription)

	var state schemas.SshKeyGitCredentialResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	spaceID := resolveSshKeyGitCredentialSpaceID(r.Client, state.SpaceID)
	if err := newclient.Delete(r.Client.HttpSession(), sshKeyGitCredentialPath(spaceID, state.ID.ValueString())); err != nil {
		if isSshKeyGitCredentialNotFound(err) {
			return
		}
		resp.Diagnostics.AddError("unable to delete SSH key Git credential", err.Error())
	}
}

// ---- wire types ---------------------------------------------------------------
//
// The go-octopusdeploy client models only username/password credentials, so
// these mirror the V2 contracts in the Octopus source:
// CreateGitCredentialCommandV2 / ModifyGitCredentialCommandV2 (space) and
// CreatePlatformHubGitCredentialCommandV2 / ModifyPlatformHubGitCredentialCommandV2
// (Platform Hub) for requests, GitCredentialResourceV2 /
// PlatformHubGitCredentialResourceV2 for responses. Both families share the
// details and restrictions shapes.

type sshKeyGitCredentialRepositoryRestrictions struct {
	Enabled             bool     `json:"Enabled"`
	AllowedRepositories []string `json:"AllowedRepositories"`
}

// sshKeyGitCredentialDetailsRequest is NewSshKeyGitCredentialDetailsV2 on create
// and ModifySshKeyGitCredentialDetailsV2 on modify; the two carry the same
// fields. Octopus decrypts the key with the passphrase and stores only the
// decrypted key, so the passphrase is sent whenever the key is.
type sshKeyGitCredentialDetailsRequest struct {
	Type       string               `json:"Type"`
	Username   string               `json:"Username"`
	PrivateKey *core.SensitiveValue `json:"PrivateKey"`
	Passphrase *core.SensitiveValue `json:"Passphrase,omitempty"`
	KeyName    string               `json:"KeyName"`
}

// sshKeyGitCredentialRequest is the body of the create and modify endpoints.
// SetAuthorAsCommitter is deliberately absent: it is behind a feature toggle,
// create defaults it to false and modify leaves it as it is when omitted.
type sshKeyGitCredentialRequest struct {
	ID                     string                                     `json:"Id,omitempty"`
	Name                   string                                     `json:"Name"`
	Description            string                                     `json:"Description"`
	Details                *sshKeyGitCredentialDetailsRequest         `json:"Details"`
	RepositoryRestrictions *sshKeyGitCredentialRepositoryRestrictions `json:"RepositoryRestrictions"`
}

type sshKeyGitCredentialCreateResponse struct {
	ID string `json:"Id"`
}

// sshKeyGitCredentialModifyResponse is ModifyGitCredentialResponseV2, which is
// empty; the credential is read back afterwards.
type sshKeyGitCredentialModifyResponse struct{}

// sshKeyGitCredentialDetails is GitCredentialDetailsResourceV2. Only the SSH key
// variant carries KeyName and PrivateKeyFingerprint; the private key comes back
// as a SensitiveValue with no value.
type sshKeyGitCredentialDetails struct {
	Type                  string  `json:"Type"`
	Username              *string `json:"Username"`
	KeyName               *string `json:"KeyName"`
	PrivateKeyFingerprint *string `json:"PrivateKeyFingerprint"`
}

// sshKeyGitCredential is GitCredentialResourceV2 or, without a space,
// PlatformHubGitCredentialResourceV2.
type sshKeyGitCredential struct {
	ID                     string                                     `json:"Id"`
	SpaceID                string                                     `json:"SpaceId"`
	Name                   string                                     `json:"Name"`
	Description            *string                                    `json:"Description"`
	Details                *sshKeyGitCredentialDetails                `json:"Details"`
	RepositoryRestrictions *sshKeyGitCredentialRepositoryRestrictions `json:"RepositoryRestrictions"`
}

func (c *sshKeyGitCredential) isSshKey() bool {
	return c != nil && c.Details != nil && c.Details.Type == sshKeyGitCredentialType
}

// sshKeyGitCredentialByIDResponse is GetGitCredentialByIdResponseV2, which wraps
// the credential. The Platform Hub endpoint answers with the credential itself.
type sshKeyGitCredentialByIDResponse struct {
	GitCredential *sshKeyGitCredential `json:"GitCredential"`
}

// sshKeyGitCredentialPage is PaginatedCollection<T>.
type sshKeyGitCredentialPage struct {
	Items        []*sshKeyGitCredential `json:"Items"`
	TotalResults int                    `json:"TotalResults"`
}

// ---- paths --------------------------------------------------------------------

func resolveSshKeyGitCredentialSpaceID(client newclient.Client, spaceID types.String) string {
	if !spaceID.IsNull() && !spaceID.IsUnknown() && spaceID.ValueString() != "" {
		return spaceID.ValueString()
	}
	return client.GetSpaceID()
}

// sshKeyGitCredentialsPath is the V2 collection: create and list.
func sshKeyGitCredentialsPath(spaceID string) string {
	return fmt.Sprintf("/api/%s/git-credentials/v2", spaceID)
}

// sshKeyGitCredentialPath addresses one credential on the unversioned route,
// which is the only route the delete endpoint has.
func sshKeyGitCredentialPath(spaceID string, id string) string {
	return fmt.Sprintf("/api/%s/git-credentials/%s", spaceID, url.PathEscape(id))
}

// sshKeyGitCredentialModifyPath is the V2 route of one credential: read and modify.
func sshKeyGitCredentialModifyPath(spaceID string, id string) string {
	return sshKeyGitCredentialPath(spaceID, id) + "/v2"
}

func platformHubSshKeyGitCredentialsPath() string {
	return "/api/platformhub/git-credentials/v2"
}

func platformHubSshKeyGitCredentialPath(id string) string {
	return fmt.Sprintf("/api/platformhub/git-credentials/%s", url.PathEscape(id))
}

func platformHubSshKeyGitCredentialModifyPath(id string) string {
	return platformHubSshKeyGitCredentialPath(id) + "/v2"
}

// ---- client calls -------------------------------------------------------------

// errSshKeyGitCredentialWrongType is returned when an ID names a credential of
// another type, such as an imported username/password credential.
type errSshKeyGitCredentialWrongType struct {
	id      string
	gotType string
}

func (e *errSshKeyGitCredentialWrongType) Error() string {
	return fmt.Sprintf("the Git credential %s authenticates with %q, not an SSH key; manage it with octopusdeploy_git_credential or octopusdeploy_platform_hub_git_credential instead", e.id, e.gotType)
}

func getSshKeyGitCredential(client newclient.Client, spaceID string, id string) (*sshKeyGitCredential, error) {
	response, err := newclient.Get[sshKeyGitCredentialByIDResponse](client.HttpSession(), sshKeyGitCredentialModifyPath(spaceID, id))
	if err != nil {
		return nil, err
	}
	return requireSshKeyGitCredential(id, response.GitCredential)
}

func getPlatformHubSshKeyGitCredential(client newclient.Client, id string) (*sshKeyGitCredential, error) {
	credential, err := newclient.Get[sshKeyGitCredential](client.HttpSession(), platformHubSshKeyGitCredentialModifyPath(id))
	if err != nil {
		return nil, err
	}
	return requireSshKeyGitCredential(id, credential)
}

func requireSshKeyGitCredential(id string, credential *sshKeyGitCredential) (*sshKeyGitCredential, error) {
	if credential == nil {
		return nil, &core.APIError{StatusCode: http.StatusNotFound, ErrorMessage: fmt.Sprintf("Git credential %s was not found", id)}
	}
	if !credential.isSshKey() {
		gotType := ""
		if credential.Details != nil {
			gotType = credential.Details.Type
		}
		return nil, &errSshKeyGitCredentialWrongType{id: id, gotType: gotType}
	}
	return credential, nil
}

// listSshKeyGitCredentials reads every credential of a space and keeps the SSH
// key ones. The endpoint filters by partial name only, so callers needing any
// other filter apply it to this result.
func listSshKeyGitCredentials(client newclient.Client, spaceID string, partialName string) ([]*sshKeyGitCredential, error) {
	return listSshKeyGitCredentialPage(client, sshKeyGitCredentialsPath(spaceID), partialName)
}

func listPlatformHubSshKeyGitCredentials(client newclient.Client, partialName string) ([]*sshKeyGitCredential, error) {
	return listSshKeyGitCredentialPage(client, platformHubSshKeyGitCredentialsPath(), partialName)
}

func listSshKeyGitCredentialPage(client newclient.Client, collectionPath string, partialName string) ([]*sshKeyGitCredential, error) {
	response, err := newclient.Get[sshKeyGitCredentialPage](client.HttpSession(), sshKeyGitCredentialListPath(collectionPath, partialName))
	if err != nil {
		return nil, err
	}
	return onlySshKeyGitCredentials(response.Items), nil
}

func sshKeyGitCredentialListPath(collectionPath string, partialName string) string {
	query := url.Values{}
	query.Set("skip", "0")
	query.Set("take", fmt.Sprintf("%d", math.MaxInt32))
	if partialName != "" {
		query.Set("name", partialName)
	}
	return collectionPath + "?" + query.Encode()
}

func onlySshKeyGitCredentials(credentials []*sshKeyGitCredential) []*sshKeyGitCredential {
	filtered := make([]*sshKeyGitCredential, 0, len(credentials))
	for _, credential := range credentials {
		if credential.isSshKey() {
			filtered = append(filtered, credential)
		}
	}
	return filtered
}

func isSshKeyGitCredentialNotFound(err error) bool {
	if apiError, ok := err.(*core.APIError); ok {
		return apiError.StatusCode == http.StatusNotFound
	}
	return false
}

// ---- expand / flatten ---------------------------------------------------------

func newSshKeyGitCredentialCreateRequest(model *schemas.PlatformHubSshKeyGitCredentialResourceModel) *sshKeyGitCredentialRequest {
	return &sshKeyGitCredentialRequest{
		Name:                   model.Name.ValueString(),
		Description:            model.Description.ValueString(),
		Details:                expandSshKeyGitCredentialDetails(model),
		RepositoryRestrictions: expandSshKeyGitCredentialRepositoryRestrictions(model.RepositoryRestrictions),
	}
}

// newSshKeyGitCredentialModifyRequest always sends the key. Octopus never
// returns it, so the provider cannot tell whether the configured key differs
// from the stored one, and replacing it with itself is harmless.
func newSshKeyGitCredentialModifyRequest(id string, model *schemas.PlatformHubSshKeyGitCredentialResourceModel) *sshKeyGitCredentialRequest {
	request := newSshKeyGitCredentialCreateRequest(model)
	request.ID = id
	return request
}

func expandSshKeyGitCredentialDetails(model *schemas.PlatformHubSshKeyGitCredentialResourceModel) *sshKeyGitCredentialDetailsRequest {
	details := &sshKeyGitCredentialDetailsRequest{
		Type:       sshKeyGitCredentialType,
		Username:   model.Username.ValueString(),
		PrivateKey: core.NewSensitiveValue(model.PrivateKey.ValueString()),
		KeyName:    model.KeyName.ValueString(),
	}
	if !model.Passphrase.IsNull() && !model.Passphrase.IsUnknown() && model.Passphrase.ValueString() != "" {
		details.Passphrase = core.NewSensitiveValue(model.Passphrase.ValueString())
	}
	return details
}

// expandSshKeyGitCredentialRepositoryRestrictions always sends a value: modify
// leaves restrictions untouched when they are omitted, which would keep a list
// the configuration removed.
func expandSshKeyGitCredentialRepositoryRestrictions(model *schemas.SshKeyGitCredentialRepositoryRestrictionsModel) *sshKeyGitCredentialRepositoryRestrictions {
	restrictions := &sshKeyGitCredentialRepositoryRestrictions{AllowedRepositories: []string{}}
	if model == nil {
		return restrictions
	}

	restrictions.Enabled = model.Enabled.ValueBool()
	if !model.AllowedRepositories.IsNull() && !model.AllowedRepositories.IsUnknown() {
		for _, element := range model.AllowedRepositories.Elements() {
			if value, ok := element.(types.String); ok {
				restrictions.AllowedRepositories = append(restrictions.AllowedRepositories, value.ValueString())
			}
		}
	}
	return restrictions
}

// flattenSshKeyGitCredential copies what Octopus returns into the model. The
// private key and passphrase are never returned, so they keep whatever the
// model holds: the configured values after an apply, nothing after an import.
func flattenSshKeyGitCredential(ctx context.Context, credential *sshKeyGitCredential, model *schemas.PlatformHubSshKeyGitCredentialResourceModel) diag.Diagnostics {
	model.ID = types.StringValue(credential.ID)
	model.Name = types.StringValue(credential.Name)
	model.Description = types.StringValue(sshKeyCredentialString(credential.Description))
	model.Username = types.StringValue(sshKeyCredentialString(credential.Details.Username))
	model.KeyName = types.StringValue(sshKeyCredentialString(credential.Details.KeyName))
	model.PrivateKeyFingerprint = types.StringValue(sshKeyCredentialString(credential.Details.PrivateKeyFingerprint))

	restrictions, diags := flattenSshKeyGitCredentialRepositoryRestrictions(ctx, credential.RepositoryRestrictions)
	model.RepositoryRestrictions = restrictions
	return diags
}

func flattenSshKeyGitCredentialRepositoryRestrictions(ctx context.Context, restrictions *sshKeyGitCredentialRepositoryRestrictions) (*schemas.SshKeyGitCredentialRepositoryRestrictionsModel, diag.Diagnostics) {
	if restrictions == nil {
		return &schemas.SshKeyGitCredentialRepositoryRestrictionsModel{
			Enabled:             types.BoolValue(false),
			AllowedRepositories: types.SetValueMust(types.StringType, []attr.Value{}),
		}, nil
	}

	allowed := restrictions.AllowedRepositories
	if allowed == nil {
		allowed = []string{}
	}
	set, diags := types.SetValueFrom(ctx, types.StringType, allowed)
	return &schemas.SshKeyGitCredentialRepositoryRestrictionsModel{
		Enabled:             types.BoolValue(restrictions.Enabled),
		AllowedRepositories: set,
	}, diags
}

// flattenSshKeyGitCredentialForDataSource builds one element of a data
// source's list. It carries no key material: Octopus returns none, and the
// element type has no attribute for it.
func flattenSshKeyGitCredentialForDataSource(ctx context.Context, credential *sshKeyGitCredential, spaceScoped bool) (attr.Value, diag.Diagnostics) {
	var diags diag.Diagnostics

	restrictions, restrictionDiags := flattenSshKeyGitCredentialRepositoryRestrictions(ctx, credential.RepositoryRestrictions)
	diags.Append(restrictionDiags...)
	restrictionsValue, objectDiags := types.ObjectValue(schemas.SshKeyGitCredentialRepositoryRestrictionsObjectType(), map[string]attr.Value{
		"enabled":              restrictions.Enabled,
		"allowed_repositories": restrictions.AllowedRepositories,
	})
	diags.Append(objectDiags...)

	values := map[string]attr.Value{
		"id":                      types.StringValue(credential.ID),
		"name":                    types.StringValue(credential.Name),
		"description":             types.StringValue(sshKeyCredentialString(credential.Description)),
		"username":                types.StringValue(sshKeyCredentialString(credential.Details.Username)),
		"key_name":                types.StringValue(sshKeyCredentialString(credential.Details.KeyName)),
		"private_key_fingerprint": types.StringValue(sshKeyCredentialString(credential.Details.PrivateKeyFingerprint)),
		"repository_restrictions": restrictionsValue,
	}
	if spaceScoped {
		values["space_id"] = types.StringValue(credential.SpaceID)
	}

	value, valueDiags := types.ObjectValue(schemas.SshKeyGitCredentialObjectType(spaceScoped), values)
	diags.Append(valueDiags...)
	return value, diags
}

func sshKeyCredentialString(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}
