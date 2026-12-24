package octopusdeploy_framework

import (
	"context"
	"fmt"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/accounts"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal/errors"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

var _ resource.Resource = &genericOidcAccountResource{}
var _ resource.ResourceWithImportState = &genericOidcAccountResource{}

type genericOidcAccountResource struct {
	*Config
}

func NewGenericOidcResource() resource.Resource {
	return &genericOidcAccountResource{}
}

func (r *genericOidcAccountResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = util.GetTypeName("generic_oidc_account")
}

func (r *genericOidcAccountResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schemas.GenericOidcAccountSchema{}.GetResourceSchema()
}

func (r *genericOidcAccountResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.Config = ResourceConfiguration(req, resp)
}
func (r *genericOidcAccountResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan schemas.GenericOidcAccountResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Debug(ctx, "Creating generic oidc account", map[string]interface{}{
		"name": plan.Name.ValueString(),
	})

	account, err := expandGenericOidcAccountResource(ctx, plan)
	if err != nil {
		resp.Diagnostics.AddError("Error creating generic oidc account", err.Error())
		return
	}

	createdAccount, err := accounts.Add(r.Client, account)
	if err != nil {
		resp.Diagnostics.AddError("Error creating generic oidc account", err.Error())
		return
	}

	typedAccount, err := internal.AsAccount[*accounts.GenericOIDCAccount](createdAccount)
	if err != nil {
		resp.Diagnostics.AddError("Error creating generic oidc account", err.Error())
		return
	}

	state := flattenGenericOidcAccountResource(ctx, typedAccount, plan)
	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
}

func (r *genericOidcAccountResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state schemas.GenericOidcAccountResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	account, err := accounts.GetByID(r.Client, state.SpaceID.ValueString(), state.ID.ValueString())
	if err != nil {
		if err := errors.ProcessApiErrorV2(ctx, resp, state, err, "genericOidcAccountResource"); err != nil {
			resp.Diagnostics.AddError("unable to load generic oidc account", err.Error())
		}
		return
	}

	typedAccount, err := internal.AsAccount[*accounts.GenericOIDCAccount](account)
	if err != nil {
		resp.Diagnostics.AddError("Error reading generic oidc account", err.Error())
		return
	}

	newState := flattenGenericOidcAccountResource(ctx, typedAccount, state)
	resp.Diagnostics.Append(resp.State.Set(ctx, newState)...)
}

func (r *genericOidcAccountResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state schemas.GenericOidcAccountResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	keepUnmanagedList(&plan.Environments, state.Environments)
	keepUnmanagedList(&plan.Tenants, state.Tenants)
	keepUnmanagedList(&plan.TenantTags, state.TenantTags)

	account, err := expandGenericOidcAccountResource(ctx, plan)
	if err != nil {
		resp.Diagnostics.AddError("Error updating generic oidc account", err.Error())
		return
	}

	updatedAccount, err := accounts.Update(r.Client, account)
	if err != nil {
		resp.Diagnostics.AddError("Error updating generic oidc account", err.Error())
		return
	}

	typedAccount, err := internal.AsAccount[*accounts.GenericOIDCAccount](updatedAccount)
	if err != nil {
		resp.Diagnostics.AddError("Error updating generic oidc account", err.Error())
		return
	}

	updated := flattenGenericOidcAccountResource(ctx, typedAccount, plan)
	resp.Diagnostics.Append(resp.State.Set(ctx, updated)...)
}

func (r *genericOidcAccountResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state schemas.GenericOidcAccountResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	err := accounts.DeleteByID(r.Client, state.SpaceID.ValueString(), state.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Error deleting generic oidc account", err.Error())
		return
	}
}

func (r *genericOidcAccountResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	accountID := req.ID

	account, err := accounts.GetByID(r.Client, r.Client.GetSpaceID(), accountID)
	if err != nil {
		resp.Diagnostics.AddError(
			"Error reading generic oidc account",
			fmt.Sprintf("Unable to read generic oidc account with ID %s: %s", accountID, err.Error()),
		)
		return
	}

	genericOidcAccount, err := internal.AsAccount[*accounts.GenericOIDCAccount](account)
	if err != nil {
		resp.Diagnostics.AddError("Error importing generic oidc account", err.Error())
		return
	}

	state := schemas.GenericOidcAccountResourceModel{
		SpaceID:                         types.StringValue(genericOidcAccount.GetSpaceID()),
		Name:                            types.StringValue(genericOidcAccount.GetName()),
		Description:                     types.StringValue(genericOidcAccount.GetDescription()),
		TenantedDeploymentParticipation: types.StringValue(string(genericOidcAccount.GetTenantedDeploymentMode())),
		Environments:                    flattenStringList(genericOidcAccount.GetEnvironmentIDs(), types.ListNull(types.StringType)),
		Tenants:                         flattenStringList(genericOidcAccount.GetTenantIDs(), types.ListNull(types.StringType)),
		TenantTags:                      flattenStringList(genericOidcAccount.TenantTags, types.ListNull(types.StringType)),
		ExecutionSubjectKeys:            flattenStringList(genericOidcAccount.DeploymentSubjectKeys, types.ListNull(types.StringType)),
	}

	if genericOidcAccount.CustomClaims != nil && len(genericOidcAccount.CustomClaims) > 0 {
		customClaimsMapValue, _ := types.MapValue(types.StringType, util.ConvertMapStringToMapAttrValue(genericOidcAccount.CustomClaims))
		state.CustomClaims = customClaimsMapValue
	} else {
		state.CustomClaims = types.MapNull(types.StringType)
	}

	if genericOidcAccount.Audience != "" {
		state.Audience = types.StringValue(genericOidcAccount.Audience)
	}

	state.ID = types.StringValue(genericOidcAccount.ID)

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func expandGenericOidcAccountResource(ctx context.Context, model schemas.GenericOidcAccountResourceModel) (*accounts.GenericOIDCAccount, error) {
	account, err := accounts.NewGenericOIDCAccount(model.Name.ValueString())
	if err != nil {
		// the client answers a nil account for values it refuses, such as a blank name
		return nil, err
	}

	account.SetID(model.ID.ValueString())
	account.SetDescription(model.Description.ValueString())
	account.SetSpaceID(model.SpaceID.ValueString())
	account.SetEnvironmentIDs(util.ExpandStringList(model.Environments))
	account.SetTenantedDeploymentMode(core.TenantedDeploymentMode(model.TenantedDeploymentParticipation.ValueString()))
	account.SetTenantIDs(util.ExpandStringList(model.Tenants))
	account.SetTenantTags(util.ExpandStringList(model.TenantTags))
	account.DeploymentSubjectKeys = util.ExpandStringList(model.ExecutionSubjectKeys)
	account.Audience = model.Audience.ValueString()
	if !model.CustomClaims.IsNull() && !model.CustomClaims.IsUnknown() {
		account.CustomClaims = util.ConvertAttrStringMapToStringMap(model.CustomClaims.Elements())
	}

	return account, nil
}

func flattenGenericOidcAccountResource(ctx context.Context, account *accounts.GenericOIDCAccount, model schemas.GenericOidcAccountResourceModel) schemas.GenericOidcAccountResourceModel {
	model.ID = types.StringValue(account.GetID())
	model.SpaceID = types.StringValue(account.GetSpaceID())
	model.Name = types.StringValue(account.GetName())
	model.Description = types.StringValue(account.GetDescription())
	model.TenantedDeploymentParticipation = types.StringValue(string(account.GetTenantedDeploymentMode()))

	model.Environments = util.FlattenStringList(account.GetEnvironmentIDs())
	model.Tenants = util.FlattenStringList(account.GetTenantIDs())
	model.TenantTags = util.FlattenStringList(account.TenantTags)

	// These three are not computed, and Octopus cannot tell an omitted value from an
	// empty one, so an empty answer keeps the shape the author wrote.
	if len(account.DeploymentSubjectKeys) > 0 || !model.ExecutionSubjectKeys.IsNull() {
		model.ExecutionSubjectKeys = util.FlattenStringList(account.DeploymentSubjectKeys)
	}
	if account.Audience != "" || !model.Audience.IsNull() {
		model.Audience = types.StringValue(account.Audience)
	}

	if account.CustomClaims != nil && len(account.CustomClaims) > 0 {
		customClaimsMapValue, _ := types.MapValue(types.StringType, util.ConvertMapStringToMapAttrValue(account.CustomClaims))
		model.CustomClaims = customClaimsMapValue
	} else if !model.CustomClaims.IsNull() {
		model.CustomClaims = types.MapValueMust(types.StringType, map[string]attr.Value{})
	}

	return model
}
