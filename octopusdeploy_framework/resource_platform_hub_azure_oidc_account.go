package octopusdeploy_framework

import (
	"context"
	"fmt"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/platformhubaccounts"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal/errors"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

var _ resource.Resource = &platformHubAzureOidcAccountResource{}
var _ resource.ResourceWithImportState = &platformHubAzureOidcAccountResource{}

type platformHubAzureOidcAccountResource struct {
	*Config
}

func NewPlatformHubAzureOidcAccountResource() resource.Resource {
	return &platformHubAzureOidcAccountResource{}
}

func (a *platformHubAzureOidcAccountResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = util.GetTypeName(schemas.PlatformHubAzureOidcAccountResourceName)
}

func (a *platformHubAzureOidcAccountResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schemas.PlatformHubAzureOidcAccountSchema{}.GetResourceSchema()
}

func (a *platformHubAzureOidcAccountResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	a.Config = ResourceConfiguration(req, resp)
}

func (a *platformHubAzureOidcAccountResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	account, err := getPlatformHubAccount[platformHubAzureOidcAccountDocument](a.Client, req.ID)
	if err != nil {
		resp.Diagnostics.AddError("Error importing Platform Hub Azure OIDC account",
			fmt.Sprintf("unable to read the Platform Hub account '%s': %s", req.ID, err.Error()))
		return
	}

	if account.AccountType != string(platformhubaccounts.AccountTypePlatformHubAzureOidcAccount) {
		// The shared type-mismatch wording (internal.AsPlatformHubAccount): the
		// cross-cutting TestAccImportRefusesAnotherPlatformHubAccountType asserts the
		// "is a <type> account" phrase across every Platform Hub account resource.
		resp.Diagnostics.AddError("Error importing Platform Hub Azure OIDC account",
			fmt.Sprintf("Platform Hub account %s is a %s account, which this resource cannot manage", account.ID, account.AccountType))
		return
	}

	state := schemas.PlatformHubAzureOidcAccountModel{}
	flattenPlatformHubAzureOidcAccount(ctx, account, &state)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (a *platformHubAzureOidcAccountResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan schemas.PlatformHubAzureOidcAccountModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Debug(ctx, "Creating Platform Hub Azure OIDC account", map[string]interface{}{
		"name": plan.Name.ValueString(),
	})

	// A new account holds no custom claims, so the request leaves them out.
	request := expandPlatformHubAzureOidcAccountRequest(&plan, "")

	createdID, err := createPlatformHubAccount(a.Client, request)
	if err != nil {
		resp.Diagnostics.AddError("Error creating Platform Hub Azure OIDC account", err.Error())
		return
	}

	// The account exists in Octopus from here on, so it stays in the state even if the
	// read below fails; otherwise nothing would remove it and the next apply would fail
	// because the name is taken.
	recordCreatedEntity(ctx, resp, createdID, "")

	createdAccount, err := getPlatformHubAccount[platformHubAzureOidcAccountDocument](a.Client, createdID)
	if err != nil {
		resp.Diagnostics.AddError("Error reading Platform Hub Azure OIDC account after creating it", err.Error())
		return
	}

	flattenPlatformHubAzureOidcAccount(ctx, createdAccount, &plan)

	tflog.Debug(ctx, "Platform Hub Azure OIDC account created", map[string]interface{}{
		"id":   plan.ID.ValueString(),
		"name": plan.Name.ValueString(),
	})

	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (a *platformHubAzureOidcAccountResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state schemas.PlatformHubAzureOidcAccountModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Debug(ctx, "Reading Platform Hub Azure OIDC account", map[string]interface{}{
		"id": state.ID.ValueString(),
	})

	account, err := getPlatformHubAccount[platformHubAzureOidcAccountDocument](a.Client, state.ID.ValueString())
	if err != nil {
		if err := errors.ProcessApiErrorV2(ctx, resp, state, err, "platform hub azure oidc account"); err != nil {
			resp.Diagnostics.AddError("Error reading Platform Hub Azure OIDC account", err.Error())
		}
		return
	}

	if account.AccountType != string(platformhubaccounts.AccountTypePlatformHubAzureOidcAccount) {
		resp.Diagnostics.AddError("Error reading Platform Hub Azure OIDC account",
			fmt.Sprintf("Platform Hub account %s is a %s account, which this resource cannot manage", account.ID, account.AccountType))
		return
	}

	flattenPlatformHubAzureOidcAccount(ctx, account, &state)
	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
}

func (a *platformHubAzureOidcAccountResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan schemas.PlatformHubAzureOidcAccountModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id := plan.ID.ValueString()

	tflog.Debug(ctx, "Updating Platform Hub Azure OIDC account", map[string]interface{}{
		"id": id,
	})

	// The modify endpoint replaces the account details whole, and the
	// go-octopusdeploy platformhubaccounts package does not model the custom claims
	// Octopus stores with an Azure OpenID Connect account, so the stored ones are read
	// back and sent with the update; a write that leaves them out clears them (measured
	// on the local source build: AzureOidcAccountDetailsMapper.CreateModel takes the
	// CustomClaims from the request, and a PUT without them answered {}). The account is
	// read through the direct endpoint helpers for that reason, and the update is
	// followed by a read so that the state holds what Octopus stored.
	existing, err := getPlatformHubAccount[platformHubAzureOidcAccountDocument](a.Client, id)
	if err != nil {
		resp.Diagnostics.AddError("Error updating Platform Hub Azure OIDC account", err.Error())
		return
	}

	if existing.AccountType != string(platformhubaccounts.AccountTypePlatformHubAzureOidcAccount) {
		resp.Diagnostics.AddError("Error updating Platform Hub Azure OIDC account",
			fmt.Sprintf("Platform Hub account %s is a %s account, which this resource cannot manage", id, existing.AccountType))
		return
	}

	request := expandPlatformHubAzureOidcAccountRequest(&plan, id)
	request.CustomClaims = existing.CustomClaims

	if err := modifyPlatformHubAccount(a.Client, id, request); err != nil {
		resp.Diagnostics.AddError("Error updating Platform Hub Azure OIDC account", err.Error())
		return
	}

	updatedAccount, err := getPlatformHubAccount[platformHubAzureOidcAccountDocument](a.Client, id)
	if err != nil {
		resp.Diagnostics.AddError("Error updating Platform Hub Azure OIDC account",
			fmt.Sprintf("The account was updated, but it could not be read afterwards: %s", err.Error()))
		return
	}

	flattenPlatformHubAzureOidcAccount(ctx, updatedAccount, &plan)

	tflog.Debug(ctx, "Platform Hub Azure OIDC account updated", map[string]interface{}{
		"id": plan.ID.ValueString(),
	})

	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (a *platformHubAzureOidcAccountResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state schemas.PlatformHubAzureOidcAccountModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Debug(ctx, "Deleting Platform Hub Azure OIDC account", map[string]interface{}{
		"id": state.ID.ValueString(),
	})

	err := deletePlatformHubAccount(a.Client, state.ID.ValueString())
	if err != nil {
		// Already gone - for example deleted through the API between the refresh and
		// this delete - is a successful delete (measured on the local source build: the
		// endpoint answers a 404 for an account that does not exist).
		if errors.IsNotFound(err) {
			return
		}
		resp.Diagnostics.AddError("Error deleting Platform Hub Azure OIDC account", err.Error())
		return
	}
}

// platformHubAzureOidcAccountDocument is the document the Platform Hub account endpoints
// answer for an AzureOidcAccountResource. It carries the CustomClaims, which the
// go-octopusdeploy platformhubaccounts package does not model and its decode therefore
// drops.
type platformHubAzureOidcAccountDocument struct {
	ID                                string            `json:"Id"`
	Name                              string            `json:"Name"`
	Description                       string            `json:"Description"`
	AccountType                       string            `json:"AccountType"`
	SubscriptionNumber                string            `json:"SubscriptionNumber"`
	ClientId                          string            `json:"ClientId"`
	TenantId                          string            `json:"TenantId"`
	Audience                          string            `json:"Audience"`
	AzureEnvironment                  string            `json:"AzureEnvironment"`
	ActiveDirectoryEndpointBaseUri    string            `json:"ActiveDirectoryEndpointBaseUri"`
	ResourceManagementEndpointBaseUri string            `json:"ResourceManagementEndpointBaseUri"`
	DeploymentSubjectKeys             []string          `json:"DeploymentSubjectKeys"`
	HealthCheckSubjectKeys            []string          `json:"HealthCheckSubjectKeys"`
	AccountTestSubjectKeys            []string          `json:"AccountTestSubjectKeys"`
	CustomClaims                      map[string]string `json:"CustomClaims"`
}

// platformHubAzureOidcAccountRequest is the body the create and modify endpoints accept.
// The Description is sent only when it is not empty, as the client library sends it, and a
// write without one clears the description Octopus holds. The CustomClaims are sent with the
// values Octopus already holds on an update, so that an update does not clear them.
type platformHubAzureOidcAccountRequest struct {
	ID                                string            `json:"Id,omitempty"`
	AccountType                       string            `json:"AccountType"`
	Name                              string            `json:"Name"`
	Description                       string            `json:"Description,omitempty"`
	SubscriptionNumber                string            `json:"SubscriptionNumber"`
	ClientId                          string            `json:"ClientId"`
	TenantId                          string            `json:"TenantId"`
	Audience                          string            `json:"Audience,omitempty"`
	AzureEnvironment                  string            `json:"AzureEnvironment,omitempty"`
	ActiveDirectoryEndpointBaseUri    string            `json:"ActiveDirectoryEndpointBaseUri,omitempty"`
	ResourceManagementEndpointBaseUri string            `json:"ResourceManagementEndpointBaseUri,omitempty"`
	DeploymentSubjectKeys             []string          `json:"DeploymentSubjectKeys,omitempty"`
	HealthCheckSubjectKeys            []string          `json:"HealthCheckSubjectKeys,omitempty"`
	AccountTestSubjectKeys            []string          `json:"AccountTestSubjectKeys,omitempty"`
	CustomClaims                      map[string]string `json:"CustomClaims,omitempty"`
}

func expandPlatformHubAzureOidcAccountRequest(model *schemas.PlatformHubAzureOidcAccountModel, id string) *platformHubAzureOidcAccountRequest {
	return &platformHubAzureOidcAccountRequest{
		ID:                                id,
		AccountType:                       string(platformhubaccounts.AccountTypePlatformHubAzureOidcAccount),
		Name:                              model.Name.ValueString(),
		Description:                       model.Description.ValueString(),
		SubscriptionNumber:                model.SubscriptionID.ValueString(),
		ClientId:                          model.ApplicationID.ValueString(),
		TenantId:                          model.TenantID.ValueString(),
		Audience:                          model.Audience.ValueString(),
		AzureEnvironment:                  model.AzureEnvironment.ValueString(),
		ActiveDirectoryEndpointBaseUri:    model.AuthenticationEndpoint.ValueString(),
		ResourceManagementEndpointBaseUri: model.ResourceManagementEndpoint.ValueString(),
		DeploymentSubjectKeys:             util.StringElements(model.ExecutionSubjectKeys),
		HealthCheckSubjectKeys:            util.StringElements(model.HealthSubjectKeys),
		AccountTestSubjectKeys:            util.StringElements(model.AccountTestSubjectKeys),
	}
}

func flattenPlatformHubAzureOidcAccount(ctx context.Context, account *platformHubAzureOidcAccountDocument, model *schemas.PlatformHubAzureOidcAccountModel) {
	if account == nil {
		tflog.Warn(ctx, "Account is nil in flattenPlatformHubAzureOidcAccount")
		return
	}

	model.ID = types.StringValue(account.ID)
	model.Name = types.StringValue(account.Name)
	model.Description = types.StringValue(account.Description)
	model.SubscriptionID = types.StringValue(account.SubscriptionNumber)
	model.ApplicationID = types.StringValue(account.ClientId)
	model.TenantID = types.StringValue(account.TenantId)

	// Octopus answers the default audience whenever the account stores none, so the
	// audience is never empty in a read. The environment and the two endpoints are
	// optional: an empty answer is a null, which keeps a configuration that leaves them
	// out at null instead of planning a change on every later run.
	model.Audience = types.StringValue(account.Audience)
	model.AzureEnvironment = optionalStringValue(account.AzureEnvironment)
	model.AuthenticationEndpoint = optionalStringValue(account.ActiveDirectoryEndpointBaseUri)
	model.ResourceManagementEndpoint = optionalStringValue(account.ResourceManagementEndpointBaseUri)

	// Use FlattenStringSet to preserve user intent: null stays null, [] stays []
	model.ExecutionSubjectKeys = util.FlattenStringSet(account.DeploymentSubjectKeys, model.ExecutionSubjectKeys)
	model.HealthSubjectKeys = util.FlattenStringSet(account.HealthCheckSubjectKeys, model.HealthSubjectKeys)
	model.AccountTestSubjectKeys = util.FlattenStringSet(account.AccountTestSubjectKeys, model.AccountTestSubjectKeys)

	tflog.Debug(ctx, "Platform Hub Azure OIDC account state set", map[string]interface{}{
		"id":          model.ID.ValueString(),
		"name":        model.Name.ValueString(),
		"description": model.Description.ValueString(),
	})
}

func optionalStringValue(value string) types.String {
	if value == "" {
		return types.StringNull()
	}
	return types.StringValue(value)
}
