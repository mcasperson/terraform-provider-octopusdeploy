package octopusdeploy_framework

import (
	"context"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/accounts"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal/errors"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

type amazonWebServicesAccountResource struct {
	*Config
}

func NewAmazonWebServicesAccountResource() resource.Resource {
	return &amazonWebServicesAccountResource{}
}

var (
	_ resource.ResourceWithImportState = &amazonWebServicesAccountResource{}
	_ resource.ResourceWithModifyPlan  = &amazonWebServicesAccountResource{}
)

func (r *amazonWebServicesAccountResource) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = util.GetTypeName("aws_account")
}

func (r *amazonWebServicesAccountResource) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schemas.AmazonWebServicesAccountSchema{}.GetResourceSchema()
}

func (r *amazonWebServicesAccountResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.Config = ResourceConfiguration(req, resp)
}

// ModifyPlan plans the tenanted deployment mode Octopus will answer, refuses the
// combinations it refuses or rewrites, and reports an account that loses its scope.
func (r *amazonWebServicesAccountResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() {
		return
	}

	var config, plan, state schemas.AmazonWebServicesAccountModel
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
		held = amazonWebServicesAccountLimits(state)
	}
	planAccountLimits(ctx, "AWS account", *amazonWebServicesAccountLimits(config), *amazonWebServicesAccountLimits(plan), held, resp)
}

func amazonWebServicesAccountLimits(model schemas.AmazonWebServicesAccountModel) *accountLimits {
	return &accountLimits{
		ID:           model.ID,
		SpaceID:      model.SpaceId,
		Environments: model.Environments,
		Tenants:      model.Tenants,
		TenantTags:   model.TenantTags,
		Mode:         model.TenantedDeploymentParticipation,
	}
}

func (r *amazonWebServicesAccountResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan schemas.AmazonWebServicesAccountModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Debug(ctx, "Creating Amazon Web Services account", map[string]interface{}{
		"name": plan.Name.ValueString(),
	})

	account, err := expandAmazonWebServicesAccount(plan)
	if err != nil {
		resp.Diagnostics.AddError("Error creating Amazon Web Services account", err.Error())
		return
	}

	createdAccount, err := accounts.Add(r.Config.Client, account)
	if err != nil {
		resp.Diagnostics.AddError("Error creating Amazon Web Services account", err.Error())
		return
	}

	typedAccount, err := internal.AsAccount[*accounts.AmazonWebServicesAccount](createdAccount)
	if err != nil {
		resp.Diagnostics.AddError("Error creating Amazon Web Services account", err.Error())
		return
	}

	state := flattenAmazonWebServicesAccount(typedAccount, plan)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *amazonWebServicesAccountResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state schemas.AmazonWebServicesAccountModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	account, err := accounts.GetByID(r.Client, state.SpaceId.ValueString(), state.ID.ValueString())
	if err != nil {
		if err := errors.ProcessApiErrorV2(ctx, resp, state, err, "amazonWebServicesAccountResource"); err != nil {
			resp.Diagnostics.AddError("unable to load Amazon Web Services account", err.Error())
		}
		return
	}

	typedAccount, err := internal.AsAccount[*accounts.AmazonWebServicesAccount](account)
	if err != nil {
		resp.Diagnostics.AddError("Error reading Amazon Web Services account", err.Error())
		return
	}

	newState := flattenAmazonWebServicesAccount(typedAccount, state)
	resp.Diagnostics.Append(resp.State.Set(ctx, newState)...)
}

