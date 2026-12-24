package octopusdeploy_framework

import (
	"context"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/newclient"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/resources"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type gcpOpenIDConnectAccountResource struct {
	*Config
}

var _ resource.Resource = &gcpOpenIDConnectAccountResource{}
var _ resource.ResourceWithImportState = &gcpOpenIDConnectAccountResource{}

func NewGcpOpenIDConnectAccountResource() resource.Resource {
	return &gcpOpenIDConnectAccountResource{}
}

func (r *gcpOpenIDConnectAccountResource) Metadata(_ context.Context, _ resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = util.GetTypeName(schemas.GcpOpenIDConnectAccountResourceName)
}

func (r *gcpOpenIDConnectAccountResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schemas.GcpOpenIDConnectAccountSchema{}.GetResourceSchema()
}

func (r *gcpOpenIDConnectAccountResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.Config = ResourceConfiguration(req, resp)
}

func (r *gcpOpenIDConnectAccountResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	util.Create(ctx, schemas.GcpOpenIDConnectAccountResourceDescription)

	var plan schemas.GcpOpenIDConnectAccountResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	account, err := createGcpOpenIDConnectAccount(r.Client, resolveGcpOpenIDConnectAccountSpaceID(r.Client, plan.SpaceID), expandGcpOpenIDConnectAccount(plan))
	if err != nil {
		resp.Diagnostics.AddError("unable to create GCP OpenID Connect account", err.Error())
		return
	}

	var state schemas.GcpOpenIDConnectAccountResourceModel
	resp.Diagnostics.Append(flattenGcpOpenIDConnectAccount(account, &state)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *gcpOpenIDConnectAccountResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state schemas.GcpOpenIDConnectAccountResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	account, err := getGcpOpenIDConnectAccount(r.Client, resolveGcpOpenIDConnectAccountSpaceID(r.Client, state.SpaceID), state.GetID())
	if err != nil {
		if apiError, ok := err.(*core.APIError); ok && apiError.StatusCode == http.StatusNotFound {
			resp.State.RemoveResource(ctx)
			return
		}

		resp.Diagnostics.AddError("unable to load GCP OpenID Connect account", err.Error())
		return
	}

	if account.AccountType != schemas.GcpOpenIDConnectAccountType {
		resp.Diagnostics.AddError("unable to load GCP OpenID Connect account",
			fmt.Sprintf("account %s is a %s account, which this resource cannot manage", account.ID, account.AccountType))
		return
	}

	var refreshed schemas.GcpOpenIDConnectAccountResourceModel
	resp.Diagnostics.Append(flattenGcpOpenIDConnectAccount(account, &refreshed)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &refreshed)...)
}

func (r *gcpOpenIDConnectAccountResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan schemas.GcpOpenIDConnectAccountResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	account, err := modifyGcpOpenIDConnectAccount(r.Client, resolveGcpOpenIDConnectAccountSpaceID(r.Client, plan.SpaceID), plan.GetID(), expandGcpOpenIDConnectAccount(plan))
	if err != nil {
		resp.Diagnostics.AddError("unable to update GCP OpenID Connect account", err.Error())
		return
	}

	var state schemas.GcpOpenIDConnectAccountResourceModel
	resp.Diagnostics.Append(flattenGcpOpenIDConnectAccount(account, &state)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *gcpOpenIDConnectAccountResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	util.Delete(ctx, schemas.GcpOpenIDConnectAccountResourceDescription)

	var state schemas.GcpOpenIDConnectAccountResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := deleteGcpOpenIDConnectAccount(r.Client, resolveGcpOpenIDConnectAccountSpaceID(r.Client, state.SpaceID), state.GetID()); err != nil {
		resp.Diagnostics.AddError("unable to delete GCP OpenID Connect account", err.Error())
	}
}

func (r *gcpOpenIDConnectAccountResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	// The account is read here rather than left to the read operation so that an
	// account of another type - the accounts endpoints serve all of them from the
	// same routes - is refused instead of read into attributes it does not fill.
	account, err := getGcpOpenIDConnectAccount(r.Client, r.Client.GetSpaceID(), req.ID)
	if err != nil {
		resp.Diagnostics.AddError(
			"unable to import GCP OpenID Connect account",
			fmt.Sprintf("unable to read the account '%s' in the space '%s': %s", req.ID, r.Client.GetSpaceID(), err.Error()),
		)
		return
	}

	if account.AccountType != schemas.GcpOpenIDConnectAccountType {
		resp.Diagnostics.AddError(
			"unable to import GCP OpenID Connect account",
			fmt.Sprintf("the account '%s' is an %s rather than a %s, so it belongs to another resource", account.ID, account.AccountType, schemas.GcpOpenIDConnectAccountType),
		)
		return
	}

	var state schemas.GcpOpenIDConnectAccountResourceModel
	resp.Diagnostics.Append(flattenGcpOpenIDConnectAccount(account, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// gcpOpenIDConnectAccount is the GoogleCloudOidcAccountResource the account
// endpoints return. The go-octopusdeploy accounts package has no type for this
// account and its deserializer drops any account type it does not know, so the
// document is decoded here instead.
type gcpOpenIDConnectAccount struct {
	ID                              string            `json:"Id"`
	Name                            string            `json:"Name"`
	Description                     string            `json:"Description"`
	SpaceID                         string            `json:"SpaceId"`
	Slug                            string            `json:"Slug"`
	TenantedDeploymentParticipation string            `json:"TenantedDeploymentParticipation"`
	EnvironmentIDs                  []string          `json:"EnvironmentIds"`
	TenantIDs                       []string          `json:"TenantIds"`
	TenantTags                      []string          `json:"TenantTags"`
	AccountType                     string            `json:"AccountType"`
	Audience                        string            `json:"Audience"`
	ExecutionSubjectKeys            []string          `json:"DeploymentSubjectKeys"`
	HealthSubjectKeys               []string          `json:"HealthCheckSubjectKeys"`
	AccountTestSubjectKeys          []string          `json:"AccountTestSubjectKeys"`
	CustomClaims                    map[string]string `json:"CustomClaims"`

	// TokenLifetimeSeconds holds a number of seconds but is written and reported
	// as a string, so it is carried as one and converted for the schema.
	TokenLifetimeSeconds string `json:"TokenLifetimeSeconds"`
}

// gcpOpenIDConnectAccountRequest is the body the create and modify endpoints
// accept. The space, the slug and the last modified fields are worked out by
// Octopus from the URL and the stored document, so they are not sent.
type gcpOpenIDConnectAccountRequest struct {
	ID                              string            `json:"Id,omitempty"`
	Name                            string            `json:"Name"`
	AccountType                     string            `json:"AccountType"`
	Audience                        string            `json:"Audience"`
	TokenLifetimeSeconds            string            `json:"TokenLifetimeSeconds"`
	ExecutionSubjectKeys            []string          `json:"DeploymentSubjectKeys"`
	HealthSubjectKeys               []string          `json:"HealthCheckSubjectKeys"`
	AccountTestSubjectKeys          []string          `json:"AccountTestSubjectKeys"`
	CustomClaims                    map[string]string `json:"CustomClaims"`
	Description                     string            `json:"Description"`
	EnvironmentIDs                  []string          `json:"EnvironmentIds"`
	TenantIDs                       []string          `json:"TenantIds"`
	TenantTags                      []string          `json:"TenantTags"`
	TenantedDeploymentParticipation string            `json:"TenantedDeploymentParticipation"`
}

// resolveGcpOpenIDConnectAccountSpaceID falls back to the space the provider
// client is bound to, which Octopus resolves to the default space when the
// provider has no space configured.
func resolveGcpOpenIDConnectAccountSpaceID(client newclient.Client, spaceID types.String) string {
	if !spaceID.IsNull() && !spaceID.IsUnknown() && spaceID.ValueString() != "" {
		return spaceID.ValueString()
	}

	return client.GetSpaceID()
}

func gcpOpenIDConnectAccountsPath(spaceID string) string {
	return fmt.Sprintf("/api/%s/accounts", spaceID)
}

func gcpOpenIDConnectAccountPath(spaceID string, accountID string) string {
	return fmt.Sprintf("%s/%s", gcpOpenIDConnectAccountsPath(spaceID), url.PathEscape(accountID))
}

func createGcpOpenIDConnectAccount(client newclient.Client, spaceID string, request *gcpOpenIDConnectAccountRequest) (*gcpOpenIDConnectAccount, error) {
	return newclient.Post[gcpOpenIDConnectAccount](client.HttpSession(), gcpOpenIDConnectAccountsPath(spaceID), request)
}

func getGcpOpenIDConnectAccount(client newclient.Client, spaceID string, accountID string) (*gcpOpenIDConnectAccount, error) {
	return newclient.Get[gcpOpenIDConnectAccount](client.HttpSession(), gcpOpenIDConnectAccountPath(spaceID, accountID))
}

func modifyGcpOpenIDConnectAccount(client newclient.Client, spaceID string, accountID string, request *gcpOpenIDConnectAccountRequest) (*gcpOpenIDConnectAccount, error) {
	return newclient.Put[gcpOpenIDConnectAccount](client.HttpSession(), gcpOpenIDConnectAccountPath(spaceID, accountID), request)
}

func deleteGcpOpenIDConnectAccount(client newclient.Client, spaceID string, accountID string) error {
	return newclient.Delete(client.HttpSession(), gcpOpenIDConnectAccountPath(spaceID, accountID))
}

// listGcpOpenIDConnectAccounts reads the accounts of a space that are GCP OpenID
// Connect accounts.
//
// The account type is asked for on the way in, although the endpoint only
// honours it under the camel cased parameter name - the snake cased
// account_type that the rest of the API uses is ignored - and it is applied
// again here because a server that does not know the filter answers with every
// account:
//
//	curl -s -H "X-Octopus-ApiKey: $OCTOPUS_API_KEY" \
//	  "$OCTOPUS_URL/api/$SPACE/accounts?accountType=GoogleCloudOidcAccount&take=2147483647" | jq -c '[.Items[].AccountType]' | sort -u
//
//	curl -s -H "X-Octopus-ApiKey: $OCTOPUS_API_KEY" \
//	  "$OCTOPUS_URL/api/$SPACE/accounts?account_type=GoogleCloudOidcAccount&take=2147483647" | jq -c '[.Items[].AccountType]' | sort -u
//
// More than a page is asked for because the endpoint ignores an ids filter
// entirely and its name filter ignores case, so the filters the data source
// offers are applied to the whole result set rather than to one page.
func listGcpOpenIDConnectAccounts(client newclient.Client, spaceID string) ([]*gcpOpenIDConnectAccount, error) {
	path := fmt.Sprintf("%s?skip=0&take=%d&accountType=%s", gcpOpenIDConnectAccountsPath(spaceID), math.MaxInt32, url.QueryEscape(schemas.GcpOpenIDConnectAccountType))

	response, err := newclient.Get[resources.Resources[*gcpOpenIDConnectAccount]](client.HttpSession(), path)
	if err != nil {
		return nil, err
	}

	accounts := make([]*gcpOpenIDConnectAccount, 0, len(response.Items))
	for _, account := range response.Items {
		if account == nil || account.AccountType != schemas.GcpOpenIDConnectAccountType {
			continue
		}

		accounts = append(accounts, account)
	}

	return accounts, nil
}

func expandGcpOpenIDConnectAccount(model schemas.GcpOpenIDConnectAccountResourceModel) *gcpOpenIDConnectAccountRequest {
	request := &gcpOpenIDConnectAccountRequest{
		AccountType:                     schemas.GcpOpenIDConnectAccountType,
		Name:                            model.Name.ValueString(),
		Audience:                        model.Audience.ValueString(),
		TokenLifetimeSeconds:            strconv.FormatInt(model.TokenLifetimeSeconds.ValueInt64(), 10),
		ExecutionSubjectKeys:            util.ExpandStringList(model.ExecutionSubjectKeys),
		HealthSubjectKeys:               util.ExpandStringList(model.HealthSubjectKeys),
		AccountTestSubjectKeys:          util.ExpandStringList(model.AccountTestSubjectKeys),
		CustomClaims:                    util.ConvertAttrStringMapToStringMap(model.CustomClaims.Elements()),
		Description:                     model.Description.ValueString(),
		EnvironmentIDs:                  util.ExpandStringList(model.Environments),
		TenantIDs:                       util.ExpandStringList(model.Tenants),
		TenantTags:                      util.ExpandStringList(model.TenantTags),
		TenantedDeploymentParticipation: model.TenantedDeploymentParticipation.ValueString(),
	}

	// The modify endpoint takes the identifier from the route, but the body is
	// given one as well so that a request cannot be pointed at another account.
	if model.ID.ValueString() != "" {
		request.ID = model.ID.ValueString()
	}

	return request
}

// gcpOpenIDConnectAccountTokenLifetimeSeconds converts the token lifetime Octopus
// reports. A value that is missing is the default Octopus applies, which keeps
// the state aligned with the default the schema applies.
func gcpOpenIDConnectAccountTokenLifetimeSeconds(value string) (int64, error) {
	if strings.TrimSpace(value) == "" {
		return schemas.DefaultGcpOpenIDConnectAccountTokenLifetimeSeconds, nil
	}

	seconds, err := strconv.ParseInt(value, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("the token lifetime '%s' is not a number of seconds", value)
	}

	return seconds, nil
}

func flattenGcpOpenIDConnectAccount(account *gcpOpenIDConnectAccount, model *schemas.GcpOpenIDConnectAccountResourceModel) diag.Diagnostics {
	var diags diag.Diagnostics

	tokenLifetimeSeconds, err := gcpOpenIDConnectAccountTokenLifetimeSeconds(account.TokenLifetimeSeconds)
	if err != nil {
		diags.AddError("unable to read GCP OpenID Connect account", fmt.Sprintf("the account '%s' reports %s", account.ID, err.Error()))
		return diags
	}

	model.ID = types.StringValue(account.ID)
	model.SpaceID = types.StringValue(account.SpaceID)
	model.Slug = types.StringValue(account.Slug)
	model.Name = types.StringValue(account.Name)
	model.Description = types.StringValue(account.Description)
	model.TenantedDeploymentParticipation = types.StringValue(account.TenantedDeploymentParticipation)
	model.Audience = types.StringValue(account.Audience)
	model.TokenLifetimeSeconds = types.Int64Value(tokenLifetimeSeconds)

	model.Environments = util.FlattenStringList(account.EnvironmentIDs)
	model.Tenants = util.FlattenStringList(account.TenantIDs)
	model.TenantTags = util.FlattenStringList(account.TenantTags)
	model.ExecutionSubjectKeys = util.FlattenStringList(account.ExecutionSubjectKeys)
	model.HealthSubjectKeys = util.FlattenStringList(account.HealthSubjectKeys)
	model.AccountTestSubjectKeys = util.FlattenStringList(account.AccountTestSubjectKeys)
	model.CustomClaims = flattenGcpOpenIDConnectAccountCustomClaims(account.CustomClaims)

	return diags
}

// flattenGcpOpenIDConnectAccountCustomClaims gives an empty set of claims the
// empty map the schema defaults to, so that an account without custom claims
// does not read back as a change.
func flattenGcpOpenIDConnectAccountCustomClaims(claims map[string]string) types.Map {
	if len(claims) == 0 {
		return types.MapValueMust(types.StringType, map[string]attr.Value{})
	}

	return types.MapValueMust(types.StringType, util.ConvertMapStringToMapAttrValue(claims))
}

// flattenGcpOpenIDConnectAccountForDataSource reads a document into an element of
// the list the data source returns.
func flattenGcpOpenIDConnectAccountForDataSource(account *gcpOpenIDConnectAccount) (attr.Value, diag.Diagnostics) {
	var model schemas.GcpOpenIDConnectAccountResourceModel
	diags := flattenGcpOpenIDConnectAccount(account, &model)
	if diags.HasError() {
		return types.ObjectNull(schemas.GcpOpenIDConnectAccountObjectType()), diags
	}

	value, diags := types.ObjectValue(schemas.GcpOpenIDConnectAccountObjectType(), map[string]attr.Value{
		"account_test_subject_keys":         model.AccountTestSubjectKeys,
		"audience":                          model.Audience,
		"custom_claims":                     model.CustomClaims,
		"execution_subject_keys":            model.ExecutionSubjectKeys,
		"description":                       model.Description,
		"environments":                      model.Environments,
		"health_subject_keys":               model.HealthSubjectKeys,
		"id":                                model.ID,
		"name":                              model.Name,
		"slug":                              model.Slug,
		"space_id":                          model.SpaceID,
		"tenant_tags":                       model.TenantTags,
		"tenants":                           model.Tenants,
		"tenanted_deployment_participation": model.TenantedDeploymentParticipation,
		"token_lifetime_seconds":            model.TokenLifetimeSeconds,
	})

	return value, diags
}
