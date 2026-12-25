package octopusdeploy_framework

import (
	"context"
	stderrors "errors"
	"fmt"
	"strings"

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

	if exists && state.SpaceId.ValueString() != "" && !strings.EqualFold(plan.SpaceId.ValueString(), state.SpaceId.ValueString()) {
		if (config.Tenants.IsNull() && len(state.Tenants.Elements()) > 0) || (config.TenantTags.IsNull() && len(state.TenantTags.Elements()) > 0) {
			resp.Diagnostics.AddAttributeError(path.Root("space_id"), "The replacement would lose the tenants of the AWS account",
				fmt.Sprintf("Changing space_id replaces the AWS account %s, which is limited to tenants or tenant tags that the configuration does not name. Set tenants and tenant_tags to the ones the new account may be used for, or to [] for none.", state.GetID()))
		}
		// The replacement is planned again as a new account.
		return
	}

	const mode = "tenanted_deployment_participation"
	configuredMode := config.TenantedDeploymentParticipation
	if exists && configuredMode.ValueString() == string(core.TenantedDeploymentModeUntenanted) {
		// An untenanted account cannot keep the tenants it has.
		for attribute, configured := range map[string]types.List{"tenants": config.Tenants, "tenant_tags": config.TenantTags} {
			if configured.IsNull() {
				resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root(attribute), []string{})...)
			}
		}
		resp.Diagnostics.Append(resp.Plan.Get(ctx, &plan)...)
	}

	// A new account has only what the configuration names.
	isUnknown := func(configured, planned types.List) bool {
		return planned.IsUnknown() && (exists || !configured.IsNull())
	}
	membersUnknown := isUnknown(config.Tenants, plan.Tenants) || isUnknown(config.TenantTags, plan.TenantTags)
	hasMembers := len(plan.Tenants.Elements())+len(plan.TenantTags.Elements()) > 0

	switch {
	case configuredMode.IsUnknown():
	case configuredMode.ValueString() == string(core.TenantedDeploymentModeUntenanted) && hasMembers:
		resp.Diagnostics.AddAttributeError(path.Root(mode), "An untenanted AWS account cannot have tenants", untenantedAccountWithTenants)
	case configuredMode.ValueString() == string(core.TenantedDeploymentModeTenanted) && !hasMembers && !membersUnknown:
		resp.Diagnostics.AddAttributeError(path.Root(mode), "A tenanted AWS account needs tenants",
			"Octopus refuses Tenanted for an account without tenants. Name at least one entry in tenants or tenant_tags.")
	case configuredMode.IsNull() && exists && membersUnknown:
		resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root(mode), types.StringUnknown())...)
	case configuredMode.IsNull() && exists:
		planned := accountTenantedMode(core.TenantedDeploymentMode(state.TenantedDeploymentParticipation.ValueString()), hasMembers)
		resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root(mode), string(planned))...)
	}

	if len(state.Environments.Elements()) > 0 && !plan.Environments.IsUnknown() && len(plan.Environments.Elements()) == 0 {
		resp.Diagnostics.AddAttributeWarning(path.Root("environments"), "The AWS account can be used in every environment",
			fmt.Sprintf("The AWS account %s is limited to %s. An account without environments is not disabled: deployments to every environment of the space can use it.", state.GetID(), strings.Join(expandStringList(state.Environments), ", ")))
	}
}

const untenantedAccountWithTenants = "Octopus changes Untenanted to a tenanted mode when the account names tenants or tenant tags. Use Tenanted or TenantedOrUntenanted, or remove the tenants and tenant_tags."

// accountTenantedMode is the mode of an account whose configuration does not name
// one. TenantedOrUntenanted allows any scope, and the other two follow from it.
func accountTenantedMode(current core.TenantedDeploymentMode, hasMembers bool) core.TenantedDeploymentMode {
	switch {
	case current == core.TenantedDeploymentModeTenantedOrUntenanted:
		return current
	case hasMembers:
		return core.TenantedDeploymentModeTenanted
	default:
		return core.TenantedDeploymentModeUntenanted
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

	keepTenants := config.Tenants.IsNull() && config.TenantedDeploymentParticipation.ValueString() != string(core.TenantedDeploymentModeUntenanted)
	keepTenantTags := config.TenantTags.IsNull() && config.TenantedDeploymentParticipation.ValueString() != string(core.TenantedDeploymentModeUntenanted)
	keepMode := config.TenantedDeploymentParticipation.IsNull()
	if keepTenants || keepTenantTags || keepMode {
		// The update replaces the whole account. What the configuration leaves out
		// is sent back as Octopus holds it now, not as it was in the plan.
		current, err := accounts.GetByID(r.Client, plan.SpaceId.ValueString(), plan.ID.ValueString())
		if err != nil {
			resp.Diagnostics.AddError("Error updating Amazon Web Services account", err.Error())
			return
		}
		if keepTenants {
			account.SetTenantIDs(current.GetTenantIDs())
		}
		if keepTenantTags {
			account.SetTenantTags(current.GetTenantTags())
		}
		if keepMode {
			account.SetTenantedDeploymentMode(accountTenantedMode(current.GetTenantedDeploymentMode(), len(account.GetTenantIDs())+len(account.GetTenantTags()) > 0))
		}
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
	// Terraform only accepts what was planned. The next refresh reads the rest.
	if keepTenants && !plan.Tenants.IsUnknown() {
		state.Tenants = plan.Tenants
	}
	if keepTenantTags && !plan.TenantTags.IsUnknown() {
		state.TenantTags = plan.TenantTags
	}
	if keepMode && !plan.TenantedDeploymentParticipation.IsUnknown() {
		state.TenantedDeploymentParticipation = plan.TenantedDeploymentParticipation
	}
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

	// The plan checks this too, unless the tenants were not known yet.
	if account.GetTenantedDeploymentMode() == core.TenantedDeploymentModeUntenanted &&
		len(account.GetTenantIDs())+len(account.GetTenantTags()) > 0 {
		return nil, stderrors.New(untenantedAccountWithTenants)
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

// emptyListForNull lets a computed list be known after an import.
func emptyListForNull(list types.List) types.List {
	if list.IsNull() {
		return types.ListValueMust(types.StringType, []attr.Value{})
	}
	return list
}
