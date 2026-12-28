package octopusdeploy_framework

import (
	"context"
	"strings"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type tenantProjectValidator struct{}

func (v tenantProjectValidator) Description(ctx context.Context) string {
	return "Ensures environment_ids contains no blank entries"
}

func (v tenantProjectValidator) MarkdownDescription(ctx context.Context) string {
	return "Ensures `environment_ids` contains no blank entries"
}

func (v tenantProjectValidator) ValidateResource(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var plan schemas.TenantProjectResourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() || plan.EnvironmentIDs.IsNull() || plan.EnvironmentIDs.IsUnknown() {
		return
	}
	var envIDs []types.String
	if diags := plan.EnvironmentIDs.ElementsAs(ctx, &envIDs, false); diags.HasError() {
		resp.Diagnostics.Append(diags...)
		return
	}
	for _, envID := range envIDs {
		if envID.IsUnknown() {
			continue
		}
		if strings.TrimSpace(envID.ValueString()) == "" {
			resp.Diagnostics.AddAttributeError(
				path.Root("environment_ids"),
				"Invalid Configuration",
				"environment_ids must not contain blank entries; Octopus refuses an environment that does not exist.",
			)
			return
		}
	}
}

func TenantProjectValidator() resource.ConfigValidator {
	return tenantProjectValidator{}
}