func (r *amazonWebServicesAccountResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan schemas.AmazonWebServicesAccountModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	var config schemas.AmazonWebServicesAccountModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	account, err := expandAmazonWebServicesAccount(plan)
	if err != nil {
		resp.Diagnostics.AddError("Error updating Amazon Web Services account", err.Error())
		return
	}

	limits := amazonWebServicesAccountLimits(config)
	if limits.Tenants.IsNull() || limits.TenantTags.IsNull() || limits.Mode.IsNull() {
		current, err := accounts.GetByID(r.Client, plan.SpaceId.ValueString(), plan.ID.ValueString())
		if err != nil {
			resp.Diagnostics.AddError("Error updating Amazon Web Services account", err.Error())
			return
		}
		limits.keepUnnamed(account, current)
	}

	updatedAccount, err := accounts.Update(r.Client, account)
	if err != nil {
		resp.Diagnostics.AddError("Error updating Amazon Web Services account", err.Error())
		return
	}

	typedAccount, err := internal.AsAccount[*accounts.AmazonWebServicesAccount](updatedAccount)
	if err != nil {
		resp.Diagnostics.AddError("Error updating Amazon Web Services account", err.Error())
		return
	}

	state := flattenAmazonWebServicesAccount(typedAccount, plan)
	limits.answerPlanned(*amazonWebServicesAccountLimits(plan), &state.Tenants, &state.TenantTags, &state.TenantedDeploymentParticipation)
	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
}

func (r *amazonWebServicesAccountResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state schemas.AmazonWebServicesAccountModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	err := accounts.DeleteByID(r.Client, state.SpaceId.ValueString(), state.ID.ValueString())
	if err != nil && !errors.IsNotFound(err) {
		resp.Diagnostics.AddError("Error deleting Amazon Web Services account", err.Error())
		return
	}
}

// ImportState accepts the ID of an account in the provider's space, or <space-id>:<account-id>.
func (*amazonWebServicesAccountResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	importFromTriggerSpace(ctx, req, resp, "id", "AccountId", "Accounts-1")
}

func expandAmazonWebServicesAccount(model schemas.AmazonWebServicesAccountModel) (*accounts.AmazonWebServicesAccount, error) {
	secretKey := core.NewSensitiveValue(model.SecretKey.ValueString())
	if model.SecretKey.IsNull() {
		// The plan of an imported account has no secret when the configuration
		// ignores changes to it. This keeps the one Octopus holds.
		secretKey = &core.SensitiveValue{HasValue: true}
	}

	account, err := accounts.NewAmazonWebServicesAccount(model.Name.ValueString(), model.AccessKey.ValueString(), secretKey)
	if err != nil {
		return nil, err
	}

	account.SetID(model.ID.ValueString())
	account.SetDescription(model.Description.ValueString())
	account.SetEnvironmentIDs(expandStringList(model.Environments))
	account.Region = model.Region.ValueString()
	account.SetSpaceID(model.SpaceId.ValueString())
	account.SetTenantedDeploymentMode(core.TenantedDeploymentMode(model.TenantedDeploymentParticipation.ValueString()))
	account.SetTenantIDs(expandStringList(model.Tenants))
	account.SetTenantTags(expandStringList(model.TenantTags))

	if err := checkUntenantedAccount(account); err != nil {
		return nil, err
	}

	return account, nil
}

// flattenAmazonWebServicesAccount keeps the spelling of the model where Octopus
// holds the same value. It trims the texts, and keeps the scopes as sets that
// ignore case.
func flattenAmazonWebServicesAccount(account *accounts.AmazonWebServicesAccount, model schemas.AmazonWebServicesAccountModel) schemas.AmazonWebServicesAccountModel {
	model.ID = types.StringValue(account.GetID())
	model.AccessKey = keepUntrimmedValue(model.AccessKey, account.AccessKey)
	model.Description = keepUntrimmedValue(model.Description, account.GetDescription())
	model.Environments = keepEqualIDSet(model.Environments, account.GetEnvironmentIDs())
	model.Name = keepUntrimmedValue(model.Name, account.GetName())
	model.Region = feedOptionalString(model.Region, account.Region)
	model.SpaceId = keepIDCase(model.SpaceId, account.GetSpaceID())
	model.TenantedDeploymentParticipation = types.StringValue(string(account.GetTenantedDeploymentMode()))
	model.Tenants = keepEqualIDSet(emptyListForNull(model.Tenants), account.GetTenantIDs())
	model.TenantTags = keepEqualIDSet(emptyListForNull(model.TenantTags), account.GetTenantTags())

	// Octopus never returns the secret key, so the model keeps its own.

	return model
}
