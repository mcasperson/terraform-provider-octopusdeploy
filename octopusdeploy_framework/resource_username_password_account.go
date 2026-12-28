package octopusdeploy_framework

import (
	"context"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/accounts"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal/errors"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

var _ resource.Resource = &usernamePasswordAccountResource{}
var _ resource.ResourceWithImportState = &usernamePasswordAccountResource{}
var _ resource.ResourceWithModifyPlan = &usernamePasswordAccountResource{}

type usernamePasswordAccountResource struct {
	*Config
}

func NewUsernamePasswordAccountResource() resource.Resource {
	return &usernamePasswordAccountResource{}
}

func (r *usernamePasswordAccountResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = util.GetTypeName("username_password_account")
}

func (r *usernamePasswordAccountResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schemas.UsernamePasswordAccountSchema{}.GetResourceSchema()
}

func (r *usernamePasswordAccountResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.Config = ResourceConfiguration(req, resp)
}

func (r *usernamePasswordAccountResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() {
		return
	}
	var config, plan, state schemas.UsernamePasswordAccountResourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	exists := !req.State.Raw.IsNull()
	if exists {
		resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	}
	if resp.Diagnostics.HasError() {
		return
	}
	var held *accountLimits
	if exists {
		held = usernamePasswordAccountLimits(state)
	}
	if planAccountLimits(ctx, "username/password account", *usernamePasswordAccountLimits(config), *usernamePasswordAccountLimits(plan), held, resp) {
		return
	}
	if !exists && !plan.Environments.IsUnknown() && len(plan.Environments.Elements()) == 0 {
		resp.Diagnostics.AddAttributeWarning(path.Root("environments"), "The username/password account can be used in every environment",
			"An account without environments is not disabled: deployments to every environment of the space can use it. Name environments to limit it.")
	}
	if !exists && config.Password.IsNull() {
		resp.Diagnostics.AddAttributeWarning(path.Root("password"), "The username/password account has no password",
			"Octopus accepts the account without a password, but deployments using it cannot authenticate. Set password.")
	}
}

func usernamePasswordAccountLimits(model schemas.UsernamePasswordAccountResourceModel) *accountLimits {
	return &accountLimits{
		ID:           model.ID,
		SpaceID:      model.SpaceID,
		Environments: model.Environments,
		Tenants:      model.Tenants,
		TenantTags:   model.TenantTags,
		Mode:         model.TenantedDeploymentParticipation,
	}
}

func (r *usernamePasswordAccountResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan schemas.UsernamePasswordAccountResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	tflog.Debug(ctx, "Creating username password account", map[string]interface{}{"name": plan.Name.ValueString()})
	account, err := expandUsernamePasswordAccount(plan)
	if err != nil {
		resp.Diagnostics.AddError("Error creating username password account", err.Error())
		return
	}
	createdAccount, err := accounts.Add(r.Client, account)
	if err != nil {
		resp.Diagnostics.AddError("Error creating username password account", err.Error())
		return
	}
	typedAccount, err := internal.AsAccount[*accounts.UsernamePasswordAccount](createdAccount)
	if err != nil {
		resp.Diagnostics.AddError("Error creating username password account", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, flattenUsernamePasswordAccount(typedAccount, plan))...)
}

func (r *usernamePasswordAccountResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state schemas.UsernamePasswordAccountResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	account, err := accounts.GetByID(r.Client, state.SpaceID.ValueString(), state.ID.ValueString())
	if err != nil {
		if err := errors.ProcessApiErrorV2(ctx, resp, state, err, "usernamePasswordAccountResource"); err != nil {
			resp.Diagnostics.AddError("unable to load username password account", err.Error())
		}
		return
	}
	typedAccount, err := internal.AsAccount[*accounts.UsernamePasswordAccount](account)
	if err != nil {
		resp.Diagnostics.AddError("Error reading username password account", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, flattenUsernamePasswordAccount(typedAccount, state))...)
}

func (r *usernamePasswordAccountResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, config schemas.UsernamePasswordAccountResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	account, err := expandUsernamePasswordAccount(plan)
	if err != nil {
		resp.Diagnostics.AddError("Error updating username password account", err.Error())
		return
	}
	limits := usernamePasswordAccountLimits(config)
	if config.Environments.IsNull() || limits.Tenants.IsNull() || limits.TenantTags.IsNull() || limits.Mode.IsNull() || config.Password.IsNull() {
		current, err := accounts.GetByID(r.Client, plan.SpaceID.ValueString(), plan.ID.ValueString())
		if err != nil {
			resp.Diagnostics.AddError("Error updating username password account", err.Error())
			return
		}
		if config.Environments.IsNull() {
			account.SetEnvironmentIDs(current.GetEnvironmentIDs())
		}
		limits.keepUnnamed(account, current)
		if config.Password.IsNull() {
			account.Password = &core.SensitiveValue{HasValue: true}
		}
	}
	updatedAccount, err := accounts.Update(r.Client, account)
	if err != nil {
		resp.Diagnostics.AddError("Error updating username password account", err.Error())
		return
	}
	typedAccount, err := internal.AsAccount[*accounts.UsernamePasswordAccount](updatedAccount)
	if err != nil {
		resp.Diagnostics.AddError("Error updating username password account", err.Error())
		return
	}
	updated := flattenUsernamePasswordAccount(typedAccount, plan)
	limits.answerPlanned(*usernamePasswordAccountLimits(plan), &updated.Tenants, &updated.TenantTags, &updated.TenantedDeploymentParticipation)
	if config.Environments.IsNull() && !plan.Environments.IsUnknown() {
		updated.Environments = plan.Environments
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, updated)...)
}

