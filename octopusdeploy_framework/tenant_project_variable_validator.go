package octopusdeploy_framework

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type tenantProjectVariableValidator struct{}

func (v tenantProjectVariableValidator) Description(ctx context.Context) string {
	return "Ensures either environment_id or scope block is provided, but not both, and that value is present"
}

func (v tenantProjectVariableValidator) MarkdownDescription(ctx context.Context) string {
	return "Ensures either `environment_id` or `scope` block is provided, but not both, and that `value` is present and non-empty"
}

func (v tenantProjectVariableValidator) ValidateResource(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var plan tenantProjectVariableResourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	hasEnvironmentID := !plan.EnvironmentID.IsNull() && !plan.EnvironmentID.IsUnknown() && plan.EnvironmentID.ValueString() != ""
	hasScope := len(plan.Scope) > 0

	if hasEnvironmentID && hasScope {
		resp.Diagnostics.AddAttributeError(
			path.Root("environment_id"),
			"Invalid Configuration",
			"Cannot specify both 'environment_id' and 'scope' block. Use 'environment_id' for V1 API or 'scope' block for V2 API with multiple environments.",
		)
		return
	}

	if !hasEnvironmentID && !hasScope && !plan.EnvironmentID.IsUnknown() {
		resp.Diagnostics.AddError(
			"Invalid Configuration",
			"Must specify either 'environment_id' or 'scope' block.",
		)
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
					"Scope environment_ids must not contain blank entries; Octopus refuses an environment that is not connected to the tenant and project.",
				)
				return
			}
		}
	}

	// Octopus treats an empty posted value as a deletion (DeletionAnalysis),
	// never as a stored value, so a missing or empty value can only delete
	// the variable on update or create nothing on create.
	if !plan.Value.IsUnknown() && (plan.Value.IsNull() || plan.Value.ValueString() == "") {
		resp.Diagnostics.AddAttributeError(
			path.Root("value"),
			"Invalid Configuration",
			"'value' must be set to a non-empty string; Octopus treats an empty value as a request to delete the variable.",
		)
		return
	}
}

// TenantProjectVariableValidator returns a validator that ensures either environment_id or scope is provided, but not both.
func TenantProjectVariableValidator() resource.ConfigValidator {
	return tenantProjectVariableValidator{}
}
