package octopusdeploy_framework

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type tenantCommonVariableValidator struct{}

func (v tenantCommonVariableValidator) Description(ctx context.Context) string {
	return "Ensures value is non-empty, at most one scope block, and no blank scope entries"
}

func (v tenantCommonVariableValidator) MarkdownDescription(ctx context.Context) string {
	return "Ensures `value` is non-empty, at most one `scope` block, and no blank `environment_ids` entries"
}

func (v tenantCommonVariableValidator) ValidateResource(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var plan tenantCommonVariableResourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if len(plan.Scope) > 1 {
		resp.Diagnostics.AddAttributeError(
			path.Root("scope"),
			"Invalid Configuration",
			"Only one 'scope' block is allowed; additional blocks are ignored by the provider.",
		)
		return
	}

	for i, scope := range plan.Scope {
		if scope.EnvironmentIDs.IsNull() || scope.EnvironmentIDs.IsUnknown() {
			continue
		}
		var envIDs []types.String
		if diags := scope.EnvironmentIDs.ElementsAs(ctx, &envIDs, false); diags.HasError() {
			resp.Diagnostics.Append(diags...)
			return
		}
		for _, envID := range envIDs {
			if envID.IsUnknown() {
				continue
			}
			if envID.ValueString() == "" {
				resp.Diagnostics.AddAttributeError(
					path.Root("scope").AtListIndex(i).AtName("environment_ids"),
					"Invalid Configuration",
					"Scope environment_ids must not contain blank entries; Octopus refuses an environment that is not connected to the tenant.",
				)
				return
			}
		}
	}

	// Octopus treats an empty posted value as a deletion (DeletionAnalysis
	// in TenantCommonVariableSynchronizer), never as a stored value, so a
	// missing or empty value can only delete the variable on update or
	// create nothing on create.
	if !plan.Value.IsUnknown() && (plan.Value.IsNull() || plan.Value.ValueString() == "") {
		resp.Diagnostics.AddAttributeError(
			path.Root("value"),
			"Invalid Configuration",
			"'value' must be set to a non-empty string; Octopus treats an empty value as a request to delete the variable.",
		)
		return
	}
}

func TenantCommonVariableValidator() resource.ConfigValidator {
	return tenantCommonVariableValidator{}
}
