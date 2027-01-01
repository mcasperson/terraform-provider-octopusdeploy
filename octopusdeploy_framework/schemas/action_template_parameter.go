package schemas

import (
	"context"
	"fmt"
	"strings"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/actiontemplates"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	datasourceSchema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type ActionTemplateParameterSchema struct{}

var _ EntitySchema = ActionTemplateParameterSchema{}

func expandActionTemplateParameter(tfTemplate map[string]attr.Value) actiontemplates.ActionTemplateParameter {
	actionTemplateParameter := actiontemplates.NewActionTemplateParameter()

	propertyValue := core.NewPropertyValue(tfTemplate["default_value"].(types.String).ValueString(), false)
	actionTemplateParameter.DefaultValue = &propertyValue

	actionTemplateParameter.DisplaySettings = flattenDisplaySettings(tfTemplate["display_settings"].(types.Map).Elements())
	actionTemplateParameter.HelpText = tfTemplate["help_text"].(types.String).ValueString()
	actionTemplateParameter.ID = tfTemplate["id"].(types.String).ValueString()
	actionTemplateParameter.Label = tfTemplate["label"].(types.String).ValueString()
	actionTemplateParameter.Name = tfTemplate["name"].(types.String).ValueString()

	return *actionTemplateParameter
}

func ExpandActionTemplateParameters(actionTemplateParameters types.List) []actiontemplates.ActionTemplateParameter {
	if len(actionTemplateParameters.Elements()) == 0 {
		return []actiontemplates.ActionTemplateParameter{}
	}

	expandedActionTemplateParameters := []actiontemplates.ActionTemplateParameter{}
	for _, actionTemplateParameter := range actionTemplateParameters.Elements() {
		expandedActionTemplateParameters = append(expandedActionTemplateParameters, expandActionTemplateParameter(actionTemplateParameter.(types.Object).Attributes()))
	}
	return expandedActionTemplateParameters
}

// ExpandActionTemplateParametersForUpdate expands the planned template blocks for an update. Octopus merges the
// parameters it is sent with the ones it holds, matching them by ID, so every block carries the ID of the parameter
// it names. Terraform matches blocks by position, which would hand each block the ID of whatever parameter sat at
// the same position before, swapping the identities of the parameters whenever a block is added, removed or
// reordered - and tenant variable values are stored against those IDs. Matching the blocks to the stored parameters
// by name keeps every identity with its name; a block whose name the set does not hold yet is sent without an ID so
// Octopus allocates one.
func ExpandActionTemplateParametersForUpdate(actionTemplateParameters types.List, stored []actiontemplates.ActionTemplateParameter) []actiontemplates.ActionTemplateParameter {
	if len(actionTemplateParameters.Elements()) == 0 {
		return []actiontemplates.ActionTemplateParameter{}
	}

	byName := make(map[string]actiontemplates.ActionTemplateParameter, len(stored))
	for _, parameter := range stored {
		byName[strings.TrimSpace(parameter.Name)] = parameter
	}

	expandedActionTemplateParameters := []actiontemplates.ActionTemplateParameter{}
	for _, actionTemplateParameter := range actionTemplateParameters.Elements() {
		attributes := actionTemplateParameter.(types.Object).Attributes()
		expanded := expandActionTemplateParameter(attributes)
		if match, ok := byName[strings.TrimSpace(expanded.Name)]; ok {
			expanded.ID = match.ID
			// An empty configured default for a Sensitive parameter keeps the value Octopus already holds instead of
			// replacing a stored secret with plain text. Octopus treats an empty sensitive value as "keep".
			if match.DefaultValue != nil && match.DefaultValue.IsSensitive && isSensitiveControlType(attributes) && expanded.DefaultValue != nil && expanded.DefaultValue.Value == "" {
				keepExisting := core.NewPropertyValue("", true)
				expanded.DefaultValue = &keepExisting
			}
		} else {
			expanded.ID = ""
		}
		expandedActionTemplateParameters = append(expandedActionTemplateParameters, expanded)
	}
	return expandedActionTemplateParameters
}

func isSensitiveControlType(attributes map[string]attr.Value) bool {
	displaySettings, ok := attributes["display_settings"].(types.Map)
	if !ok || displaySettings.IsNull() || displaySettings.IsUnknown() {
		return false
	}
	for key, value := range displaySettings.Elements() {
		if !strings.EqualFold(key, "Octopus.ControlType") {
			continue
		}
		if setting, ok := value.(types.String); ok && setting.ValueString() == "Sensitive" {
			return true
		}
	}
	return false
}

// templateParameterNamesValidator refuses what Octopus refuses or mishandles in a set of template blocks: a blank
// name, and names that are equal once the surrounding white space is removed. Octopus trims a parameter name as it
// stores it, but only checks the names it is sent for duplicates, so a set created with "A" and " A" holds two
// parameters that are both named "A" - and every later modify of that set is then refused, permanently.
type templateParameterNamesValidator struct{}

var _ validator.List = templateParameterNamesValidator{}

func (v templateParameterNamesValidator) Description(_ context.Context) string {
	return "template names must not be blank, and must be unique once surrounding white space is removed"
}

func (v templateParameterNamesValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v templateParameterNamesValidator) ValidateList(ctx context.Context, req validator.ListRequest, resp *validator.ListResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	seen := map[string]bool{}
	for index, element := range req.ConfigValue.Elements() {
		object, ok := element.(types.Object)
		if !ok {
			continue
		}
		name, ok := object.Attributes()["name"].(types.String)
		if !ok || name.IsNull() || name.IsUnknown() {
			continue
		}
		position := req.Path.AtListIndex(index).AtName("name")
		trimmed := strings.TrimSpace(name.ValueString())
		switch {
		case trimmed == "":
			resp.Diagnostics.AddAttributeError(position, "Invalid template name", "A template name must not be blank or only white space. Octopus stores the name with the white space removed, which leaves a parameter that cannot be referenced.")
		case seen[trimmed]:
			resp.Diagnostics.AddAttributeError(position, "Repeated template name", fmt.Sprintf("%q is a duplicate of another template name once surrounding white space is removed. Octopus checks the names it is sent for duplicates before it trims them, so a set created with both would hold two parameters that are both named %q, and every later update of that set would be refused.", trimmed, trimmed))
		default:
			seen[trimmed] = true
		}
	}
}

// Note these are used in projects and were copied there during the Library Variable Set migration. This is currently unused.
func flattenActionTemplateParameters(actionTemplateParameters []actiontemplates.ActionTemplateParameter) []interface{} {
	flattenedActionTemplateParameters := make([]interface{}, 0)
	for _, actionTemplateParameter := range actionTemplateParameters {
		a := make(map[string]interface{})
		a["default_value"] = actionTemplateParameter.DefaultValue.Value
		a["display_settings"] = actionTemplateParameter.DisplaySettings
		a["help_text"] = actionTemplateParameter.HelpText
		a["id"] = actionTemplateParameter.ID
		a["label"] = actionTemplateParameter.Label
		a["name"] = actionTemplateParameter.Name
		flattenedActionTemplateParameters = append(flattenedActionTemplateParameters, a)
	}
	return flattenedActionTemplateParameters
}

func TemplateObjectType() map[string]attr.Type {
	return map[string]attr.Type{
		"default_value":    types.StringType,
		"display_settings": types.MapType{ElemType: types.StringType},
		"help_text":        types.StringType,
		"id":               types.StringType,
		"label":            types.StringType,
		"name":             types.StringType,
	}
}

func (a ActionTemplateParameterSchema) GetDatasourceSchema() datasourceSchema.Schema {
	return datasourceSchema.Schema{}
}

func (a ActionTemplateParameterSchema) GetResourceSchema() resourceSchema.Schema {
	return resourceSchema.Schema{
		Attributes: map[string]resourceSchema.Attribute{
			"description": GetDescriptionResourceSchema("library variable set"),
			"id":          GetIdResourceSchema(),
			"name":        GetNameResourceSchema(true),
			"space_id":    GetSpaceIdResourceSchema("library variable set"),
			"template_ids": resourceSchema.MapAttribute{
				ElementType: types.StringType,
				Computed:    true,
			},
			"variable_set_id": resourceSchema.StringAttribute{
				Computed: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseNonNullStateForUnknown(),
				},
			},
		},
		Description: "This resource manages library variable sets in Octopus Deploy.",
		Blocks: map[string]resourceSchema.Block{
			"template": GetActionTemplateParameterSchema(),
		},
	}
}

