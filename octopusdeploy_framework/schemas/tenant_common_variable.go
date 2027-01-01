package schemas

import (
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
)

const (
	TenantCommonVariableResourceDescription = "Tenant Common Variable"
	TenantCommonVariableResourceName        = "tenant_common_variable"
)

func GetTenantCommonVariableResourceSchema() schema.Schema {
	return schema.Schema{
		Description: "Manages a tenant common variable in Octopus Deploy.",
		Attributes: map[string]schema.Attribute{
			"id": GetIdResourceSchema(),
			"space_id": util.ResourceString().
				Optional().
				Computed().
				Description("The space ID associated with this Tenant Common Variable.").
				PlanModifiers(stringplanmodifier.UseNonNullStateForUnknown(), stringplanmodifier.RequiresReplace()).
				Build(),
			"tenant_id": util.ResourceString().
				Required().
				Description("The ID of the tenant.").
				PlanModifiers(stringplanmodifier.RequiresReplace()).
				Build(),
			"library_variable_set_id": util.ResourceString().
				Required().
				Description("The ID of the library variable set.").
				PlanModifiers(stringplanmodifier.RequiresReplace()).
				Build(),
			"template_id": util.ResourceString().
				Required().
				Description("The ID of the variable template.").
				PlanModifiers(stringplanmodifier.RequiresReplace()).
				Build(),
			"value": schema.StringAttribute{
				Optional:    true,
				Description: "The value of the variable.",
				Sensitive:   true,
			},
		},
		Blocks: map[string]schema.Block{
			"scope": schema.ListNestedBlock{
				Description: "Sets the scope of the variable.",
				NestedObject: schema.NestedBlockObject{
					Attributes: map[string]schema.Attribute{
						"environment_ids": getEnvironmentsResourceSchema("A set of environment IDs to scope this variable to."),
					},
				},
			},
		},
	}
}
