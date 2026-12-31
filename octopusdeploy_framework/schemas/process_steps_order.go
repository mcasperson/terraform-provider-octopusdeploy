package schemas

import (
	"regexp"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	datasourceSchema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type ProcessStepsOrderSchema struct{}

var _ EntitySchema = ProcessStepsOrderSchema{}

const ProcessStepsOrderResourceName = "process_steps_order"

func (p ProcessStepsOrderSchema) GetResourceSchema() resourceSchema.Schema {
	return resourceSchema.Schema{
		Description: "This resource manages order of Steps of a Runbook or Deployment Process in Octopus Deploy.",
		Attributes: map[string]resourceSchema.Attribute{
			"id":       GetIdResourceSchema(),
			"space_id": GetSpaceIdResourceSchema(ProcessStepsOrderResourceName),
			"process_id": util.ResourceString().
				Description("Id of the process steps belongs to.").
				Required().
				Validators(stringvalidator.RegexMatches(regexp.MustCompile(`^(deploymentprocess|RunbookProcess)-.+`), "must be a deploymentprocess-Projects-N or RunbookProcess-Runbooks-N id, exactly as Octopus answers it")).
				PlanModifiers(stringplanmodifier.RequiresReplace()).
				Build(),
			"steps": util.ResourceList(types.StringType).
				Description("Steps in the order of execution").
				Required().
				Validators(listvalidator.UniqueValues(), listvalidator.ValueStringsAre(stringvalidator.RegexMatches(regexp.MustCompile(`^\S+$`), "must be a non-blank step id with no surrounding whitespace"))).
				Build(),
		},
	}
}

func (p ProcessStepsOrderSchema) GetDatasourceSchema() datasourceSchema.Schema {
	return datasourceSchema.Schema{}
}

type ProcessStepsOrderResourceModel struct {
	SpaceID   types.String `tfsdk:"space_id"`
	ProcessID types.String `tfsdk:"process_id"`
	Steps     types.List   `tfsdk:"steps"`

	ResourceModel
}
