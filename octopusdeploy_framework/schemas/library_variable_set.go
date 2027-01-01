package schemas

import (
	"strings"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/actiontemplates"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/variables"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	datasourceSchema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	types "github.com/hashicorp/terraform-plugin-framework/types"
)

type LibraryVariableSetSchema struct{}

var _ EntitySchema = LibraryVariableSetSchema{}

type LibraryVariableSetResourceModel struct {
	Description   types.String `tfsdk:"description"`
	Name          types.String `tfsdk:"name"`
	SpaceID       types.String `tfsdk:"space_id"`
	Template      types.List   `tfsdk:"template"`
	TemplateIds   types.Map    `tfsdk:"template_ids"`
	VariableSetId types.String `tfsdk:"variable_set_id"`

	ResourceModel
}

func (l LibraryVariableSetSchema) GetDatasourceSchema() datasourceSchema.Schema {
	return datasourceSchema.Schema{
		Description: "Provides information about existing library variable sets.",
		Attributes: map[string]datasourceSchema.Attribute{
			"content_type": datasourceSchema.StringAttribute{
				Description: "A filter to search by content type.",
				Optional:    true,
			},
			"id":           GetIdDatasourceSchema(true),
			"space_id":     GetSpaceIdDatasourceSchema("library variable set", false),
			"ids":          GetQueryIDsDatasourceSchema(),
			"partial_name": GetQueryPartialNameDatasourceSchema(),
			"skip":         GetQuerySkipDatasourceSchema(),
			"take":         GetQueryTakeDatasourceSchema(),
			"library_variable_sets": datasourceSchema.ListNestedAttribute{
				Computed: true,
				Optional: false,
				NestedObject: datasourceSchema.NestedAttributeObject{
					Attributes: map[string]datasourceSchema.Attribute{
						"description": GetReadonlyDescriptionDatasourceSchema("library variable set"),
						"id":          GetIdDatasourceSchema(true),
						"name":        GetReadonlyNameDatasourceSchema(),
						"space_id":    GetSpaceIdDatasourceSchema("library variable set", true),
						"template_ids": datasourceSchema.MapAttribute{
							ElementType: types.StringType,
							Computed:    true,
						},
						"template": datasourceSchema.ListAttribute{
							Computed:    true,
							ElementType: types.ObjectType{AttrTypes: TemplateObjectType()},
						},
						"variable_set_id": datasourceSchema.StringAttribute{
							Computed: true,
						},
					},
				},
			},
		},
	}
}

func GetLibraryVariableSetObjectType() map[string]attr.Type {
	return map[string]attr.Type{
		"description":     types.StringType,
		"id":              types.StringType,
		"name":            types.StringType,
		"space_id":        types.StringType,
		"template":        types.ListType{ElemType: types.ObjectType{AttrTypes: TemplateObjectType()}},
		"template_ids":    types.MapType{ElemType: types.StringType},
		"variable_set_id": types.StringType,
	}
}

