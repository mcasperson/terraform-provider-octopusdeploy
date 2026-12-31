package octopusdeploy_framework

import (
	"context"
	"fmt"
	"strconv"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/newclient"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal/errors"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type platformHubGcpOpenIDConnectAccountResource struct {
	*Config
}

var _ resource.Resource = &platformHubGcpOpenIDConnectAccountResource{}
var _ resource.ResourceWithImportState = &platformHubGcpOpenIDConnectAccountResource{}

func NewPlatformHubGcpOpenIDConnectAccountResource() resource.Resource {
	return &platformHubGcpOpenIDConnectAccountResource{}
}

func (r *platformHubGcpOpenIDConnectAccountResource) Metadata(_ context.Context, _ resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = util.GetTypeName(schemas.PlatformHubGcpOpenIDConnectAccountResourceName)
}

func (r *platformHubGcpOpenIDConnectAccountResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schemas.PlatformHubGcpOpenIDConnectAccountSchema{}.GetResourceSchema()
}

func (r *platformHubGcpOpenIDConnectAccountResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.Config = ResourceConfiguration(req, resp)
}

func (r *platformHubGcpOpenIDConnectAccountResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	util.Create(ctx, schemas.PlatformHubGcpOpenIDConnectAccountResourceDescription)

	var plan schemas.PlatformHubGcpOpenIDConnectAccountModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id, err := createPlatformHubAccount(r.Client, expandPlatformHubGcpOpenIDConnectAccount(plan, false))
	if err != nil {
		resp.Diagnostics.AddError("unable to create "+schemas.PlatformHubGcpOpenIDConnectAccountResourceDescription, err.Error())
		return
	}

	// The account exists in Octopus from here on, so it stays in the state even if the
	// read below fails; otherwise nothing would remove it and the next apply would fail
	// because the name is taken.
	recordCreatedEntity(ctx, resp, id, "")

	account, err := getPlatformHubAccount[platformHubGcpOpenIDConnectAccount](r.Client, id)
	if err != nil {
		resp.Diagnostics.AddError("unable to read "+schemas.PlatformHubGcpOpenIDConnectAccountResourceDescription+" after creating it", err.Error())
		return
	}

	var state schemas.PlatformHubGcpOpenIDConnectAccountModel
	resp.Diagnostics.Append(flattenPlatformHubGcpOpenIDConnectAccount(account, &state)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *platformHubGcpOpenIDConnectAccountResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state schemas.PlatformHubGcpOpenIDConnectAccountModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	account, err := getPlatformHubAccount[platformHubGcpOpenIDConnectAccount](r.Client, state.ID.ValueString())
	if err != nil {
		if err := errors.ProcessApiErrorV2(ctx, resp, state, err, schemas.PlatformHubGcpOpenIDConnectAccountResourceDescription); err != nil {
			resp.Diagnostics.AddError("unable to load "+schemas.PlatformHubGcpOpenIDConnectAccountResourceDescription, err.Error())
		}
		return
	}

	if account.AccountType != schemas.GcpOpenIDConnectAccountType {
		resp.Diagnostics.AddError("unable to load "+schemas.PlatformHubGcpOpenIDConnectAccountResourceDescription,
			fmt.Sprintf("Platform Hub account %s is a %s account, which this resource cannot manage", account.ID, account.AccountType))
		return
	}

	var refreshed schemas.PlatformHubGcpOpenIDConnectAccountModel
	resp.Diagnostics.Append(flattenPlatformHubGcpOpenIDConnectAccount(account, &refreshed)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &refreshed)...)
}

func (r *platformHubGcpOpenIDConnectAccountResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan schemas.PlatformHubGcpOpenIDConnectAccountModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id := plan.ID.ValueString()
	if err := modifyPlatformHubAccount(r.Client, id, expandPlatformHubGcpOpenIDConnectAccount(plan, true)); err != nil {
		resp.Diagnostics.AddError("unable to update "+schemas.PlatformHubGcpOpenIDConnectAccountResourceDescription, err.Error())
		return
	}

	account, err := getPlatformHubAccount[platformHubGcpOpenIDConnectAccount](r.Client, id)
	if err != nil {
		resp.Diagnostics.AddError("unable to read "+schemas.PlatformHubGcpOpenIDConnectAccountResourceDescription+" after updating it", err.Error())
		return
	}

	var state schemas.PlatformHubGcpOpenIDConnectAccountModel
	resp.Diagnostics.Append(flattenPlatformHubGcpOpenIDConnectAccount(account, &state)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *platformHubGcpOpenIDConnectAccountResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	util.Delete(ctx, schemas.PlatformHubGcpOpenIDConnectAccountResourceDescription)

	var state schemas.PlatformHubGcpOpenIDConnectAccountModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := deletePlatformHubAccount(r.Client, state.ID.ValueString()); err != nil {
		// Already gone - for example deleted through the API between the refresh
		// and this delete - is a successful delete (measured on the local source
		// build: the endpoint answers a 404 for an account that does not exist).
		if errors.IsNotFound(err) {
			return
		}
		resp.Diagnostics.AddError("unable to delete "+schemas.PlatformHubGcpOpenIDConnectAccountResourceDescription, err.Error())
	}
}

// ImportState reads the account so that an account of another type - every
// Platform Hub account shares the same routes - is refused rather than read into
// attributes it does not fill.
func (r *platformHubGcpOpenIDConnectAccountResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	account, err := getPlatformHubAccount[platformHubGcpOpenIDConnectAccount](r.Client, req.ID)
	if err != nil {
		resp.Diagnostics.AddError("unable to import "+schemas.PlatformHubGcpOpenIDConnectAccountResourceDescription,
			fmt.Sprintf("unable to read the Platform Hub account '%s': %s", req.ID, err.Error()))
		return
	}

	if account.AccountType != schemas.GcpOpenIDConnectAccountType {
		// The shared type-mismatch wording (internal.AsPlatformHubAccount): the
		// cross-cutting TestAccImportRefusesAnotherPlatformHubAccountType asserts the
		// "is a <type> account" phrase across every Platform Hub account resource.
		resp.Diagnostics.AddError("unable to import "+schemas.PlatformHubGcpOpenIDConnectAccountResourceDescription,
			fmt.Sprintf("Platform Hub account %s is a %s account, which this resource cannot manage", account.ID, account.AccountType))
		return
	}

	var state schemas.PlatformHubGcpOpenIDConnectAccountModel
	resp.Diagnostics.Append(flattenPlatformHubGcpOpenIDConnectAccount(account, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// platformHubGcpOpenIDConnectAccount is the flattened document the Platform Hub
// account endpoints return for a GoogleCloudOidcAccountResource.
type platformHubGcpOpenIDConnectAccount struct {
	ID                     string            `json:"Id"`
	Name                   string            `json:"Name"`
	Description            string            `json:"Description"`
	Slug                   string            `json:"Slug"`
	AccountType            string            `json:"AccountType"`
	Audience               string            `json:"Audience"`
	ExecutionSubjectKeys   []string          `json:"DeploymentSubjectKeys"`
	HealthSubjectKeys      []string          `json:"HealthCheckSubjectKeys"`
	AccountTestSubjectKeys []string          `json:"AccountTestSubjectKeys"`
	CustomClaims           map[string]string `json:"CustomClaims"`

	// TokenLifetimeSeconds holds a number of seconds but is written and reported
	// as a string, so it is carried as one and converted for the schema.
	TokenLifetimeSeconds string `json:"TokenLifetimeSeconds"`
}

// platformHubGcpOpenIDConnectAccountRequest is the body the create and modify
// endpoints accept.
type platformHubGcpOpenIDConnectAccountRequest struct {
	ID                     string            `json:"Id,omitempty"`
	Name                   string            `json:"Name"`
	Description            string            `json:"Description"`
	Slug                   string            `json:"Slug,omitempty"`
	AccountType            string            `json:"AccountType"`
	Audience               string            `json:"Audience"`
	TokenLifetimeSeconds   string            `json:"TokenLifetimeSeconds"`
	ExecutionSubjectKeys   []string          `json:"DeploymentSubjectKeys"`
	HealthSubjectKeys      []string          `json:"HealthCheckSubjectKeys"`
	AccountTestSubjectKeys []string          `json:"AccountTestSubjectKeys"`
	CustomClaims           map[string]string `json:"CustomClaims"`
}

func expandPlatformHubGcpOpenIDConnectAccount(model schemas.PlatformHubGcpOpenIDConnectAccountModel, modify bool) *platformHubGcpOpenIDConnectAccountRequest {
	request := &platformHubGcpOpenIDConnectAccountRequest{
		Name:                   model.Name.ValueString(),
		Description:            model.Description.ValueString(),
		AccountType:            schemas.GcpOpenIDConnectAccountType,
		Audience:               model.Audience.ValueString(),
		TokenLifetimeSeconds:   strconv.FormatInt(model.TokenLifetimeSeconds.ValueInt64(), 10),
		ExecutionSubjectKeys:   expandPlatformHubStringList(model.ExecutionSubjectKeys),
		HealthSubjectKeys:      expandPlatformHubStringList(model.HealthSubjectKeys),
		AccountTestSubjectKeys: expandPlatformHubStringList(model.AccountTestSubjectKeys),
		CustomClaims:           util.ConvertAttrStringMapToStringMap(model.CustomClaims.Elements()),
	}

	if !model.Slug.IsNull() && !model.Slug.IsUnknown() {
		request.Slug = model.Slug.ValueString()
	}
	if modify {
		request.ID = model.ID.ValueString()
	}

	return request
}

// expandPlatformHubStringList sends an empty list rather than null, so that the
// subject keys of an account can be cleared.
func expandPlatformHubStringList(list types.List) []string {
	values := util.ExpandStringList(list)
	if values == nil {
		return []string{}
	}
	return values
}

func flattenPlatformHubGcpOpenIDConnectAccount(account *platformHubGcpOpenIDConnectAccount, model *schemas.PlatformHubGcpOpenIDConnectAccountModel) diag.Diagnostics {
	var diags diag.Diagnostics

	tokenLifetimeSeconds, err := gcpOpenIDConnectAccountTokenLifetimeSeconds(account.TokenLifetimeSeconds)
	if err != nil {
		diags.AddError("unable to read "+schemas.PlatformHubGcpOpenIDConnectAccountResourceDescription, fmt.Sprintf("the account '%s' reports %s", account.ID, err.Error()))
		return diags
	}

	model.ID = types.StringValue(account.ID)
	model.Name = types.StringValue(account.Name)
	model.Description = types.StringValue(account.Description)
	model.Slug = types.StringValue(account.Slug)
	model.Audience = types.StringValue(account.Audience)
	model.TokenLifetimeSeconds = types.Int64Value(tokenLifetimeSeconds)
	model.ExecutionSubjectKeys = flattenPlatformHubStringList(account.ExecutionSubjectKeys)
	model.HealthSubjectKeys = flattenPlatformHubStringList(account.HealthSubjectKeys)
	model.AccountTestSubjectKeys = flattenPlatformHubStringList(account.AccountTestSubjectKeys)
	model.CustomClaims = flattenGcpOpenIDConnectAccountCustomClaims(account.CustomClaims)

	return diags
}

// flattenPlatformHubStringList answers a missing list as the empty list the
// schema defaults to, so that an account without subject keys does not read
// back as a change.
func flattenPlatformHubStringList(values []string) types.List {
	elements := make([]attr.Value, 0, len(values))
	for _, value := range values {
		elements = append(elements, types.StringValue(value))
	}
	return types.ListValueMust(types.StringType, elements)
}

func listPlatformHubGcpOpenIDConnectAccounts(client newclient.Client) ([]*platformHubGcpOpenIDConnectAccount, error) {
	return listPlatformHubAccounts(client, schemas.GcpOpenIDConnectAccountType, func(a *platformHubGcpOpenIDConnectAccount) string { return a.AccountType })
}

func filterPlatformHubGcpOpenIDConnectAccounts(found []*platformHubGcpOpenIDConnectAccount, ids []string, name string, partialName string) []*platformHubGcpOpenIDConnectAccount {
	return filterPlatformHubAccounts(found,
		func(a *platformHubGcpOpenIDConnectAccount) string { return a.ID },
		func(a *platformHubGcpOpenIDConnectAccount) string { return a.Name },
		ids, name, partialName)
}

// flattenPlatformHubGcpOpenIDConnectAccountForDataSource reads an account into an
// element of the list the data source returns.
func flattenPlatformHubGcpOpenIDConnectAccountForDataSource(account *platformHubGcpOpenIDConnectAccount) (attr.Value, diag.Diagnostics) {
	var model schemas.PlatformHubGcpOpenIDConnectAccountModel
	diags := flattenPlatformHubGcpOpenIDConnectAccount(account, &model)
	if diags.HasError() {
		return types.ObjectNull(schemas.PlatformHubGcpOpenIDConnectAccountObjectType()), diags
	}

	return types.ObjectValue(schemas.PlatformHubGcpOpenIDConnectAccountObjectType(), map[string]attr.Value{
		"id":                        model.ID,
		"name":                      model.Name,
		"description":               model.Description,
		"slug":                      model.Slug,
		"audience":                  model.Audience,
		"token_lifetime_seconds":    model.TokenLifetimeSeconds,
		"execution_subject_keys":    model.ExecutionSubjectKeys,
		"health_subject_keys":       model.HealthSubjectKeys,
		"account_test_subject_keys": model.AccountTestSubjectKeys,
		"custom_claims":             model.CustomClaims,
	})
}
