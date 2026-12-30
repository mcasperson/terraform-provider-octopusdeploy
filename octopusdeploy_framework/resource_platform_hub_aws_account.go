package octopusdeploy_framework

import (
	"context"
	"fmt"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/platformhubaccounts"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal/errors"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

var _ resource.Resource = &platformHubAwsAccountResource{}
var _ resource.ResourceWithImportState = &platformHubAwsAccountResource{}

type platformHubAwsAccountResource struct {
	*Config
}

func NewPlatformHubAwsAccountResource() resource.Resource {
	return &platformHubAwsAccountResource{}
}

func (a *platformHubAwsAccountResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = util.GetTypeName(schemas.PlatformHubAwsAccountResourceName)
}

func (a *platformHubAwsAccountResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schemas.PlatformHubAwsAccountSchema{}.GetResourceSchema()
}

func (a *platformHubAwsAccountResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	a.Config = ResourceConfiguration(req, resp)
}

func (a *platformHubAwsAccountResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

func (a *platformHubAwsAccountResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan schemas.PlatformHubAwsAccountModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Debug(ctx, "Creating Platform Hub AWS account", map[string]interface{}{
		"name":        plan.Name.ValueString(),
		"description": plan.Description.ValueString(),
	})

	account, err := expandPlatformHubAwsAccount(&plan)
	if err != nil {
		resp.Diagnostics.AddError("Error creating Platform Hub AWS account", err.Error())
		return
	}

	createdAccount, err := platformhubaccounts.Add(a.Client, account)
	if err != nil {
		resp.Diagnostics.AddError("Error creating Platform Hub AWS account", err.Error())
		return
	}

	typedAccount, err := internal.AsPlatformHubAccount[*platformhubaccounts.PlatformHubAwsAccount](createdAccount)
	if err != nil {
		resp.Diagnostics.AddError("Error creating Platform Hub AWS account", err.Error())
		return
	}

	setPlatformHubAwsAccount(ctx, &plan, typedAccount)

	tflog.Debug(ctx, "Platform Hub AWS account created", map[string]interface{}{
		"id":          plan.ID.ValueString(),
		"name":        plan.Name.ValueString(),
		"description": plan.Description.ValueString(),
	})

	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (a *platformHubAwsAccountResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state schemas.PlatformHubAwsAccountModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Debug(ctx, "Reading Platform Hub AWS account", map[string]interface{}{
		"id": state.ID.ValueString(),
	})

	account, err := platformhubaccounts.GetByID(a.Client, state.ID.ValueString())
	if err != nil {
		if err := errors.ProcessApiErrorV2(ctx, resp, state, err, "platform hub aws account"); err != nil {
			resp.Diagnostics.AddError("Error reading Platform Hub AWS account", err.Error())
		}
		return
	}

	typedAccount, err := internal.AsPlatformHubAccount[*platformhubaccounts.PlatformHubAwsAccount](account)
	if err != nil {
		resp.Diagnostics.AddError("Error reading Platform Hub AWS account", err.Error())
		return
	}

	setPlatformHubAwsAccount(ctx, &state, typedAccount)
	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
}

func (a *platformHubAwsAccountResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan schemas.PlatformHubAwsAccountModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id := plan.ID.ValueString()

	tflog.Debug(ctx, "Updating Platform Hub AWS account", map[string]interface{}{
		"id": id,
	})

	// The modify endpoint replaces the account details whole, and the
	// go-octopusdeploy platformhubaccounts package does not model the Region
	// Octopus stores with an AWS account, so the stored one is read back and
	// sent with the update; a write that leaves it out clears it (measured on
	// the local source build: AmazonWebServicesAccountDetailsMapper.CreateModel
	// takes the Region from the request). The account is read through the
	// direct endpoint helpers for that reason, and the update is followed by a
	// read so that the state holds what Octopus stored.
	existing, err := getPlatformHubAccount[platformHubAwsAccountDocument](a.Client, id)
	if err != nil {
		resp.Diagnostics.AddError("Error updating Platform Hub AWS account", err.Error())
		return
	}

	if existing.AccountType != string(platformhubaccounts.AccountTypePlatformHubAwsAccount) {
		resp.Diagnostics.AddError("Error updating Platform Hub AWS account",
			fmt.Sprintf("Platform Hub account %s is a %s account, which this resource cannot manage", id, existing.AccountType))
		return
	}

	request := &platformHubAwsAccountRequest{
		ID:          id,
		AccountType: string(platformhubaccounts.AccountTypePlatformHubAwsAccount),
		Name:        plan.Name.ValueString(),
		Description: plan.Description.ValueString(),
		AccessKey:   plan.AccessKey.ValueString(),
		SecretKey:   core.NewSensitiveValue(plan.SecretKey.ValueString()),
		Region:      existing.Region,
	}

	if err := modifyPlatformHubAccount(a.Client, id, request); err != nil {
		resp.Diagnostics.AddError("Error updating Platform Hub AWS account", err.Error())
		return
	}

	updatedAccount, err := getPlatformHubAccount[platformHubAwsAccountDocument](a.Client, id)
	if err != nil {
		resp.Diagnostics.AddError("Error updating Platform Hub AWS account",
			fmt.Sprintf("The account was updated, but it could not be read afterwards: %s", err.Error()))
		return
	}

	// The secret key keeps the configured value: Octopus never returns it.
	plan.ID = types.StringValue(updatedAccount.ID)
	plan.Name = types.StringValue(updatedAccount.Name)
	plan.Description = types.StringValue(updatedAccount.Description)
	plan.AccessKey = types.StringValue(updatedAccount.AccessKey)

	tflog.Debug(ctx, "Platform Hub AWS account updated", map[string]interface{}{
		"id": plan.ID.ValueString(),
	})

	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (a *platformHubAwsAccountResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state schemas.PlatformHubAwsAccountModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Debug(ctx, "Deleting Platform Hub AWS account", map[string]interface{}{
		"id": state.ID.ValueString(),
	})

	err := platformhubaccounts.Delete(a.Client, state.ID.ValueString())
	if err != nil {
		// Already gone - for example deleted through the API between the refresh
		// and this delete - is a successful delete (measured on the local source
		// build: the endpoint answers a 404 for an account that does not exist).
		if errors.IsNotFound(err) {
			return
		}
		resp.Diagnostics.AddError("Error deleting Platform Hub AWS account", err.Error())
		return
	}
}

func expandPlatformHubAwsAccount(model *schemas.PlatformHubAwsAccountModel) (*platformhubaccounts.PlatformHubAwsAccount, error) {
	if model == nil {
		return nil, fmt.Errorf("model is nil")
	}

	name := model.Name.ValueString()
	accessKey := model.AccessKey.ValueString()
	secretKey := core.NewSensitiveValue(model.SecretKey.ValueString())

	account, err := platformhubaccounts.NewPlatformHubAwsAccount(name, accessKey, secretKey)
	if err != nil {
		// Return the reason: the client refuses a blank name or access key, and
		// dropping the error left "Failed to expand account model" as the only
		// message. The plan validators refuse those values first, so this is a
		// backstop.
		return nil, err
	}

	// Only set these if they're not empty
	if !model.ID.IsNull() {
		account.SetID(model.ID.ValueString())
	}
	if !model.Description.IsNull() {
		account.SetDescription(model.Description.ValueString())
	}

	tflog.Debug(context.Background(), "Expanded Platform Hub AWS account", map[string]interface{}{
		"id":   account.GetID(),
		"name": account.GetName(),
	})

	return account, nil
}

func setPlatformHubAwsAccount(ctx context.Context, model *schemas.PlatformHubAwsAccountModel, account *platformhubaccounts.PlatformHubAwsAccount) {
	if account == nil {
		tflog.Warn(ctx, "Account is nil in setPlatformHubAwsAccount")
		return
	}

	model.ID = types.StringValue(account.GetID())
	model.Name = types.StringValue(account.GetName())
	model.Description = types.StringValue(account.GetDescription())
	model.AccessKey = types.StringValue(account.AccessKey)

	tflog.Debug(ctx, "Platform Hub AWS account state set", map[string]interface{}{
		"id":          model.ID.ValueString(),
		"name":        model.Name.ValueString(),
		"description": model.Description.ValueString(),
		"access_key":  model.AccessKey.ValueString(),
	})
}

// platformHubAwsAccountDocument is the flattened document the Platform Hub account
// endpoints answer for an AmazonWebServicesAccountResource. It carries the Region,
// which the go-octopusdeploy platformhubaccounts package does not model and its
// decode therefore drops.
type platformHubAwsAccountDocument struct {
	ID          string               `json:"Id"`
	Name        string               `json:"Name"`
	Description string               `json:"Description"`
	Slug        string               `json:"Slug"`
	AccountType string               `json:"AccountType"`
	AccessKey   string               `json:"AccessKey"`
	SecretKey   *core.SensitiveValue `json:"SecretKey"`
	Region      string               `json:"Region"`
}

// platformHubAwsAccountRequest is the body the create and modify endpoints accept.
// The Description is sent only when it is not empty, as the client library sends
// it, and a write without one clears the description Octopus holds (measured on
// the local source build). The Region is sent with the value Octopus already
// holds, so that an update does not clear it.
type platformHubAwsAccountRequest struct {
	ID          string               `json:"Id,omitempty"`
	AccountType string               `json:"AccountType"`
	Name        string               `json:"Name"`
	Description string               `json:"Description,omitempty"`
	AccessKey   string               `json:"AccessKey,omitempty"`
	SecretKey   *core.SensitiveValue `json:"SecretKey,omitempty"`
	Region      string               `json:"Region,omitempty"`
}