func (l LibraryVariableSetSchema) GetResourceSchema() resourceSchema.Schema {
	// A library variable set lives in one space and its ID is only unique there, so moving it means writing it to
	// another space's URI, which Octopus answers with a 404. An in-place update could never succeed; replace instead.
	spaceIDSchema := GetSpaceIdResourceSchema("library variable set").(resourceSchema.StringAttribute)
	spaceIDSchema.Description = "The space ID associated with this library variable set. Changing it creates a new library variable set in the other space."
	spaceIDSchema.PlanModifiers = append(spaceIDSchema.PlanModifiers, stringplanmodifier.RequiresReplace())

	return resourceSchema.Schema{
		Attributes: map[string]resourceSchema.Attribute{
			"description": GetDescriptionResourceSchema("library variable set"),
			"id":          GetIdResourceSchema(),
			"name":        GetNameResourceSchema(true),
			"space_id":    spaceIDSchema,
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

func MapFromLibraryVariableSet(data *LibraryVariableSetResourceModel, spaceId string, libraryVariableSet *variables.LibraryVariableSet) {
	// Octopus trims the name, the description, and each template's name and label as it stores them, so the value it
	// answers is not always the one the configuration wrote. Keep the configured spelling whenever the two differ
	// only in the surrounding white space, or every padded value ends the apply as an inconsistent result.
	previousName := data.Name
	previousDescription := data.Description
	previousSpellings := templateSpellingsByTrimmedName(data.Template)

	data.Description = keepConfiguredSpelling(types.StringValue(libraryVariableSet.Description), previousDescription)
	data.Name = keepConfiguredSpelling(types.StringValue(libraryVariableSet.Name), previousName)
	data.VariableSetId = types.StringValue(libraryVariableSet.VariableSetID)
	data.SpaceID = types.StringValue(spaceId)

	data.Template = keepTemplateSpellings(FlattenTemplates(libraryVariableSet.Templates), previousSpellings)
	data.TemplateIds = FlattenTemplateIds(libraryVariableSet.Templates)

	data.ID = types.StringValue(libraryVariableSet.GetID())
}

// keepConfiguredSpelling returns the value already held when it differs from what Octopus answered only in the
// surrounding white space.
func keepConfiguredSpelling(answered types.String, held types.String) types.String {
	if !held.IsNull() && !held.IsUnknown() && held.ValueString() != answered.ValueString() &&
		strings.TrimSpace(held.ValueString()) == answered.ValueString() {
		return held
	}
	return answered
}

type templateSpelling struct {
	name  types.String
	label types.String
}

// templateSpellingsByTrimmedName collects the name and label spellings the state or plan already holds, keyed by the
// name with the white space removed, which is the name Octopus stores and answers.
func templateSpellingsByTrimmedName(templates types.List) map[string]templateSpelling {
	spellings := map[string]templateSpelling{}
	for _, element := range templates.Elements() {
		object, ok := element.(types.Object)
		if !ok {
			continue
		}
		name, ok := object.Attributes()["name"].(types.String)
		if !ok || name.IsNull() || name.IsUnknown() {
			continue
		}
		label, _ := object.Attributes()["label"].(types.String)
		spellings[strings.TrimSpace(name.ValueString())] = templateSpelling{name: name, label: label}
	}
	return spellings
}

func keepTemplateSpellings(flattened types.List, spellings map[string]templateSpelling) types.List {
	if len(spellings) == 0 || len(flattened.Elements()) == 0 {
		return flattened
	}

	rebuilt := false
	values := make([]attr.Value, 0, len(flattened.Elements()))
	for _, element := range flattened.Elements() {
		object, ok := element.(types.Object)
		if !ok {
			values = append(values, element)
			continue
		}
		attributes := object.Attributes()
		name, ok := attributes["name"].(types.String)
		if !ok {
			values = append(values, element)
			continue
		}
		svg, found := spellings[name.ValueString()]
		if !found {
			values = append(values, element)
			continue
		}
		label, _ := attributes["label"].(types.String)
		keptName := keepConfiguredSpelling(name, svg.name)
		keptLabel := keepConfiguredSpelling(label, svg.label)
		if keptName.Equal(name) && keptLabel.Equal(label) {
			values = append(values, element)
			continue
		}
		rebuilt = true
		merged := make(map[string]attr.Value, len(attributes))
		for key, value := range attributes {
			merged[key] = value
		}
		merged["name"] = keptName
		merged["label"] = keptLabel
		values = append(values, util.ObjectValue(TemplateObjectType(), merged))
	}

	if !rebuilt {
		return flattened
	}
	return types.ListValueMust(types.ObjectType{AttrTypes: TemplateObjectType()}, values)
}

func MapToLibraryVariableSet(data *LibraryVariableSetResourceModel) *variables.LibraryVariableSet {
	libraryVariableSet := variables.NewLibraryVariableSet(data.Name.ValueString())
	libraryVariableSet.ID = data.ID.ValueString()
	libraryVariableSet.Description = data.Description.ValueString()
	libraryVariableSet.SpaceID = data.SpaceID.ValueString()

	libraryVariableSet.Templates = ExpandActionTemplateParameters(data.Template)

	return libraryVariableSet
}

func FlattenTemplates(actionTemplateParameters []actiontemplates.ActionTemplateParameter) types.List {
	if len(actionTemplateParameters) == 0 {
		return types.ListValueMust(types.ObjectType{AttrTypes: TemplateObjectType()}, []attr.Value{})
	}
	actionTemplateList := make([]attr.Value, 0, len(actionTemplateParameters))

	for _, actionTemplateParams := range actionTemplateParameters {
		defaultValue := ""
		if actionTemplateParams.DefaultValue != nil {
			defaultValue = actionTemplateParams.DefaultValue.Value
		}
		attrs := map[string]attr.Value{
			"default_value":    types.StringValue(defaultValue),
			"display_settings": flattenDisplaySettingsMap(actionTemplateParams.DisplaySettings),
			"help_text":        util.Ternary(actionTemplateParams.HelpText != "", types.StringValue(actionTemplateParams.HelpText), types.StringValue("")),
			"id":               types.StringValue(actionTemplateParams.GetID()),
			"label":            util.Ternary(actionTemplateParams.Label != "", types.StringValue(actionTemplateParams.Label), types.StringNull()),
			"name":             types.StringValue(actionTemplateParams.Name),
		}
		actionTemplateList = append(actionTemplateList, util.ObjectValue(TemplateObjectType(), attrs))
	}
	return types.ListValueMust(types.ObjectType{AttrTypes: TemplateObjectType()}, actionTemplateList)
}

func flattenDisplaySettingsMap(displaySettings map[string]string) types.Map {
	if len(displaySettings) == 0 {
		return types.MapNull(types.StringType)
	}

	flattenedDisplaySettings := make(map[string]attr.Value, len(displaySettings))
	for key, displaySetting := range displaySettings {
		flattenedDisplaySettings[key] = types.StringValue(displaySetting)
	}

	displaySettingsMapValue, _ := types.MapValue(types.StringType, flattenedDisplaySettings)
	return displaySettingsMapValue
}

func FlattenTemplateIds(actionTemplateParameters []actiontemplates.ActionTemplateParameter) types.Map {
	if actionTemplateParameters == nil {
		return types.MapNull(types.StringType)
	}

	templateIds := map[string]attr.Value{}
	for _, template := range actionTemplateParameters {
		templateIds[template.Name] = types.StringValue(template.ID)
	}

	templateIdsValues, _ := types.MapValue(types.StringType, templateIds)
	return templateIdsValues
}
