package octopusdeploy_framework

import (
	"context"
	"fmt"
	"net/http"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

var _ resource.Resource = &platformHubGenericOidcAccountResource{}
var _ resource.ResourceWithImportState = &platformHubGenericOidcAccountResource{}

type platformHubGenericOidcAccountResource struct {
	*Config
}

func NewPlatformHubGenericOidcAccountResource() resource.Resource {
	return &platformHubGenericOidcAccountResource{}
}

func (g *platformHubGenericOidcAccountResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = util.GetTypeName(schemas.PlatformHubGenericOidcAccountResourceName)
}

func (g *platformHubGenericOidcAccountResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schemas.PlatformHubGenericOidcAccountSchema{}.GetResourceSchema()
}

func (g *platformHubGenericOidcAccountResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	g.Config = ResourceConfiguration(req, resp)
}

func (g *platformHubGenericOidcAccountResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	account, err := getPlatformHubAccount[platformHubGenericOidcAccount](g.Client, req.ID)
	if err != nil {
		resp.Diagnostics.AddError("Error importing Platform Hub Generic OIDC account",
			fmt.Sprintf("unable to read the Platform Hub account '%s': %s", req.ID, err.Error()))
		return
	}

	if account.AccountType != schemas.PlatformHubGenericOidcAccountType {
		resp.Diagnostics.AddError("Error importing Platform Hub Generic OIDC account",
			fmt.Sprintf("the Platform Hub account '%s' is an %s rather than a %s, so it belongs to another resource", account.ID, account.AccountType, schemas.PlatformHubGenericOidcAccountType))
		return
	}

	state := schemas.PlatformHubGenericOidcAccountModel{}
	flattenPlatformHubGenericOidcAccount(ctx, account, &state)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (g *platformHubGenericOidcAccountResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan schemas.PlatformHubGenericOidcAccountModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Debug(ctx, "Creating Platform Hub Generic OIDC account", map[string]interface{}{
		"name":        plan.Name.ValueString(),
		"description": plan.Description.ValueString(),
	})

	request, diags := expandPlatformHubGenericOidcAccount(ctx, &plan, false)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	id, err := createPlatformHubAccount(g.Client, request)
	if err != nil {
		resp.Diagnostics.AddError("Error creating Platform Hub Generic OIDC account", err.Error())
		return
	}

	createdAccount, err := getPlatformHubAccount[platformHubGenericOidcAccount](g.Client, id)
	if err != nil {
		resp.Diagnostics.AddError("Error reading Platform Hub Generic OIDC account after creating it", err.Error())
		return
	}

	flattenPlatformHubGenericOidcAccount(ctx, createdAccount, &plan)

	tflog.Debug(ctx, "Platform Hub Generic OIDC account created", map[string]interface{}{
		"id":          plan.ID.ValueString(),
		"name":        plan.Name.ValueString(),
		"description": plan.Description.ValueString(),
	})

	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (g *platformHubGenericOidcAccountResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state schemas.PlatformHubGenericOidcAccountModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Debug(ctx, "Reading Platform Hub Generic OIDC account", map[string]interface{}{
		"id": state.ID.ValueString(),
	})

	account, err := getPlatformHubAccount[platformHubGenericOidcAccount](g.Client, state.ID.ValueString())
	if err != nil {
		if apiError, ok := err.(*core.APIError); ok && apiError.StatusCode == http.StatusNotFound {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Error reading Platform Hub Generic OIDC account", err.Error())
		return
	}

	if account.AccountType != schemas.PlatformHubGenericOidcAccountType {
		resp.Diagnostics.AddError("Error reading Platform Hub Generic OIDC account",
			fmt.Sprintf("Platform Hub account %s is a %s account, which this resource cannot manage", account.ID, account.AccountType))
		return
	}

	flattenPlatformHubGenericOidcAccount(ctx, account, &state)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (g *platformHubGenericOidcAccountResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan schemas.PlatformHubGenericOidcAccountModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Debug(ctx, "Updating Platform Hub Generic OIDC account", map[string]interface{}{
		"id": plan.ID.ValueString(),
	})

	request, diags := expandPlatformHubGenericOidcAccount(ctx, &plan, true)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := modifyPlatformHubAccount(g.Client, plan.ID.ValueString(), request); err != nil {
		resp.Diagnostics.AddError("Error updating Platform Hub Generic OIDC account", err.Error())
		return
	}

	updatedAccount, err := getPlatformHubAccount[platformHubGenericOidcAccount](g.Client, plan.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Error reading Platform Hub Generic OIDC account after updating it", err.Error())
		return
	}

	flattenPlatformHubGenericOidcAccount(ctx, updatedAccount, &plan)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (g *platformHubGenericOidcAccountResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state schemas.PlatformHubGenericOidcAccountModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Debug(ctx, "Deleting Platform Hub Generic OIDC account", map[string]interface{}{
		"id": state.ID.ValueString(),
	})

	if err := deletePlatformHubAccount(g.Client, state.ID.ValueString()); err != nil {
		resp.Diagnostics.AddError("Error deleting Platform Hub Generic OIDC account", err.Error())
	}
}

// platformHubGenericOidcAccount is the document returned by the Platform Hub
// account endpoints. Octopus calls the execution subject keys
// DeploymentSubjectKeys on the wire.
type platformHubGenericOidcAccount struct {
	ID                   string   `json:"Id"`
	Name                 string   `json:"Name"`
	Description          string   `json:"Description"`
	AccountType          string   `json:"AccountType"`
	Audience             string   `json:"Audience"`
	ExecutionSubjectKeys []string `json:"DeploymentSubjectKeys"`
}

type platformHubGenericOidcAccountRequest struct {
	ID                   string   `json:"Id,omitempty"`
	Name                 string   `json:"Name"`
	Description          string   `json:"Description"`
	AccountType          string   `json:"AccountType"`
	Audience             string   `json:"Audience"`
	ExecutionSubjectKeys []string `json:"DeploymentSubjectKeys"`
}

func expandPlatformHubGenericOidcAccount(ctx context.Context, model *schemas.PlatformHubGenericOidcAccountModel, modify bool) (*platformHubGenericOidcAccountRequest, diag.Diagnostics) {
	var diags diag.Diagnostics

	if model == nil {
		tflog.Error(ctx, "Model is nil in expandPlatformHubGenericOidcAccount")
		diags.AddError("Invalid input", "Model is nil")
		return nil, diags
	}

	var executionSubjectKeys []string
	if !model.ExecutionSubjectKeys.IsNull() && !model.ExecutionSubjectKeys.IsUnknown() {
		diags.Append(model.ExecutionSubjectKeys.ElementsAs(ctx, &executionSubjectKeys, false)...)
	}
	if diags.HasError() {
		return nil, diags
	}
	if executionSubjectKeys == nil {
		executionSubjectKeys = []string{}
	}

	request := &platformHubGenericOidcAccountRequest{
		Name:                 model.Name.ValueString(),
		Description:          model.Description.ValueString(),
		AccountType:          schemas.PlatformHubGenericOidcAccountType,
		Audience:             model.Audience.ValueString(),
		ExecutionSubjectKeys: executionSubjectKeys,
	}
	if modify {
		request.ID = model.ID.ValueString()
	}

	tflog.Debug(ctx, "Expanded Platform Hub Generic OIDC account", map[string]interface{}{
		"id":   request.ID,
		"name": request.Name,
	})

	return request, diags
}

func flattenPlatformHubGenericOidcAccount(ctx context.Context, account *platformHubGenericOidcAccount, model *schemas.PlatformHubGenericOidcAccountModel) {
	if account == nil {
		tflog.Warn(ctx, "Account is nil in flattenPlatformHubGenericOidcAccount")
		return
	}

	model.ID = types.StringValue(account.ID)
	model.Name = types.StringValue(account.Name)
	model.Description = types.StringValue(account.Description)
	model.ExecutionSubjectKeys = util.FlattenStringSet(account.ExecutionSubjectKeys, model.ExecutionSubjectKeys)
	model.Audience = types.StringValue(account.Audience)

	tflog.Debug(ctx, "Platform Hub Generic OIDC account state set", map[string]interface{}{
		"id":          model.ID.ValueString(),
		"name":        model.Name.ValueString(),
		"description": model.Description.ValueString(),
	})
}