func (r *usernamePasswordAccountResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state schemas.UsernamePasswordAccountResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := accounts.DeleteByID(r.Client, state.SpaceID.ValueString(), state.ID.ValueString()); err != nil && !errors.IsNotFound(err) {
		resp.Diagnostics.AddError("Error deleting username password account", err.Error())
	}
}

func (*usernamePasswordAccountResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	importFromTriggerSpace(ctx, req, resp, "id", "AccountId", "Accounts-1")
}

func expandUsernamePasswordAccount(model schemas.UsernamePasswordAccountResourceModel) (*accounts.UsernamePasswordAccount, error) {
	account, err := accounts.NewUsernamePasswordAccount(model.Name.ValueString())
	if err != nil {
		return nil, err
	}
	account.SetID(model.ID.ValueString())
	account.SetDescription(model.Description.ValueString())
	account.SetSpaceID(model.SpaceID.ValueString())
	account.SetUsername(model.Username.ValueString())
	if model.Password.IsNull() {
		account.SetPassword(&core.SensitiveValue{HasValue: true})
	} else {
		account.SetPassword(core.NewSensitiveValue(model.Password.ValueString()))
	}
	account.SetEnvironmentIDs(expandStringList(model.Environments))
	account.SetTenantedDeploymentMode(core.TenantedDeploymentMode(model.TenantedDeploymentParticipation.ValueString()))
	account.SetTenantIDs(expandStringList(model.Tenants))
	account.SetTenantTags(expandStringList(model.TenantTags))
	if err := checkUntenantedAccount(account); err != nil {
		return nil, err
	}
	return account, nil
}

func flattenUsernamePasswordAccount(account *accounts.UsernamePasswordAccount, model schemas.UsernamePasswordAccountResourceModel) schemas.UsernamePasswordAccountResourceModel {
	model.ID = types.StringValue(account.GetID())
	model.SpaceID = keepIDCase(model.SpaceID, account.GetSpaceID())
	model.Name = keepUntrimmedValue(model.Name, account.GetName())
	model.Description = keepUntrimmedValue(model.Description, account.GetDescription())
	model.Username = keepUntrimmedValue(model.Username, account.GetUsername())
	model.TenantedDeploymentParticipation = types.StringValue(string(account.GetTenantedDeploymentMode()))
	model.Environments = keepEqualIDSet(emptyListForNull(model.Environments), account.GetEnvironmentIDs())
	model.Tenants = keepEqualIDSet(emptyListForNull(model.Tenants), account.GetTenantIDs())
	model.TenantTags = keepEqualIDSet(emptyListForNull(model.TenantTags), account.TenantTags)
	// Octopus never returns the password, so the model keeps its own.
	return model
}

func expandStringList(list types.List) []string {
	if list.IsNull() || list.IsUnknown() {
		return nil
	}
	result := util.StringElements(list)
	if len(result) == 0 {
		return nil
	}
	return result
}

func flattenStringList(slice []string, currentList types.List) types.List {
	if len(slice) == 0 && currentList.IsNull() {
		return types.ListNull(types.StringType)
	}
	if slice == nil {
		return types.ListNull(types.StringType)
	}
	valueSlice := make([]attr.Value, len(slice))
	for i, s := range slice {
		valueSlice[i] = types.StringValue(s)
	}
	return types.ListValueMust(types.StringType, valueSlice)
}

func expandStringSet(set types.Set) []string {
	if set.IsNull() || set.IsUnknown() {
		return nil
	}
	result := util.StringElements(set)
	if len(result) == 0 {
		return nil
	}
	return result
}

func flattenStringSet(slice []string, currentSet types.Set) types.Set {
	if len(slice) == 0 && currentSet.IsNull() {
		return types.SetNull(types.StringType)
	}
	if slice == nil {
		return types.SetNull(types.StringType)
	}
	valueSlice := make([]attr.Value, len(slice))
	for i, s := range slice {
		valueSlice[i] = types.StringValue(s)
	}
	return types.SetValueMust(types.StringType, valueSlice)
}
