package octopusdeploy_framework

import (
	"context"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"strings"
	"time"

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

type userApiKeyResource struct {
	*Config
}

var _ resource.Resource = &userApiKeyResource{}
var _ resource.ResourceWithImportState = &userApiKeyResource{}

func NewUserApiKeyResource() resource.Resource {
	return &userApiKeyResource{}
}

func (r *userApiKeyResource) Metadata(_ context.Context, _ resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = util.GetTypeName(schemas.UserApiKeyResourceName)
}

func (r *userApiKeyResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schemas.UserApiKeySchema{}.GetResourceSchema()
}

func (r *userApiKeyResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.Config = ResourceConfiguration(req, resp)
}

// ImportState takes the user and the key, separated by a colon, because every
// API key endpoint is scoped to a user; the key ID alone cannot be resolved.
func (r *userApiKeyResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	identifiers := strings.Split(req.ID, ":")

	if len(identifiers) != 2 {
		resp.Diagnostics.AddError(
			"Incorrect Import Identifier",
			fmt.Sprintf("Expected import identifier with format: UserId:ApiKeyID (e.g. Users-123:apikeys-8KgutjEQjDoASzht2sx3BqQ4ElM). Got: %q", req.ID),
		)
		return
	}

	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("user_id"), identifiers[0])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), identifiers[1])...)
}

func (r *userApiKeyResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	util.Create(ctx, schemas.UserApiKeyResourceDescription)

	var plan schemas.UserApiKeyResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	userID := plan.UserID.ValueString()

	// Octopus answers the generation endpoint with the value of the key, which
	// it never returns again, and with the document it holds before that
	// document has been written. The document is read back below so that the
	// state carries what Octopus stored rather than what the generation
	// response happened to report.
	generated, err := generateUserApiKey(r.Client, userID, userApiKeyCreateRequestBody(&plan))
	if err != nil {
		resp.Diagnostics.AddError("unable to create user API key", err.Error())
		return
	}

	// The key works from now on, so it must not be lost when the read fails
	recordCreatedEntity(ctx, resp, generated.ID, "")
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("user_id"), userID)...)

	key, err := getUserApiKey(r.Client, userID, generated.ID)
	if err != nil {
		resp.Diagnostics.AddError("unable to create user API key", fmt.Sprintf("the key was generated but Octopus could not read it back: %s", err.Error()))
		return
	}

	if key == nil {
		resp.Diagnostics.AddError("unable to create user API key", fmt.Sprintf("Octopus generated the key '%s' but no longer reports it", generated.ID))
		return
	}

	var state schemas.UserApiKeyResourceModel
	flattenUserApiKey(key, &state)
	state.APIKey = types.StringValue(generated.APIKey)

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *userApiKeyResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state schemas.UserApiKeyResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	key, err := getUserApiKey(r.Client, state.UserID.ValueString(), state.GetID())
	if err != nil {
		if apiError, ok := err.(*core.APIError); ok && apiError.StatusCode == http.StatusNotFound {
			resp.State.RemoveResource(ctx)
			return
		}

		if userApiKeyBelongsToOtherUser(err) {
			// Octopus answers a key addressed under the wrong user with a
			// 400, not a 404, and the key still exists under its own user.
			// Removing it from state here would recreate it and orphan the
			// original, so the mismatch is reported instead.
			resp.Diagnostics.AddError("user API key belongs to a different user",
				fmt.Sprintf("the key %q does not belong to user %q; check the user_id in the state, for example after an import with the wrong user", state.GetID(), state.UserID.ValueString()))
			return
		}

		resp.Diagnostics.AddError("unable to load user API key", err.Error())
		return
	}

	if key == nil {
		resp.State.RemoveResource(ctx)
		return
	}

	var refreshed schemas.UserApiKeyResourceModel
	flattenUserApiKey(key, &refreshed)

	// The value of a key is available only when it is generated, so the state
	// of this resource is the only place it is kept. A key that was imported
	// has no value to keep, which is what the hint it carries identifies.
	refreshed.APIKey = state.APIKey

	resp.Diagnostics.Append(resp.State.Set(ctx, &refreshed)...)
}

func (r *userApiKeyResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	// An API key belongs to its user, and its purpose, expiry and actor type are
	// recorded when it is generated, so Octopus has no endpoint that changes any
	// of them; the schema replaces the key instead.
	resp.Diagnostics.AddError(
		"update not supported",
		"a user API key cannot be updated; every change to its user, purpose, expiry or actor type replaces it with a newly generated key",
	)
}

