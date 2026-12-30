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

var _ resource.Resource = &platformHubAwsOpenIDConnectAccountResource{}
var _ resource.ResourceWithImportState = &platformHubAwsOpenIDConnectAccountResource{}

type platformHubAwsOpenIDConnectAccountResource struct {
	*Config
}

func NewPlatformHubAwsOpenIDConnectAccountResource() resource.Resource {
	return &platformHubAwsOpenIDConnectAccountResource{}
}

func (a *platformHubAwsOpenIDConnectAccountResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = util.GetTypeName(schemas.PlatformHubAwsOpenIDConnectAccountResourceName)
}

func (a *platformHubAwsOpenIDConnectAccountResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schemas.PlatformHubAwsOpenIDConnectAccountSchema{}.GetResourceSchema()
}

func (a *platformHubAwsOpenIDConnectAccountResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	a.Config = ResourceConfiguration(req, resp)
}

func (a *platformHubAwsOpenIDConnectAccountResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	account, err := getPlatformHubAccount[platformHubAwsOIDCAccountDocument](a.Client, req.ID)
	if err != nil {
		resp.Diagnostics.AddError("Error importing Platform Hub AWS OpenID Connect account",
			fmt.Sprintf("unable to read the Platform Hub account '%s': %s", req.ID, err.Error()))
		return
	}

	if account.AccountType != string(platformhubaccounts.AccountTypePlatformHubAwsOIDCAccount) {
		// The shared type-mismatch wording (internal.AsPlatformHubAccount): the
		// cross-cutting TestAccImportRefusesAnotherPlatformHubAccountType asserts the
		// "is a <type> account" phrase across every Platform Hub account resource.
		resp.Diagnostics.AddError("Error importing Platform Hub AWS OpenID Connect account",
			fmt.Sprintf("Platform Hub account %s is a %s account, which this resource cannot manage", account.ID, account.AccountType))
		return
	}

	state := schemas.PlatformHubAwsOpenIDConnectAccountModel{}
	flattenPlatformHubAwsOIDCAccount(ctx, account, &state)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (a *platformHubAwsOpenIDConnectAccountResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan schemas.PlatformHubAwsOpenIDConnectAccountModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Debug(ctx, "Creating Platform Hub AWS OpenID Connect account", map[string]interface{}{
		"name":        plan.Name.ValueString(),
		"description": plan.Description.ValueString(),
	})

	// A new account holds no region and no custom claims, so the request leaves them out.
	request := expandPlatformHubAwsOIDCAccountRequest(&plan, "")

	createdID, err := createPlatformHubAccount(a.Client, request)
	if err != nil {
		resp.Diagnostics.AddError("Error creating Platform Hub AWS OpenID Connect account", err.Error())
		return
	}

	createdAccount, err := getPlatformHubAccount[platformHubAwsOIDCAccountDocument](a.Client, createdID)
	if err != nil {
		resp.Diagnostics.AddError("Error reading Platform Hub AWS OpenID Connect account after creating it", err.Error())
		return
	}

	flattenPlatformHubAwsOIDCAccount(ctx, createdAccount, &plan)

	tflog.Debug(ctx, "Platform Hub AWS OpenID Connect account created", map[string]interface{}{
		"id": plan.ID.ValueString(),
	})

	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (a *platformHubAwsOpenIDConnectAccountResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state schemas.PlatformHubAwsOpenIDConnectAccountModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Debug(ctx, "Reading Platform Hub AWS OpenID Connect account", map[string]interface{}{
		"id": state.ID.ValueString(),
	})

	account, err := getPlatformHubAccount[platformHubAwsOIDCAccountDocument](a.Client, state.ID.ValueString())
	if err != nil {
		if err := errors.ProcessApiErrorV2(ctx, resp, state, err, "platform hub aws openid connect account"); err != nil {
			resp.Diagnostics.AddError("Error reading Platform Hub AWS OpenID Connect account", err.Error())
		}
		return
	}

	if account.AccountType != string(platformhubaccounts.AccountTypePlatformHubAwsOIDCAccount) {
		resp.Diagnostics.AddError("Error reading Platform Hub AWS OpenID Connect account",
			fmt.Sprintf("Platform Hub account %s is a %s account, which this resource cannot manage", account.ID, account.AccountType))
		return
	}

	flattenPlatformHubAwsOIDCAccount(ctx, account, &state)
	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
}

func (a *platformHubAwsOpenIDConnectAccountResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan schemas.PlatformHubAwsOpenIDConnectAccountModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id := plan.ID.ValueString()

	tflog.Debug(ctx, "Updating Platform Hub AWS OpenID Connect account", map[string]interface{}{
		"id": id,
	})

	// The modify endpoint replaces the account details whole, and the
	// go-octopusdeploy platformhubaccounts package does not model the Region and the
	// custom claims Octopus stores with an AWS OpenID Connect account, so the stored
	// ones are read back and sent with the update; a write that leaves them out clears
	// them (measured on the local source build:
	// AmazonWebServicesOidcAccountDetailsMapper.CreateModel takes the Region and the
	// CustomClaims from the request, and a PUT without them answered Region null and
	// CustomClaims {}). The account is read through the direct endpoint helpers for that
	// reason, and the update is followed by a read so that the state holds what Octopus
	// stored.
	existing, err := getPlatformHubAccount[platformHubAwsOIDCAccountDocument](a.Client, id)
	if err != nil {
		resp.Diagnostics.AddError("Error updating Platform Hub AWS OpenID Connect account", err.Error())
		return
	}

	if existing.AccountType != string(platformhubaccounts.AccountTypePlatformHubAwsOIDCAccount) {
		resp.Diagnostics.AddError("Error updating Platform Hub AWS OpenID Connect account",
			fmt.Sprintf("Platform Hub account %s is a %s account, which this resource cannot manage", id, existing.AccountType))
		return
	}

	request := expandPlatformHubAwsOIDCAccountRequest(&plan, id)
	request.Region = existing.Region
	request.CustomClaims = existing.CustomClaims

	if err := modifyPlatformHubAccount(a.Client, id, request); err != nil {
		resp.Diagnostics.AddError("Error updating Platform Hub AWS OpenID Connect account", err.Error())
		return
	}

	updatedAccount, err := getPlatformHubAccount[platformHubAwsOIDCAccountDocument](a.Client, id)
	if err != nil {
		resp.Diagnostics.AddError("Error updating Platform Hub AWS OpenID Connect account",
			fmt.Sprintf("The account was updated, but it could not be read afterwards: %s", err.Error()))
		return
	}

	flattenPlatformHubAwsOIDCAccount(ctx, updatedAccount, &plan)

	tflog.Debug(ctx, "Platform Hub AWS OpenID Connect account updated", map[string]interface{}{
		"id": plan.ID.ValueString(),
	})

	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (a *platformHubAwsOpenIDConnectAccountResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state schemas.PlatformHubAwsOpenIDConnectAccountModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Debug(ctx, "Deleting Platform Hub AWS OpenID Connect account", map[string]interface{}{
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
		resp.Diagnostics.AddError("Error deleting Platform Hub AWS OpenID Connect account", err.Error())
		return
	}
}

// platformHubAwsOIDCAccountDocument is the document the Platform Hub account endpoints answer
// for an AmazonWebServicesOidcAccountResource. It carries the Region and the CustomClaims,
// which the go-octopusdeploy platformhubaccounts package does not model and its decode
// therefore drops.
type platformHubAwsOIDCAccountDocument struct {
	ID                     string            `json:"Id"`
	Name                   string            `json:"Name"`
	Description            string            `json:"Description"`
	AccountType            string            `json:"AccountType"`
	RoleArn                string            `json:"RoleArn"`
	SessionDuration        string            `json:"SessionDuration"`
	Region                 string            `json:"Region"`
	DeploymentSubjectKeys  []string          `json:"DeploymentSubjectKeys"`
	HealthCheckSubjectKeys []string          `json:"HealthCheckSubjectKeys"`
	AccountTestSubjectKeys []string          `json:"AccountTestSubjectKeys"`
	CustomClaims           map[string]string `json:"CustomClaims"`
}

// platformHubAwsOIDCAccountRequest is the body the create and modify endpoints accept. The
// Description is sent only when it is not empty, as the client library sends it, and a write
// without one clears the description Octopus holds. The Region and the CustomClaims are sent
// with the values Octopus already holds on an update, so that an update does not clear them.
type platformHubAwsOIDCAccountRequest struct {
	ID                     string            `json:"Id,omitempty"`
	AccountType            string            `json:"AccountType"`
	Name                   string            `json:"Name"`
	Description            string            `json:"Description,omitempty"`
	RoleArn                string            `json:"RoleArn"`
	SessionDuration        string            `json:"SessionDuration,omitempty"`
	Region                 string            `json:"Region,omitempty"`
	DeploymentSubjectKeys  []string          `json:"DeploymentSubjectKeys,omitempty"`
	HealthCheckSubjectKeys []string          `json:"HealthCheckSubjectKeys,omitempty"`
	AccountTestSubjectKeys []string          `json:"AccountTestSubjectKeys,omitempty"`
	CustomClaims           map[string]string `json:"CustomClaims,omitempty"`
}

func expandPlatformHubAwsOIDCAccountRequest(model *schemas.PlatformHubAwsOpenIDConnectAccountModel, id string) *platformHubAwsOIDCAccountRequest {
	return &platformHubAwsOIDCAccountRequest{
		ID:                     id,
		AccountType:            string(platformhubaccounts.AccountTypePlatformHubAwsOIDCAccount),
		Name:                   model.Name.ValueString(),
		Description:            model.Description.ValueString(),
		RoleArn:                model.RoleArn.ValueString(),
		SessionDuration:        model.SessionDuration.ValueString(),
		DeploymentSubjectKeys:  util.StringElements(model.ExecutionSubjectKeys),
		HealthCheckSubjectKeys: util.StringElements(model.HealthSubjectKeys),
		AccountTestSubjectKeys: util.StringElements(model.AccountTestSubjectKeys),
	}
}

func flattenPlatformHubAwsOIDCAccount(ctx context.Context, account *platformHubAwsOIDCAccountDocument, model *schemas.PlatformHubAwsOpenIDConnectAccountModel) {
	if account == nil {
		tflog.Warn(ctx, "Account is nil in flattenPlatformHubAwsOIDCAccount")
		return
	}

	model.ID = types.StringValue(account.ID)
	model.Name = types.StringValue(account.Name)
	model.Description = types.StringValue(account.Description)
	model.RoleArn = types.StringValue(account.RoleArn)

	if account.SessionDuration == "" {
		model.SessionDuration = types.StringNull()
	} else {
		model.SessionDuration = types.StringValue(account.SessionDuration)
	}

	// Use FlattenStringSet to preserve user intent: null stays null, [] stays []
	model.ExecutionSubjectKeys = util.FlattenStringSet(account.DeploymentSubjectKeys, model.ExecutionSubjectKeys)
	model.HealthSubjectKeys = util.FlattenStringSet(account.HealthCheckSubjectKeys, model.HealthSubjectKeys)
	model.AccountTestSubjectKeys = util.FlattenStringSet(account.AccountTestSubjectKeys, model.AccountTestSubjectKeys)

	tflog.Debug(ctx, "Platform Hub AWS OpenID Connect account state set", map[string]interface{}{
		"id":          model.ID.ValueString(),
		"name":        model.Name.ValueString(),
		"description": model.Description.ValueString(),
		"role_arn":    model.RoleArn.ValueString(),
	})
}
