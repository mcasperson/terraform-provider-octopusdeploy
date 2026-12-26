package octopusdeploy_framework

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/accounts"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// The guards in this file fit every Plugin Framework account that is limited to environments
// and tenants. So far the AWS and the Azure subscription account use them. The SDK accounts
// have their own in octopusdeploy/account_guards.go.

// accountLimits is the part of an account that decides which deployments can use it.
type accountLimits struct {
	ID           types.String
	SpaceID      types.String
	Environments types.List
	Tenants      types.List
	TenantTags   types.List
	Mode         types.String
}

const tenantedModeAttribute = "tenanted_deployment_participation"

// planAccountLimits plans the tenanted deployment mode Octopus will answer, refuses the
// combinations it refuses or rewrites, and reports an account that loses its scope. The
// state is nil for a new account. It answers whether a new space replaces the account.
func planAccountLimits(ctx context.Context, kind string, config, plan accountLimits, state *accountLimits, resp *resource.ModifyPlanResponse) bool {
	exists := state != nil
	if !exists {
		state = &accountLimits{}
	}

	if exists && state.SpaceID.ValueString() != "" && !strings.EqualFold(plan.SpaceID.ValueString(), state.SpaceID.ValueString()) {
		var lost []string
		for _, limit := range []struct {
			attribute                   string
			configured, planned, stored types.List
		}{
			{"environments", config.Environments, plan.Environments, state.Environments},
			{"tenants", config.Tenants, plan.Tenants, state.Tenants},
			{"tenant_tags", config.TenantTags, plan.TenantTags, state.TenantTags},
		} {
			// An attribute that is not computed is planned as null, so the plan already shows the loss.
			if limit.configured.IsNull() && !limit.planned.IsNull() && len(limit.stored.Elements()) > 0 {
				lost = append(lost, limit.attribute)
			}
		}
		if len(lost) > 0 {
			resp.Diagnostics.AddAttributeError(path.Root("space_id"), fmt.Sprintf("The replacement would lose the limits of the %s", kind),
				fmt.Sprintf("Changing space_id replaces the %s %s. Octopus limits it with %s, which the configuration does not name. Set each to what the new account may be used for, or to [].", kind, state.ID.ValueString(), strings.Join(lost, " and ")))
		}
		// The replacement is planned again as a new account.
		return true
	}

	if exists && config.Mode.ValueString() == string(core.TenantedDeploymentModeUntenanted) {
		// An untenanted account cannot keep the tenants it has.
		none := emptyListForNull(types.ListNull(types.StringType))
		if config.Tenants.IsNull() {
			plan.Tenants = none
			resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("tenants"), none)...)
		}
		if config.TenantTags.IsNull() {
			plan.TenantTags = none
			resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("tenant_tags"), none)...)
		}
	}

	// A new account has only what the configuration names.
	isUnknown := func(configured, planned types.List) bool {
		return planned.IsUnknown() && (exists || !configured.IsNull())
	}
	membersUnknown := isUnknown(config.Tenants, plan.Tenants) || isUnknown(config.TenantTags, plan.TenantTags)
	hasMembers := len(plan.Tenants.Elements())+len(plan.TenantTags.Elements()) > 0

	switch {
	case config.Mode.IsUnknown():
	case config.Mode.ValueString() == string(core.TenantedDeploymentModeUntenanted) && hasMembers:
		resp.Diagnostics.AddAttributeError(path.Root(tenantedModeAttribute), fmt.Sprintf("An untenanted %s cannot have tenants", kind), untenantedAccountWithTenants)
	case config.Mode.ValueString() == string(core.TenantedDeploymentModeTenanted) && !hasMembers && !membersUnknown:
		resp.Diagnostics.AddAttributeError(path.Root(tenantedModeAttribute), fmt.Sprintf("A tenanted %s needs tenants", kind),
			"Octopus refuses Tenanted for an account without tenants. Name at least one entry in tenants or tenant_tags.")
	case config.Mode.IsNull() && exists && membersUnknown:
		resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root(tenantedModeAttribute), types.StringUnknown())...)
	case config.Mode.IsNull() && exists:
		planned := accountTenantedMode(core.TenantedDeploymentMode(state.Mode.ValueString()), hasMembers)
		resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root(tenantedModeAttribute), string(planned))...)
	}

	if len(state.Environments.Elements()) > 0 && !plan.Environments.IsUnknown() && len(plan.Environments.Elements()) == 0 {
		resp.Diagnostics.AddAttributeWarning(path.Root("environments"), fmt.Sprintf("The %s can be used in every environment", kind),
			fmt.Sprintf("The %s %s is limited to %s. An account without environments is not disabled: deployments to every environment of the space can use it.", kind, state.ID.ValueString(), strings.Join(expandStringList(state.Environments), ", ")))
	}
	return false
}

const untenantedAccountWithTenants = "Octopus changes Untenanted to a tenanted mode when the account names tenants or tenant tags. Use Tenanted or TenantedOrUntenanted, or remove the tenants and tenant_tags."

// checkUntenantedAccount repeats the check of the plan with tenants that are only known
// during the apply.
func checkUntenantedAccount(account accounts.IAccount) error {
	if account.GetTenantedDeploymentMode() == core.TenantedDeploymentModeUntenanted && len(account.GetTenantIDs())+len(account.GetTenantTags()) > 0 {
		return errors.New(untenantedAccountWithTenants)
	}
	return nil
}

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

// keepsMembers tells whether an update sends back the tenants or tags that Octopus holds.
func (config accountLimits) keepsMembers(members types.List) bool {
	return members.IsNull() && config.Mode.ValueString() != string(core.TenantedDeploymentModeUntenanted)
}

// keepUnnamed replaces the tenants and the mode that the configuration leaves out with what
// Octopus holds now. An update replaces the whole account, and the plan can be old.
func (config accountLimits) keepUnnamed(account, current accounts.IAccount) {
	if config.keepsMembers(config.Tenants) {
		account.SetTenantIDs(current.GetTenantIDs())
	}
	if config.keepsMembers(config.TenantTags) {
		account.SetTenantTags(current.GetTenantTags())
	}
	if config.Mode.IsNull() {
		account.SetTenantedDeploymentMode(accountTenantedMode(current.GetTenantedDeploymentMode(), len(account.GetTenantIDs())+len(account.GetTenantTags()) > 0))
	}
}

// answerPlanned puts the planned values back for what keepUnnamed has kept. Terraform only
// accepts what was planned. The next refresh reads the rest.
func (config accountLimits) answerPlanned(plan accountLimits, tenants, tenantTags *types.List, mode *types.String) {
	if config.keepsMembers(config.Tenants) && !plan.Tenants.IsUnknown() {
		*tenants = plan.Tenants
	}
	if config.keepsMembers(config.TenantTags) && !plan.TenantTags.IsUnknown() {
		*tenantTags = plan.TenantTags
	}
	if config.Mode.IsNull() && !plan.Mode.IsUnknown() {
		*mode = plan.Mode
	}
}

// emptyListForNull lets a computed list be known after an import.
func emptyListForNull(list types.List) types.List {
	if list.IsNull() {
		return types.ListValueMust(types.StringType, []attr.Value{})
	}
	return list
}