func (r *userApiKeyResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	util.Delete(ctx, schemas.UserApiKeyResourceDescription)

	var state schemas.UserApiKeyResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := deleteUserApiKey(r.Client, state.UserID.ValueString(), state.GetID()); err != nil {
		if apiError, ok := err.(*core.APIError); ok && apiError.StatusCode == http.StatusNotFound {
			return
		}

		if userApiKeyBelongsToOtherUser(err) {
			resp.Diagnostics.AddError("user API key belongs to a different user",
				fmt.Sprintf("the key %q does not belong to user %q and was not deleted; check the user_id in the state, for example after an import with the wrong user", state.GetID(), state.UserID.ValueString()))
			return
		}

		resp.Diagnostics.AddError("unable to delete user API key", err.Error())
	}
}

// userApiKey is the ApiKeyResource the API key endpoints report. Keys belong to
// a user rather than to a space, and the value of the key is reported as a
// sensitive value that names only whether one is stored, because Octopus
// reports the prefix of a key it can no longer show.
type userApiKey struct {
	ID                string            `json:"Id"`
	Purpose           string            `json:"Purpose"`
	UserID            string            `json:"UserId"`
	ApiKey            *userApiKeySecret `json:"ApiKey"`
	Created           *string           `json:"Created"`
	Expires           *string           `json:"Expires"`
	LastUsedTimeStamp *string           `json:"LastUsedTimeStamp"`
	IsLastUsedKnown   bool              `json:"IsLastUsedTimestampKnown"`
	ActorType         string            `json:"ActorType"`
	AccessLevel       string            `json:"AccessLevel"`
}

// userApiKeySecret is the SensitiveValue Octopus reports in place of the value
// of a key. The hint is the prefix of the value, which is how a key whose value
// is gone is told apart from another.
type userApiKeySecret struct {
	HasValue bool    `json:"HasValue"`
	NewValue *string `json:"NewValue"`
	Hint     string  `json:"Hint"`
}

// userApiKeyCreated is the ApiKeyCreatedResource the generation endpoint
// answers with. Its key is the value of the key itself, which is the only time
// Octopus gives it, and it carries no access level because the access level of
// a generated key is decided by Octopus.
type userApiKeyCreated struct {
	ID        string  `json:"Id"`
	Purpose   string  `json:"Purpose"`
	UserID    string  `json:"UserId"`
	APIKey    string  `json:"ApiKey"`
	Created   *string `json:"Created"`
	Expires   *string `json:"Expires"`
	ActorType string  `json:"ActorType"`
}

// userApiKeyCreateRequest is the body the generation endpoint accepts. The user
// comes from the path, so the body carries only what the key is generated with;
// a property that is left out is one Octopus decides for itself, which is why
// these are pointers rather than empty values.
type userApiKeyCreateRequest struct {
	Purpose   *string `json:"Purpose,omitempty"`
	Expires   *string `json:"Expires,omitempty"`
	ActorType *string `json:"ActorType,omitempty"`
}

// userApiKeyList is the envelope the collection of a user's keys is reported
// in.
type userApiKeyList struct {
	Items []*userApiKey `json:"Items"`
}

func userApiKeysPath(userID string) string {
	return fmt.Sprintf("/api/users/%s/apikeys", url.PathEscape(userID))
}

// userApiKeyPath addresses one key of one user. Both identifiers are allocated
// by Octopus, so neither needs escaping beyond the path separator the API itself
// reserves.
func userApiKeyPath(userID string, id string) string {
	return fmt.Sprintf("%s/%s", userApiKeysPath(userID), url.PathEscape(id))
}

// generateUserApiKey generates a key for a user, answering with the response
// that carries its value.
func generateUserApiKey(client newclient.Client, userID string, request *userApiKeyCreateRequest) (*userApiKeyCreated, error) {
	return newclient.Post[userApiKeyCreated](client.HttpSession(), userApiKeysPath(userID), request)
}

// getUserApiKey reads one key of one user. Octopus answers a key addressed
// under the wrong user with a 400 saying it does not belong to that user,
// rather than with the 404 it answers for a key that does not exist at all.
func getUserApiKey(client newclient.Client, userID string, id string) (*userApiKey, error) {
	return newclient.Get[userApiKey](client.HttpSession(), userApiKeyPath(userID, id))
}

// userApiKeyBelongsToOtherUser reports whether an error is Octopus refusing
// to address a key under a user it does not belong to.
func userApiKeyBelongsToOtherUser(err error) bool {
	apiError, ok := err.(*core.APIError)
	if !ok || apiError.StatusCode != http.StatusBadRequest {
		return false
	}

	for _, message := range apiError.Errors {
		if strings.Contains(message, "does not belong to the specified user") {
			return true
		}
	}

	return false
}

