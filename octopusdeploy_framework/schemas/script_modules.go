package schemas

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"

	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	datasourceSchema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/variables"
)

type ScriptModuleSchema struct{}

var _ EntitySchema = ScriptModuleSchema{}

type ScriptModuleResourceModel struct {
	Description   types.String `tfsdk:"description"`
	Name          types.String `tfsdk:"name"`
	SpaceID       types.String `tfsdk:"space_id"`
	VariableSetId types.String `tfsdk:"variable_set_id"`
	Script        types.List   `tfsdk:"script"`

	ResourceModel
}

type ScriptModuleDataSourceModel struct {
	ID            types.String `tfsdk:"id"`
	SpaceID       types.String `tfsdk:"space_id"`
	IDs           types.List   `tfsdk:"ids"`
	PartialName   types.String `tfsdk:"partial_name"`
	Skip          types.Int64  `tfsdk:"skip"`
	Take          types.Int64  `tfsdk:"take"`
	ScriptModules types.List   `tfsdk:"script_modules"`
}

func (s ScriptModuleSchema) GetDatasourceSchema() datasourceSchema.Schema {
	description := "script module"
	return datasourceSchema.Schema{
		Description: "Provides information about existing script modules.",
		Attributes: map[string]datasourceSchema.Attribute{
			"id":           GetIdDatasourceSchema(true),
			"space_id":     GetSpaceIdDatasourceSchema(description, false),
			"ids":          GetQueryIDsDatasourceSchema(),
			"partial_name": GetQueryPartialNameDatasourceSchema(),
			"skip":         GetQuerySkipDatasourceSchema(),
			"take":         GetQueryTakeDatasourceSchema(),
			"script_modules": datasourceSchema.ListNestedAttribute{
				Computed: true,
				NestedObject: datasourceSchema.NestedAttributeObject{
					Attributes: GetScriptModuleDatasourceSchema(),
				},
			},
		},
	}
}

func GetScriptModuleDatasourceSchema() map[string]datasourceSchema.Attribute {
	return map[string]datasourceSchema.Attribute{
		"description": GetReadonlyDescriptionDatasourceSchema("script module"),
		"id":          GetIdDatasourceSchema(true),
		"name":        GetReadonlyNameDatasourceSchema(),
		"space_id":    GetSpaceIdDatasourceSchema("Script Module", true),
		"variable_set_id": datasourceSchema.StringAttribute{
			Computed:    true,
			Description: "The variable set ID for this script module.",
		},
		"script": datasourceSchema.ListNestedAttribute{
			Description: "The script associated with this script module.",
			Computed:    true,
			NestedObject: datasourceSchema.NestedAttributeObject{
				Attributes: map[string]datasourceSchema.Attribute{
					"body": datasourceSchema.StringAttribute{
						Description: "The body of this script module.",
						Computed:    true,
					},
					"syntax": datasourceSchema.StringAttribute{
						Description: "The syntax of the script. Valid types are `Bash`, `CSharp`, `FSharp`, `PowerShell`, or `Python`.",
						Computed:    true,
						Validators: []validator.String{
							stringvalidator.OneOfCaseInsensitive(
								"Bash",
								"CSharp",
								"FSharp",
								"PowerShell",
								"Python"),
						},
					},
				},
			},
			Validators: []validator.List{
				listvalidator.SizeAtMost(1),
				listvalidator.SizeAtLeast(1),
			},
		},
	}
}

func FlattenScriptModule(scriptModule *variables.ScriptModule) attr.Value {
	attrs := map[string]attr.Value{
		"description":     types.StringValue(scriptModule.Description),
		"id":              types.StringValue(scriptModule.GetID()),
		"name":            types.StringValue(scriptModule.Name),
		"script":          types.ListValueMust(ScriptObjectType(), flattenScript(scriptModule)),
		"space_id":        types.StringValue(scriptModule.SpaceID),
		"variable_set_id": types.StringValue(scriptModule.VariableSetID),
	}

	return util.ObjectValue(ScriptModuleObjectType(), attrs)
}

func ScriptObjectType() types.ObjectType {
	return types.ObjectType{AttrTypes: map[string]attr.Type{
		"body":   types.StringType,
		"syntax": types.StringType,
	}}
}

func ScriptModuleObjectType() map[string]attr.Type {
	return map[string]attr.Type{
		"description":     types.StringType,
		"id":              types.StringType,
		"name":            types.StringType,
		"space_id":        types.StringType,
		"variable_set_id": types.StringType,
		"script":          types.ListType{ElemType: ScriptObjectType()},
	}
}

// scriptModuleNameSchema refuses names Octopus trims or rejects, so the refusal happens while planning.
// Octopus trims the name, so a padded name is accepted; a name that trims to nothing, "all" in any case,
// or more than 200 characters is refused by Octopus with a message a client cannot act on.
func scriptModuleNameSchema() resourceSchema.StringAttribute {
	return resourceSchema.StringAttribute{
		Description: "The name of this resource.",
		Required:    true,
		Validators: []validator.String{
			stringvalidator.LengthAtLeast(1),
			scriptModuleNameValidator{},
		},
	}
}