func GetActionTemplateParameterSchema() resourceSchema.ListNestedBlock {
	return resourceSchema.ListNestedBlock{
		Validators: []validator.List{
			templateParameterNamesValidator{},
		},
		NestedObject: resourceSchema.NestedBlockObject{
			Attributes: map[string]resourceSchema.Attribute{
				"default_value": resourceSchema.StringAttribute{
					Description: "A default value for the parameter, if applicable. This can be a hard-coded value or a variable reference. " +
						"For a parameter whose `Octopus.ControlType` display setting is `Sensitive`, an empty default keeps the value Octopus " +
						"already holds for it - a secret stored in Octopus is never replaced or made readable by an apply - while a default " +
						"written here is stored as plain text and can be read back through the API.",
					Optional: true,
					Computed: true,
					Default:  stringdefault.StaticString(""),
					PlanModifiers: []planmodifier.String{
						stringplanmodifier.UseNonNullStateForUnknown(),
					},
				},
				"display_settings": resourceSchema.MapAttribute{
					Description: "The display settings for the parameter.",
					Optional:    true,
					ElementType: types.StringType,
				},
				"help_text": resourceSchema.StringAttribute{
					Description: "The help presented alongside the parameter input.",
					Optional:    true,
					Computed:    true,
					Default:     stringdefault.StaticString(""),
					PlanModifiers: []planmodifier.String{
						stringplanmodifier.UseNonNullStateForUnknown(),
					},
				},
				// Planned as unknown on purpose: an update matches the blocks to the stored parameters by name, so the
				// ID a block ends up with is not the one from the same position in the previous state, and carrying
				// that position-based value through the plan would fail the apply as an inconsistent result.
				"id": resourceSchema.StringAttribute{
					Description: "The unique ID for this template parameter, allocated by Octopus.",
					Computed:    true,
				},
				"label": resourceSchema.StringAttribute{
					Description: "The label shown beside the parameter when presented in the deployment process. Example: `Server name`.",
					Optional:    true,
					PlanModifiers: []planmodifier.String{
						stringplanmodifier.UseNonNullStateForUnknown(),
					},
				},
				"name": resourceSchema.StringAttribute{
					Description: "The name of the variable set by the parameter. The name can contain letters, digits, dashes and periods. Example: `ServerName`",
					Required:    true,
					Validators: []validator.String{
						stringvalidator.LengthAtLeast(1),
					},
				},
			},
		},
	}
}

func flattenDisplaySettings(displaySettings map[string]attr.Value) map[string]string {
	flattenedDisplaySettings := make(map[string]string, len(displaySettings))
	for key, displaySetting := range displaySettings {
		flattenedDisplaySettings[key] = displaySetting.(types.String).ValueString()
	}
	return flattenedDisplaySettings
}