func deleteUserApiKey(client newclient.Client, userID string, id string) error {
	return newclient.Delete(client.HttpSession(), userApiKeyPath(userID, id))
}

// listUserApiKeys reads every key a user holds. The collection endpoint filters
// a purpose by substring and has no filter by ID at all, so callers that filter
// anything else read the whole collection and narrow the result themselves.
func listUserApiKeys(client newclient.Client, userID string) ([]*userApiKey, error) {
	path := fmt.Sprintf("%s?skip=0&take=%d", userApiKeysPath(userID), math.MaxInt32)

	response, err := newclient.Get[userApiKeyList](client.HttpSession(), path)
	if err != nil {
		return nil, err
	}

	return response.Items, nil
}

// userApiKeyCreateRequestBody composes what a resource asks Octopus to generate a
// key with. An attribute that names nothing is left out of the request entirely,
// which is how Octopus is told to use the default it is configured with; a
// property that is present but empty is a different instruction to it.
func userApiKeyCreateRequestBody(model *schemas.UserApiKeyResourceModel) *userApiKeyCreateRequest {
	return &userApiKeyCreateRequest{
		Purpose:   userApiKeyStringValue(model.Purpose),
		Expires:   userApiKeyStringValue(model.Expires),
		ActorType: userApiKeyStringValue(model.ActorType),
	}
}

// flattenUserApiKey copies what Octopus reports about a key into a resource
// model. The value of the key is not part of what Octopus reports, so the model
// keeps the one it already holds.
func flattenUserApiKey(key *userApiKey, model *schemas.UserApiKeyResourceModel) {
	model.ID = types.StringValue(key.ID)
	model.UserID = types.StringValue(key.UserID)
	model.Purpose = types.StringValue(key.Purpose)
	model.ActorType = types.StringValue(key.ActorType)
	model.AccessLevel = types.StringValue(key.AccessLevel)
	model.Created = userApiKeyTimestamp(key.Created)
	model.Expires = userApiKeyTimestamp(key.Expires)
	model.LastUsed = userApiKeyTimestamp(key.LastUsedTimeStamp)
	model.IsLastUsedKnown = types.BoolValue(key.IsLastUsedKnown)

	if key.ApiKey == nil {
		model.Hint = types.StringNull()
		return
	}

	model.Hint = types.StringValue(key.ApiKey.Hint)
}

// flattenUserApiKeyForDataSource makes one element of the list the data source
// exposes. The value of a key is never reported, so the hint is what tells one
// key from another.
func flattenUserApiKeyForDataSource(key *userApiKey) (attr.Value, diag.Diagnostics) {
	hint := types.StringNull()
	if key.ApiKey != nil {
		hint = types.StringValue(key.ApiKey.Hint)
	}

	value, diags := types.ObjectValue(schemas.UserApiKeyObjectType(), map[string]attr.Value{
		"access_level":                 types.StringValue(key.AccessLevel),
		"actor_type":                   types.StringValue(key.ActorType),
		"created":                      userApiKeyTimestamp(key.Created),
		"expires":                      userApiKeyTimestamp(key.Expires),
		"hint":                         hint,
		"id":                           types.StringValue(key.ID),
		"is_last_used_timestamp_known": types.BoolValue(key.IsLastUsedKnown),
		"last_used":                    userApiKeyTimestamp(key.LastUsedTimeStamp),
		"purpose":                      types.StringValue(key.Purpose),
		"user_id":                      types.StringValue(key.UserID),
	})

	return value, diags
}

// userApiKeyStringValue reads a configured string, answering nil for the null
// and unknown values that have no counterpart in the request.
func userApiKeyStringValue(value types.String) *string {
	if value.IsNull() || value.IsUnknown() {
		return nil
	}

	result := value.ValueString()
	return &result
}

// userApiKeyTimestamp reduces one of the timestamps Octopus reports to the RFC
// 3339 form the attributes of this resource are kept in. Octopus reports whole
// seconds with a millisecond field and a numeric offset, either of which would
// otherwise leave a refreshed state disagreeing with the value an author wrote.
// A timestamp Octopus reports in a form the provider does not recognise is kept
// as it arrived rather than dropped, because it is still what identifies when
// the key was created or expires.
func userApiKeyTimestamp(value *string) types.String {
	if value == nil {
		return types.StringNull()
	}

	parsed, err := time.Parse(time.RFC3339, *value)
	if err != nil {
		return types.StringValue(*value)
	}

	return types.StringValue(parsed.UTC().Format(time.RFC3339))
}