type scriptModuleNameValidator struct{}

func (scriptModuleNameValidator) Description(context.Context) string {
	return "must not be blank after trimming white space, must not be \"all\", and must be at most 200 characters after trimming white space"
}

func (scriptModuleNameValidator) MarkdownDescription(context.Context) string {
	return scriptModuleNameValidator{}.Description(context.Background())
}

func (scriptModuleNameValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	trimmed := strings.TrimSpace(req.ConfigValue.ValueString())
	switch {
	case trimmed == "":
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid name", "The name must not be blank after trimming white space")
	case strings.EqualFold(trimmed, "all"):
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid name", "The name must not be \"all\"")
	case utf8.RuneCountInString(trimmed) > 200:
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid name", "The name must be at most 200 characters after trimming white space")
	}
}

func (s ScriptModuleSchema) GetResourceSchema() resourceSchema.Schema {
	return resourceSchema.Schema{
		Attributes: map[string]resourceSchema.Attribute{
			"description": GetDescriptionResourceSchema("script module"),
			"id":          GetIdResourceSchema(),
			"name":        scriptModuleNameSchema(),
			"space_id": resourceSchema.StringAttribute{
				Description:   "The ID of the space that holds the script module. Defaults to the space the provider is configured for. Changing this replaces the script module.",
				Optional:      true,
				Computed:      true,
				Validators:    []validator.String{stringvalidator.LengthAtLeast(1)},
				PlanModifiers: []planmodifier.String{spaceIDPlanModifier{}},
			},
			"variable_set_id": resourceSchema.StringAttribute{
				Computed:      true,
				Description:   "The variable set ID for this script module. Octopus assigns it, so any other value is refused.",
				Optional:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseNonNullStateForUnknown()},
			},
		},
		Blocks: map[string]resourceSchema.Block{
			"script": resourceSchema.ListNestedBlock{
				Description: "The script associated with this script module.",
				NestedObject: resourceSchema.NestedBlockObject{
					Attributes: map[string]resourceSchema.Attribute{
						"body": resourceSchema.StringAttribute{
							Description: "The body of this script module.",
							Required:    true,
						},
						"syntax": resourceSchema.StringAttribute{
							Description: "The syntax of the script. Valid types are `Bash`, `CSharp`, `FSharp`, `PowerShell`, or `Python`.",
							Required:    true,
							Validators: []validator.String{
								stringvalidator.OneOfCaseInsensitive(
									"Bash",
									"CSharp",
									"FSharp",
									"PowerShell",
									"Python"),
							},
						},
					},
				},
				Validators: []validator.List{
					// The size validators skip a block that is left out, so it has to be required as well.
					listvalidator.IsRequired(),
					listvalidator.SizeAtMost(1),
					listvalidator.SizeAtLeast(1),
				},
			},
		},
	}
}

func MapFromScriptModuleToState(data *ScriptModuleResourceModel) (*variables.ScriptModule, error) {
	name := data.Name.ValueString()
	scriptModule := variables.NewScriptModule(name)
	scriptModule.ID = data.ID.ValueString()
	scriptModule.Description = data.Description.ValueString()
	// The schema requires a single script
	scripts := data.Script.Elements()
	if len(scripts) == 0 {
		return nil, fmt.Errorf("a script module requires a script block")
	}
	scriptDetails := scripts[0].(types.Object).Attributes()
	scriptModule.Syntax = scriptDetails["syntax"].(types.String).ValueString()
	scriptModule.ScriptBody = scriptDetails["body"].(types.String).ValueString()
	scriptModule.SpaceID = data.SpaceID.ValueString()
	scriptModule.VariableSetID = data.VariableSetId.ValueString()

	return scriptModule, nil
}

func flattenScript(scriptModule *variables.ScriptModule) []attr.Value {
	return []attr.Value{
		util.ObjectValue(map[string]attr.Type{
			"body":   types.StringType,
			"syntax": types.StringType,
		}, map[string]attr.Value{
			"body":   types.StringValue(scriptModule.ScriptBody),
			"syntax": types.StringValue(scriptModule.Syntax),
		}),
	}
}

func MapToScriptModuleFromState(data *ScriptModuleResourceModel, scriptModule *variables.ScriptModule) {
	data.Description = types.StringValue(scriptModule.Description)
	data.Name = types.StringValue(scriptModule.Name)
	data.SpaceID = types.StringValue(scriptModule.SpaceID)
	data.VariableSetId = types.StringValue(scriptModule.VariableSetID)
	data.ID = types.StringValue(scriptModule.ID)

	var script, _ = types.ListValue(ScriptObjectType(), flattenScript(scriptModule))
	data.Script = script
}
