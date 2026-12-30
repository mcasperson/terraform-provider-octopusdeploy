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

var _ resource.Resource = &platformHubAzureServicePrincipalAccountResource{}
var _ resource.ResourceWithImportState = &platformHubAzureServicePrincipalAccountResource{}

type platformHubAzureServicePrincipalAccountResource struct {
	*Config
}

func NewPlatformHubAzureServicePrincipalAccountResource() resource.Resource {
	return &platformHubAzureServicePrincipalAccountResource{}
}

func (a *platformHubAzureServicePrincipalAccountResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = util.GetTypeName(schemas.PlatformHubAzureServicePrincipalAccountResourceName)
}

func (a *platformHubAzureServicePrincipalAccountResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schemas.PlatformHubAzureServicePrincipalAccountSchema{}.GetResourceSchema()
}

func (a *platformHubAzureServicePrincipalAccountResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	a.Config = ResourceConfiguration(req, resp)
}

func (a *platformHubAzureServicePrincipalAccountResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	account, err := getPlatformHubAccount[platformHubAzureServicePrincipalAccountDocument](a.Client, req.ID)
	if err != nil {
		resp.Diagnostics.AddError("Error importing Platform Hub Azure Service Principal account",
			fmt.Sprintf("unable to read the Platform Hub account '%s': %s", req.ID, err.Error()))
		return
	}

	if account.AccountType != string(platformhubaccounts.AccountTypePlatformHubAzureServicePrincipalAccount) {
		// The shared type-mismatch wording (internal.AsPlatformHubAccount): the
		// cross-cutting TestAccImportRefusesAnotherPlatformHubAccountType asserts the
		// "is a <type> account" phrase across every Platform Hub account resource.
		resp.Diagnostics.AddError("Error importing Platform Hub Azure Service Principal account",
			fmt.Sprintf("Platform Hub account %s is a %s account, which this resource cannot manage", account.ID, account.AccountType))
		return
	}

	state := schemas.PlatformHubAzureServicePrincipalAccountModel{}
	flattenPlatformHubAzureServicePrincipalAccount(ctx, account, &state)
	// Octopus never returns the password, so an import cannot read it; the next plan writes
	// the configured one.
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (a *platformHubAzureServicePrincipalAccountResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan schemas.PlatformHubAzureServicePrincipalAccountModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Debug(ctx, "Creating Platform Hub Azure Service Principal account", map[string]interface{}{
		"name": plan.Name.ValueString(),
	})

	request := expandPlatformHubAzureServicePrincipalAccountRequest(&plan, "")

	createdID, err := createPlatformHubAccount(a.Client, request)
	if err != nil {
		resp.Diagnostics.AddError("Error creating Platform Hub Azure Service Principal account", err.Error())
		return
	}

	// The account exists in Octopus from here on, so it stays in the state even if the
	// read below fails; otherwise nothing would remove it and the next apply would fail
	// because the name is taken.
	recordCreatedEntity(ctx, resp, createdID, "")

	createdAccount, err := getPlatformHubAccount[platformHubAzureServicePrincipalAccountDocument](a.Client, createdID)
	if err != nil {
		resp.Diagnostics.AddError("Error reading Platform Hub Azure Service Principal account after creating it", err.Error())
		return
	}

	if createdAccount.AccountType != string(platformhubaccounts.AccountTypePlatformHubAzureServicePrincipalAccount) {
		resp.Diagnostics.AddError("Error creating Platform Hub Azure Service Principal account",
			fmt.Sprintf("Platform Hub account %s is a %s account, which this resource cannot manage", createdAccount.ID, createdAccount.AccountType))
		return
	}

	flattenPlatformHubAzureServicePrincipalAccount(ctx, createdAccount, &plan)

	tflog.Debug(ctx, "Platform Hub Azure Service Principal account created", map[string]interface{}{
		"id":   plan.ID.ValueString(),
		"name": plan.Name.ValueString(),
	})

	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (a *platformHubAzureServicePrincipalAccountResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state schemas.PlatformHubAzureServicePrincipalAccountModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Debug(ctx, "Reading Platform Hub Azure Service Principal account", map[string]interface{}{
		"id": state.ID.ValueString(),
	})

	account, err := getPlatformHubAccount[platformHubAzureServicePrincipalAccountDocument](a.Client, state.ID.ValueString())
	if err != nil {
		if err := errors.ProcessApiErrorV2(ctx, resp, state, err, "platform hub azure service principal account"); err != nil {
			resp.Diagnostics.AddError("Error reading Platform Hub Azure Service Principal account", err.Error())
		}
		return
	}

	if account.AccountType != string(platformhubaccounts.AccountTypePlatformHubAzureServicePrincipalAccount) {
		resp.Diagnostics.AddError("Error reading Platform Hub Azure Service Principal account",
			fmt.Sprintf("Platform Hub account %s is a %s account, which this resource cannot manage", account.ID, account.AccountType))
		return
	}

	flattenPlatformHubAzureServicePrincipalAccount(ctx, account, &state)
	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
}

func (a *platformHubAzureServicePrincipalAccountResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan schemas.PlatformHubAzureServicePrincipalAccountModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id := plan.ID.ValueString()

	tflog.Debug(ctx, "Updating Platform Hub Azure Service Principal account", map[string]interface{}{
		"id": id,
	})

	// The account is read before the write so the update refuses an id naming another kind
	// of Platform Hub account rather than overwriting it, and so the write can be followed
	// by a read that puts what Octopus stored into the state.
	existing, err := getPlatformHubAccount[platformHubAzureServicePrincipalAccountDocument](a.Client, id)
	if err != nil {
		resp.Diagnostics.AddError("Error updating Platform Hub Azure Service Principal account", err.Error())
		return
	}

	if existing.AccountType != string(platformhubaccounts.AccountTypePlatformHubAzureServicePrincipalAccount) {
		resp.Diagnostics.AddError("Error updating Platform Hub Azure Service Principal account",
			fmt.Sprintf("Platform Hub account %s is a %s account, which this resource cannot manage", id, existing.AccountType))
		return
	}

	request := expandPlatformHubAzureServicePrincipalAccountRequest(&plan, id)

	if err := modifyPlatformHubAccount(a.Client, id, request); err != nil {
		resp.Diagnostics.AddError("Error updating Platform Hub Azure Service Principal account", err.Error())
		return
	}

	updatedAccount, err := getPlatformHubAccount[platformHubAzureServicePrincipalAccountDocument](a.Client, id)
	if err != nil {
		resp.Diagnostics.AddError("Error updating Platform Hub Azure Service Principal account",
			fmt.Sprintf("The account was updated, but it could not be read afterwards: %s", err.Error()))
		return
	}

	flattenPlatformHubAzureServicePrincipalAccount(ctx, updatedAccount, &plan)

	tflog.Debug(ctx, "Platform Hub Azure Service Principal account updated", map[string]interface{}{
		"id": plan.ID.ValueString(),
	})

	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (a *platformHubAzureServicePrincipalAccountResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state schemas.PlatformHubAzureServicePrincipalAccountModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Debug(ctx, "Deleting Platform Hub Azure Service Principal account", map[string]interface{}{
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
		resp.Diagnostics.AddError("Error deleting Platform Hub Azure Service Principal account", err.Error())
		return
	}
}

// platformHubAzureServicePrincipalAccountDocument is the document the Platform Hub account
// endpoints answer for an AzureServicePrincipalAccountResource. It leaves the password out:
// Octopus answers it as {"HasValue": true, "NewValue": null} whatever is stored, so no read can
// recover it and the state keeps the password the configuration wrote.
type platformHubAzureServicePrincipalAccountDocument struct {
	ID                                string `json:"Id"`
	Name                              string `json:"Name"`
	Description                       string `json:"Description"`
	AccountType                       string `json:"AccountType"`
	SubscriptionNumber                string `json:"SubscriptionNumber"`
	ClientId                          string `json:"ClientId"`
	TenantId                          string `json:"TenantId"`
	AzureEnvironment                  string `json:"AzureEnvironment"`
	ActiveDirectoryEndpointBaseUri    string `json:"ActiveDirectoryEndpointBaseUri"`
	ResourceManagementEndpointBaseUri string `json:"ResourceManagementEndpointBaseUri"`
}

// platformHubAzureServicePrincipalAccountPassword is the password of the create and modify
// request bodies. Octopus requires a password on every write: a write naming no password, or
// one with {"HasValue": false}, is refused with "Must provide a Azure Service Principal
// key/password.", while {"HasValue": true} without a new value keeps the stored one. The
// resource always writes the configured password, which the schema makes required.
type platformHubAzureServicePrincipalAccountPassword struct {
	HasValue bool   `json:"HasValue"`
	NewValue string `json:"NewValue"`
}

// platformHubAzureServicePrincipalAccountRequest is the body the create and modify endpoints
// accept. The Description is sent only when it is not empty, as the client library sends it,
// and a write without one clears the description Octopus holds.
type platformHubAzureServicePrincipalAccountRequest struct {
	ID                                string                                           `json:"Id,omitempty"`
	AccountType                       string                                           `json:"AccountType"`
	Name                              string                                           `json:"Name"`
	Description                       string                                           `json:"Description,omitempty"`
	SubscriptionNumber                string                                           `json:"SubscriptionNumber"`
	ClientId                          string                                           `json:"ClientId"`
	TenantId                          string                                           `json:"TenantId"`
	Password                          *platformHubAzureServicePrincipalAccountPassword `json:"Password"`
	AzureEnvironment                  string                                           `json:"AzureEnvironment,omitempty"`
	ActiveDirectoryEndpointBaseUri    string                                           `json:"ActiveDirectoryEndpointBaseUri,omitempty"`
	ResourceManagementEndpointBaseUri string                                           `json:"ResourceManagementEndpointBaseUri,omitempty"`
}

func expandPlatformHubAzureServicePrincipalAccountRequest(model *schemas.PlatformHubAzureServicePrincipalAccountModel, id string) *platformHubAzureServicePrincipalAccountRequest {
	password := model.Password.ValueString()
	return &platformHubAzureServicePrincipalAccountRequest{
		ID:                                id,
		AccountType:                       string(platformhubaccounts.AccountTypePlatformHubAzureServicePrincipalAccount),
		Name:                              model.Name.ValueString(),
		Description:                       model.Description.ValueString(),
		SubscriptionNumber:                model.SubscriptionID.ValueString(),
		ClientId:                          model.ApplicationID.ValueString(),
		TenantId:                          model.TenantID.ValueString(),
		Password:                          &platformHubAzureServicePrincipalAccountPassword{HasValue: true, NewValue: password},
		AzureEnvironment:                  model.AzureEnvironment.ValueString(),
		ActiveDirectoryEndpointBaseUri:    model.AuthenticationEndpoint.ValueString(),
		ResourceManagementEndpointBaseUri: model.ResourceManagementEndpoint.ValueString(),
	}
}

func flattenPlatformHubAzureServicePrincipalAccount(ctx context.Context, account *platformHubAzureServicePrincipalAccountDocument, model *schemas.PlatformHubAzureServicePrincipalAccountModel) {
	if account == nil {
		tflog.Warn(ctx, "Account is nil in flattenPlatformHubAzureServicePrincipalAccount")
		return
	}

	model.ID = types.StringValue(account.ID)
	model.Name = types.StringValue(account.Name)
	model.Description = types.StringValue(account.Description)
	model.SubscriptionID = types.StringValue(account.SubscriptionNumber)
	model.TenantID = types.StringValue(account.TenantId)
	model.ApplicationID = types.StringValue(account.ClientId)

	// The environment and the two endpoints are optional: an empty answer is a null, which
	// keeps a configuration that leaves them out at null instead of planning a change on
	// every later run. The password is not answered by Octopus, so it is left as the
	// configuration wrote it.

	model.AzureEnvironment = optionalStringValue(account.AzureEnvironment)
	model.AuthenticationEndpoint = optionalStringValue(account.ActiveDirectoryEndpointBaseUri)
	model.ResourceManagementEndpoint = optionalStringValue(account.ResourceManagementEndpointBaseUri)

	tflog.Debug(ctx, "Platform Hub Azure Service Principal account state set", map[string]interface{}{
		"id":   model.ID.ValueString(),
		"name": model.Name.ValueString(),
	})
}
